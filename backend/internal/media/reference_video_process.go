package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"orafo/internal/domain"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

var referenceSlots = make(chan struct{}, 2)

type referenceRunner struct {
	ctx                           context.Context
	cpu                           time.Duration
	budget                        domain.ReferenceVideoBudgetV1
	ffmpeg, ffprobe, limiter, dir string
}

func referenceError(code, msg string) error { return domain.E("reference_video_"+code, msg) }
func referenceSHA(b []byte) string          { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func referenceDigest(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		return ""
	}
	return referenceSHA(b)
}
func referenceExecutable(name string) (string, error) {
	p, e := exec.LookPath(name)
	if e != nil {
		return "", domain.E("capability_unavailable", "参考视频分析所需本地工具未安装")
	}
	return p, nil
}
func referenceEnvironment(dir string) []string {
	out := []string{"HOME=" + dir, "TMPDIR=" + dir, "TMP=" + dir, "LANG=C", "LC_ALL=C", "OPENBLAS_NUM_THREADS=1", "OMP_NUM_THREADS=1"}
	if p := os.Getenv("PATH"); p != "" {
		out = append(out, "PATH="+p)
	}
	return out
}

type referenceCancelWriter struct {
	dst    io.Writer
	cancel context.CancelFunc
	err    error
}

func (w *referenceCancelWriter) Write(b []byte) (int, error) {
	n, e := w.dst.Write(b)
	if e != nil {
		w.err = e
		w.cancel()
	}
	return n, e
}
func (r *referenceRunner) run(binary string, args []string, output io.Writer) error {
	if e := r.ctx.Err(); e != nil {
		return e
	}
	left := time.Duration(r.budget.CPUSeconds)*time.Second - r.cpu
	seconds := int(left / time.Second)
	if seconds < 1 {
		return referenceError("budget_exceeded", "累计CPU预算不足以启动下一次解码")
	}
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()
	cmd, e := referenceCommand(ctx, r.limiter, binary, seconds, args)
	if e != nil {
		return e
	}
	cmd.Env = referenceEnvironment(r.dir)
	cmd.Dir = r.dir
	w := &referenceCancelWriter{dst: output, cancel: cancel}
	cmd.Stdout = w
	stderr := &boundedOutput{limit: 16 << 10}
	cmd.Stderr = &referenceCancelWriter{dst: stderr, cancel: cancel}
	e = cmd.Run()
	if cmd.ProcessState != nil {
		r.cpu += cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	}
	if w.err != nil {
		return w.err
	}
	if r.ctx.Err() != nil {
		return r.ctx.Err()
	}
	if r.cpu > time.Duration(r.budget.CPUSeconds)*time.Second {
		return referenceError("budget_exceeded", "累计CPU预算已用完")
	}
	if e != nil {
		return referenceError("decode_failed", "本地媒体工具失败或达到硬资源限制，未返回可用分析")
	}
	return nil
}
func (r *referenceRunner) tool(binary string, versionArgs []string) (ReferenceVideoToolV1, error) {
	var v ReferenceVideoToolV1
	f, e := os.Open(binary)
	if e != nil {
		return v, e
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 64<<10)
	for {
		if e = r.ctx.Err(); e != nil {
			return v, e
		}
		n, er := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if errors.Is(er, io.EOF) {
			break
		}
		if er != nil {
			return v, er
		}
	}
	v.SHA256 = hex.EncodeToString(h.Sum(nil))
	b := &boundedOutput{limit: 32 << 10}
	if e = r.run(binary, versionArgs, b); e != nil {
		return v, e
	}
	v.VersionSHA256 = referenceSHA(b.Bytes())
	v.Version = strings.Split(strings.TrimSpace(b.String()), "\n")[0]
	return v, nil
}
func (r *referenceRunner) profile() (ReferenceVideoProfileV1, error) {
	v := ReferenceVideoProfileV1{PNGEncoder: runtime.Version() + "/image-png-best-speed", Platform: runtime.GOOS + "/" + runtime.GOARCH, Algorithm: domain.ReferenceVideoAlgorithmV1, PixelFormat: "rgb24-native-no-autorotate"}
	var e error
	if v.FFmpeg, e = r.tool(r.ffmpeg, []string{"-version"}); e != nil {
		return v, e
	}
	if v.FFprobe, e = r.tool(r.ffprobe, []string{"-version"}); e != nil {
		return v, e
	}
	if v.Limiter, e = r.tool(r.limiter, []string{"--version"}); e != nil {
		return v, e
	}
	v.Digest = referenceDigest(v)
	return v, nil
}

// Each process output is bounded while it is being produced, not after allocation.
type referenceLines struct {
	line  []byte
	total int
	each  func(string) error
}

func (w *referenceLines) Write(p []byte) (int, error) {
	n := len(p)
	w.total += n
	if w.total > 8<<20 {
		return 0, referenceError("budget_exceeded", "逐帧证据输出超过8MiB")
	}
	for _, b := range p {
		if b == '\n' {
			if e := w.each(strings.TrimSuffix(string(w.line), "\r")); e != nil {
				return 0, e
			}
			w.line = w.line[:0]
		} else {
			w.line = append(w.line, b)
			if len(w.line) > 16<<10 {
				return 0, referenceError("invalid_media", "逐帧记录异常过长")
			}
		}
	}
	return n, nil
}
func (w *referenceLines) finish() error {
	if len(w.line) != 0 {
		return referenceError("invalid_media", "逐帧记录未完整结束")
	}
	return nil
}
