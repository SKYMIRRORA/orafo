package sandbox

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func ValidateOutputs(r Request, report, png []byte) (Report, error) {
	var value Report
	if len(report) == 0 || len(report) > 128<<10 || len(png) == 0 || len(report)+len(png) > MaxOutputBytes {
		return value, failure("output_invalid")
	}
	d := json.NewDecoder(bytes.NewReader(report))
	d.DisallowUnknownFields()
	if d.Decode(&value) != nil || d.Decode(new(any)) != io.EOF || value.SchemaVersion != 1 || value.Profile != Profile || len(value.Files) != len(r.Manifest.Files) {
		return value, failure("output_invalid")
	}
	frames := 0
	for i, f := range r.Manifest.Files {
		v := value.Files[i]
		if v.AssetID != f.AssetID || v.SHA256 != f.SHA256 || v.MediaType != f.MediaType || v.Bytes != len(f.Data) || v.DurationMS < 0 || v.DurationMS > 1800000 || !FrameSizeAllowed(v.Width, v.Height) || v.VideoStreams < 0 || v.VideoStreams > 64 || v.AudioStreams < 0 || v.AudioStreams > 64 {
			return value, failure("output_invalid")
		}
		if strings.HasPrefix(f.MediaType, "audio/") {
			if v.AudioStreams < 1 {
				return value, failure("output_invalid")
			}
		} else if v.VideoStreams < 1 || v.Width < 1 || v.Height < 1 {
			return value, failure("output_invalid")
		}
		if v.VideoStreams > 0 && (f.MediaType == "image/png" || f.MediaType == "image/jpeg" || f.MediaType == "video/mp4" || f.MediaType == "video/webm") {
			frames++
		}
	}
	cols := min(3, frames)
	rows := 1
	if frames == 0 {
		cols = 1
	} else {
		rows = (frames + cols - 1) / cols
	}
	want := SheetReport{Width: cols * 240, Height: rows * 136, Columns: cols, Rows: rows, Frames: frames}
	if value.ContactSheet != want {
		return value, failure("output_invalid")
	}
	c, format, e := image.DecodeConfig(bytes.NewReader(png))
	if e != nil || format != "png" || c.Width != want.Width || c.Height != want.Height {
		return value, failure("output_invalid")
	}
	im, format, e := image.Decode(bytes.NewReader(png))
	if e != nil || format != "png" || im.Bounds().Dx() != want.Width || im.Bounds().Dy() != want.Height {
		return value, failure("output_invalid")
	}
	return value, nil
}

// ImportFrozen reads only an already sealed, writer-free output directory. No
// user path is accepted. Linux opens additionally enforce O_NOFOLLOW+nlink=1.
func ImportFrozen(dir string, r Request) ([]byte, []byte, error) {
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 2 {
		return nil, nil, failure("output_invalid")
	}
	for _, entry := range entries {
		if entry.Name() != "report.json" && entry.Name() != "contact-sheet.png" {
			return nil, nil, failure("output_invalid")
		}
	}
	report, e := readRegular(filepath.Join(dir, "report.json"), 128<<10)
	if e != nil {
		return nil, nil, e
	}
	png, e := readRegular(filepath.Join(dir, "contact-sheet.png"), MaxOutputBytes)
	if e != nil {
		return nil, nil, e
	}
	if _, e = ValidateOutputs(r, report, png); e != nil {
		return nil, nil, e
	}
	return report, png, nil
}
