package media

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPictureMotionV5BoundsEveryActualInputDecoder(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("actual Linux FFmpeg argument capture")
	}
	real, err := exec.LookPath(env("ORAFO_FFMPEG", "ffmpeg"))
	if err != nil {
		t.Fatal(err)
	}
	root := motionV5Evidence(t)
	fixture, resolve, compiler, sources := motionV5Fixture(t, root)
	snap := paritySnapshot(sources, []parityClip{{Source: "motion", Start: 17, Duration: 1001, Rate: integerRat(1), Gain: 1}, {Source: "motion", Start: 39, Duration: 979, Rate: integerRat(1), Gain: 1}})
	// Both usages bind the exact same source bytes while retaining separate
	// input decoders and local windows.
	for _, row := range snap.Clips {
		row["visual"], row["pictureMotion"] = fixture.Clips[0]["visual"], fixture.Clips[0]["pictureMotion"]
	}
	ctx := context.Background()
	plan, err := compiler.CompileV5(ctx, snap, Options{Mode: "final", Width: 320, Height: 180}, resolve)
	if err != nil {
		t.Fatal(err)
	}
	capture, wrapper := filepath.Join(root, "actual-render-argv.txt"), filepath.Join(root, "ffmpeg-capture.sh")
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
	script := fmt.Sprintf("#!/bin/sh\nfor arg do\n if [ \"$arg\" = '-/filter_complex' ] || [ \"$arg\" = '-filter_complex_script' ]; then\n  printf '%%s\\n' \"$@\" > %s\n fi\ndone\nexec %s \"$@\"\n", quote(capture), quote(real))
	if err = os.WriteFile(wrapper, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORAFO_FFMPEG", wrapper)
	if _, err = RenderFromPlanV5(ctx, plan, resolve, filepath.Join(root, "result.mp4"), compiler); err != nil {
		t.Fatal(err)
	}
	bytes, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimSuffix(string(bytes), "\n"), "\n")
	inputs, start := 0, 0
	for i, arg := range args {
		if arg != "-i" {
			continue
		}
		bound := false
		for j := start; j+1 < i; j++ {
			if args[j] == "-threads" {
				if args[j+1] != "1" {
					t.Fatal("input decoder thread count differs", inputs, args[j+1])
				}
				bound = true
			}
		}
		if !bound {
			t.Fatal("actual FFmpeg input lacks its own decoder bound", inputs)
		}
		inputs++
		start = i + 2
	}
	if inputs != len(plan.Usages) || inputs != 2 {
		t.Fatal("actual source input count changed", inputs)
	}
	for _, arg := range args[start:] {
		if arg == "-threads" || arg == "-threads:v" {
			t.Fatal("decoder fix changed encoder threading")
		}
	}
}
