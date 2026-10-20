package media

import (
	"context"
	"errors"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func referenceTestRunner(t *testing.T, ctx context.Context, cpu int) *referenceRunner {
	t.Helper()
	limiter, e := referenceExecutable("prlimit")
	if e != nil {
		t.Fatal(e)
	}
	return &referenceRunner{ctx: ctx, budget: domain.ReferenceVideoBudgetV1{CPUSeconds: cpu}, limiter: limiter, dir: t.TempDir()}
}
func TestReferenceVideoProcessCPUWallCancellationAndEnvironment(t *testing.T) {
	referenceTestLinux(t)
	t.Run("cpu hard limit", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		r := referenceTestRunner(t, ctx, 1)
		b := &boundedOutput{limit: 100}
		start := time.Now()
		if e := r.run("/bin/sh", []string{"-c", "while :; do :; done"}, b); e == nil {
			t.Fatal("CPU limiter did not reject")
		}
		if time.Since(start) > 4*time.Second {
			t.Fatal("CPU limit used wall timeout")
		}
	})
	t.Run("cancel child process group", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		r := referenceTestRunner(t, ctx, 10)
		pidfile := filepath.Join(r.dir, "child.pid")
		done := make(chan error, 1)
		go func() {
			done <- r.run("/bin/sh", []string{"-c", "sleep 30 & echo $! > child.pid; wait"}, &boundedOutput{limit: 100})
		}()
		deadline := time.Now().Add(3 * time.Second)
		var pid []byte
		for time.Now().Before(deadline) {
			b, e := os.ReadFile(pidfile)
			if e == nil {
				pid = b
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
		select {
		case e := <-done:
			if !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("cancel did not end process")
		}
		if len(pid) == 0 {
			t.Fatal("child never started")
		}
		n, e := strconv.Atoi(strings.TrimSpace(string(pid)))
		if e != nil {
			t.Fatal(e)
		}
		stat, e := os.ReadFile("/proc/" + strconv.Itoa(n) + "/stat")
		if e == nil && !strings.Contains(string(stat), ") Z ") {
			t.Fatal("child remains active", string(stat))
		}
	})
	t.Run("wall timeout", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		r := referenceTestRunner(t, ctx, 10)
		if e := r.run("/bin/sh", []string{"-c", "sleep 30"}, &boundedOutput{limit: 100}); !errors.Is(e, context.DeadlineExceeded) {
			t.Fatal(e)
		}
	})
	t.Run("output bounded and no provider env", func(t *testing.T) {
		t.Setenv("ORAFO_PROVIDER_TEST_SECRET", "must-not-inherit")
		r := referenceTestRunner(t, context.Background(), 10)
		b := &boundedOutput{limit: 4096}
		if e := r.run("/usr/bin/env", nil, b); e != nil {
			t.Fatal(e)
		}
		if strings.Contains(b.String(), "must-not-inherit") || strings.Contains(b.String(), "ORAFO_PROVIDER_TEST_SECRET") {
			t.Fatal("inherited provider environment")
		}
		if e := r.run("/bin/sh", []string{"-c", "while :; do echo abcdefghijklmnop; done"}, &boundedOutput{limit: 32}); e == nil {
			t.Fatal("unbounded output")
		}
	})
}
