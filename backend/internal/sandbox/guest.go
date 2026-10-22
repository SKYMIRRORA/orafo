package sandbox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type FileReport struct {
	AssetID      string `json:"assetId"`
	SHA256       string `json:"sha256"`
	MediaType    string `json:"mediaType"`
	Bytes        int    `json:"bytes"`
	DurationMS   int64  `json:"durationMs"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	VideoStreams int    `json:"videoStreams"`
	AudioStreams int    `json:"audioStreams"`
}
type SheetReport struct {
	Width   int `json:"width"`
	Height  int `json:"height"`
	Columns int `json:"columns"`
	Rows    int `json:"rows"`
	Frames  int `json:"frames"`
}
type Report struct {
	SchemaVersion int          `json:"schemaVersion"`
	Profile       string       `json:"profile"`
	Files         []FileReport `json:"files"`
	ContactSheet  SheetReport  `json:"contactSheet"`
}
type wireInput struct {
	AssetID   string `json:"assetId"`
	SHA256    string `json:"sha256"`
	MediaType string `json:"mediaType"`
	Bytes     int    `json:"bytes"`
	Path      string `json:"path"`
}
type wireManifest struct {
	SchemaVersion int                `json:"schemaVersion"`
	Files         []wireInput        `json:"files"`
	ContextFiles  []wireContextInput `json:"contextFiles,omitempty"`
}
type wireContextInput struct {
	Slot      string `json:"slot"`
	MediaType string `json:"mediaType"`
	SHA256    string `json:"sha256"`
	Bytes     int    `json:"bytes"`
	Path      string `json:"path"`
}

// RunGuestInspect is exclusively the fixed guest entrypoint. The daemon never
// calls it in host mode. It invokes only fixed ffmpeg/ffprobe argument arrays.
func RunGuestInspect() error {
	b, e := os.ReadFile("/input/manifest.json")
	if e != nil {
		return e
	}
	var m wireManifest
	if json.Unmarshal(b, &m) != nil || m.SchemaVersion != 1 || len(m.Files) < 1 || len(m.Files) > 16 {
		return failure("input_invalid")
	}
	r := Report{SchemaVersion: 1, Profile: Profile, Files: []FileReport{}}
	frames := 0
	for i, f := range m.Files {
		if f.Path != fmt.Sprintf("/input/asset-%02d", i) || !ValidateID(f.AssetID) {
			return failure("input_invalid")
		}
		data, e := os.ReadFile(f.Path)
		if e != nil || len(data) != f.Bytes || Sum(data) != f.SHA256 {
			return failure("input_invalid")
		}
		data = nil
		var probe struct {
			Streams []struct {
				CodecType string `json:"codec_type"`
				Width     int    `json:"width"`
				Height    int    `json:"height"`
			} `json:"streams"`
			Format struct {
				Duration string `json:"duration"`
			} `json:"format"`
		}
		out, e := guestCommand("/usr/bin/ffprobe", "-v", "error", "-protocol_whitelist", "file,pipe", "-show_streams", "-show_format", "-of", "json", f.Path)
		if e != nil || json.Unmarshal(out, &probe) != nil {
			return failure("media_invalid")
		}
		item := FileReport{AssetID: f.AssetID, SHA256: f.SHA256, MediaType: f.MediaType, Bytes: f.Bytes}
		seconds, _ := strconv.ParseFloat(probe.Format.Duration, 64)
		if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || seconds > 1800 {
			return failure("media_invalid")
		}
		item.DurationMS = int64(math.Round(seconds * 1000))
		for _, s := range probe.Streams {
			if s.CodecType == "video" {
				item.VideoStreams++
				if item.Width == 0 {
					item.Width = s.Width
					item.Height = s.Height
				}
			}
			if s.CodecType == "audio" {
				item.AudioStreams++
			}
		}
		if !FrameSizeAllowed(item.Width, item.Height) {
			return failure("media_invalid")
		}
		if strings.HasPrefix(f.MediaType, "image/") {
			item.DurationMS = 0
		}
		if strings.HasPrefix(f.MediaType, "audio/") {
			if item.AudioStreams == 0 {
				return failure("media_invalid")
			}
		} else {
			if item.VideoStreams == 0 || item.Width == 0 || item.Height == 0 {
				return failure("media_invalid")
			}
			_, e = guestCommand("/usr/bin/ffmpeg", "-nostdin", "-v", "error", "-y", "-protocol_whitelist", "file,pipe", "-i", f.Path, "-frames:v", "1", "-vf", "scale=240:136:force_original_aspect_ratio=decrease,pad=240:136:(ow-iw)/2:(oh-ih)/2:color=0x202020", "-threads", "1", fmt.Sprintf("/work/frame-%02d.png", frames))
			if e != nil {
				return failure("media_invalid")
			}
			frames++
		}
		r.Files = append(r.Files, item)
	}
	columns := min(3, frames)
	rows := 1
	if frames == 0 {
		columns = 1
	} else {
		rows = (frames + columns - 1) / columns
	}
	r.ContactSheet = SheetReport{Width: columns * 240, Height: rows * 136, Columns: columns, Rows: rows, Frames: frames}
	var args []string
	if frames == 0 {
		args = []string{"-f", "lavfi", "-i", "color=c=0x202020:s=240x136", "-frames:v", "1", "-threads", "1", "/output/contact-sheet.png"}
	} else {
		args = []string{"-framerate", "1", "-i", "/work/frame-%02d.png", "-vf", fmt.Sprintf("tile=%dx%d", columns, rows), "-frames:v", "1", "-threads", "1", "/output/contact-sheet.png"}
	}
	if _, e = guestCommand("/usr/bin/ffmpeg", append([]string{"-nostdin", "-v", "error", "-y"}, args...)...); e != nil {
		return failure("media_invalid")
	}
	b, e = json.Marshal(r)
	if e != nil {
		return e
	}
	return os.WriteFile("/output/report.json", b, 0600)
}

type cappedBuffer struct {
	buf bytes.Buffer
	max int
}

type boundedLog struct {
	buf     bytes.Buffer
	max     int
	dropped int64
}

func (b *boundedLog) Write(p []byte) (int, error) {
	n := min(len(p), b.max-b.Len())
	if n > 0 {
		_, _ = b.buf.Write(p[:n])
	}
	b.dropped += int64(len(p) - n)
	return len(p), nil
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.max-b.Len() {
		return 0, failure("resource_exhausted")
	}
	return b.buf.Write(p)
}

// Composition deliberately hides bytes.Buffer.ReadFrom: io.Copy would otherwise
// bypass Write and silently defeat both limits for subprocess pipe output.
func (b *cappedBuffer) Len() int       { return b.buf.Len() }
func (b *cappedBuffer) Bytes() []byte  { return b.buf.Bytes() }
func (b *cappedBuffer) String() string { return b.buf.String() }
func (b *boundedLog) Len() int         { return b.buf.Len() }
func (b *boundedLog) Bytes() []byte    { return b.buf.Bytes() }
func (b *boundedLog) String() string   { return b.buf.String() }
func guestCommand(bin string, args ...string) ([]byte, error) {
	c := exec.Command(bin, args...)
	c.Env = []string{"LANG=C", "LC_ALL=C", "PATH=/usr/bin:/bin", "HOME=/work", "TMPDIR=/tmp", "OPENBLAS_NUM_THREADS=1", "OMP_NUM_THREADS=1"}
	c.Dir = filepath.Clean("/work")
	out := &cappedBuffer{max: 256 << 10}
	errout := &cappedBuffer{max: 16 << 10}
	c.Stdout = out
	c.Stderr = errout
	if e := c.Run(); e != nil {
		return nil, e
	}
	return out.Bytes(), nil
}
