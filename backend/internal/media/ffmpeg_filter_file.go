package media

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type filterFileTool struct {
	path     string
	size     int64
	modified int64
}

// This caches only CLI transport capability, never a plan, command or Run.
// Replacement file metadata invalidates the choice; failed/cancelled probes do
// not cache a fallback and never cause an actual media render to be retried.
type filterFileCapabilityCache struct {
	sync.Mutex
	options  map[filterFileTool]string
	inflight map[filterFileTool]*filterFileProbe
}

type filterFileProbe struct {
	done   chan struct{}
	option string
	err    error
}

func (c *filterFileCapabilityCache) option(ctx context.Context, tool filterFileTool, probe func(context.Context, string) (string, error)) (string, error) {
	c.Lock()
	if err := ctx.Err(); err != nil {
		c.Unlock()
		return "", err
	}
	if option := c.options[tool]; option != "" {
		c.Unlock()
		return option, nil
	}
	if pending := c.inflight[tool]; pending != nil {
		c.Unlock()
		// A waiter's context never cancels the probe owner's work.
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-pending.done:
			if err := ctx.Err(); err != nil {
				return "", err
			}
			return pending.option, pending.err
		}
	}
	if c.inflight == nil {
		c.inflight = make(map[filterFileTool]*filterFileProbe)
	}
	pending := &filterFileProbe{done: make(chan struct{})}
	c.inflight[tool] = pending
	c.Unlock()

	option, err := probe(ctx, tool.path)
	if err == nil {
		err = ctx.Err()
	}
	c.Lock()
	if err == nil {
		if c.options == nil {
			c.options = make(map[filterFileTool]string)
		}
		c.options[tool] = option
	} else {
		option = ""
	}
	pending.option, pending.err = option, err
	delete(c.inflight, tool)
	close(pending.done)
	c.Unlock()
	return option, err
}

var filterFileCapabilities filterFileCapabilityCache

func ffmpegFilterFileArgs(ctx context.Context, file string) ([]string, error) {
	bin, err := exec.LookPath(env("ORAFO_FFMPEG", "ffmpeg"))
	if err != nil {
		return nil, err
	}
	bin, err = filepath.Abs(bin)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(bin)
	if err != nil {
		return nil, err
	}
	option, err := filterFileCapabilities.option(ctx, filterFileTool{bin, info.Size(), info.ModTime().UnixNano()}, probeFilterFileOption)
	if err != nil {
		return nil, fmt.Errorf("FFmpeg filter-file capability unavailable: %w", err)
	}
	return []string{option, file}, nil
}

func probeFilterFileOption(ctx context.Context, bin string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	help, err := exec.CommandContext(ctx, bin, "-hide_banner", "-h", "full").CombinedOutput()
	if err != nil {
		return "", err
	}
	modern := false
	for _, line := range strings.Split(string(help), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "-filter_complex_script" {
			// Preserve the existing transport on Ubuntu/bookworm and other
			// deployed tools that still explicitly advertise this capability.
			return "-filter_complex_script", nil
		}
		modern = modern || fields[0] == "-filter_complex"
	}
	if !modern {
		return "", fmt.Errorf("complex filter graphs are not advertised")
	}
	// Generic file-valued options are not separately listed in full help.
	// Verify the replacement before opening any real source or output. This
	// bounded, synthetic null-output probe is not a retry of the user's render.
	file, err := os.CreateTemp("", "orafo-filter-option-*.txt")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString("color=s=2x2:r=1:d=1[vout]")
	closeErr := file.Close()
	if writeErr != nil {
		return "", writeErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	cmd := exec.CommandContext(ctx, bin, "-hide_banner", "-loglevel", "error", "-nostdin", "-/filter_complex", file.Name(), "-map", "[vout]", "-frames:v", "1", "-f", "null", "-")
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("file-valued option probe failed: %w: %s", err, stderr.String())
	}
	return "-/filter_complex", nil
}
