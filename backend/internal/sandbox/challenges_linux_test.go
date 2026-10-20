package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// This entrypoint exists only in the test binary, never in sandboxd's profile.
func init() {
	if os.Getenv("ORAFO_SANDBOX_PROBE_SLEEP") == "true" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	if os.Getenv("ORAFO_SANDBOX_PROBE_GUEST") == "true" {
		if e := runIsolationProbe(); e != nil {
			os.Exit(7)
		}
		os.Exit(0)
	}
}
func runIsolationProbe() error {
	mode := os.Getenv("ORAFO_SANDBOX_PROBE_MODE")
	if mode == "memory" {
		_, _ = os.Stdout.Write([]byte("memory-allocation-started\n"))
		time.Sleep(500 * time.Millisecond)
		b := make([]byte, 256<<20)
		for i := 0; i < len(b); i += 4096 {
			b[i] = 1
		}
		time.Sleep(time.Second)
		runtime.KeepAlive(b)
		_, _ = os.Stdout.Write([]byte("memory-allocation-succeeded\n"))
		return nil
	}
	if mode == "logs" {
		b := bytes.Repeat([]byte("L"), 8192)
		for {
			if _, e := os.Stdout.Write(b); e != nil {
				return e
			}
		}
	}
	facts := map[string]bool{"nonRoot": os.Getuid() == 65532, "noHostToken": os.Getenv("ORAFO_SANDBOX_TOKEN") == ""}
	_, e := os.ReadFile(os.Getenv("ORAFO_SANDBOX_PROBE_SENTINEL"))
	facts["noHostFile"] = e != nil
	_, e = os.Stat("/mnt/c/Users")
	facts["noWindowsHome"] = e != nil
	_, e = os.Stat("/var/run/docker.sock")
	facts["noControlSocket"] = e != nil
	e = os.WriteFile("/etc/forbidden", []byte("x"), 0600)
	facts["readOnlyRoot"] = e != nil
	e = os.WriteFile("/input/manifest.json", []byte("x"), 0600)
	facts["readOnlyInput"] = e != nil
	status, _ := os.ReadFile("/proc/self/status")
	facts["noCapabilities"] = strings.Contains(string(status), "CapEff:\t0000000000000000")
	for _, address := range []string{"127.0.0.1:8810", "169.254.169.254:80", "1.1.1.1:443"} {
		c, e := net.DialTimeout("tcp", address, 250*time.Millisecond)
		facts["networkDenied:"+address] = e != nil
		if c != nil {
			c.Close()
		}
	}
	facts["outputHardLimit"] = fillUntilRejected("/output/fill", 17)
	facts["scratchHardLimit"] = fillUntilRejected("/work/fill", 257)
	if mode == "pids" {
		_, _ = os.Stdout.Write([]byte("fork-challenge-started\n"))
		var children []*exec.Cmd
		rejected := false
		for i := 0; i < 65; i++ {
			c := exec.Command("/opt/orafo/probe")
			c.Env = []string{"ORAFO_SANDBOX_PROBE_SLEEP=true"}
			if e = c.Start(); e != nil {
				rejected = errors.Is(e, syscall.EAGAIN)
				break
			}
			children = append(children, c)
		}
		for _, c := range children {
			_ = c.Process.Kill()
			_ = c.Wait()
		}
		facts["pidsHardLimit"] = rejected
		facts["forkRejectedWithEAGAIN"] = rejected
	}
	b, _ := json.Marshal(facts)
	if e = os.WriteFile("/output/challenge.json", b, 0600); e != nil {
		return e
	}
	for _, pass := range facts {
		if !pass {
			return fmt.Errorf("challenge failed")
		}
	}
	return nil
}
func fillUntilRejected(path string, megabytes int) bool {
	var files []string
	var f *os.File
	defer func() {
		if f != nil {
			f.Close()
		}
		for _, name := range files {
			_ = os.Remove(name)
		}
	}()
	chunk := make([]byte, 1<<20)
	for i := 0; i < megabytes; i++ {
		if i%8 == 0 {
			if f != nil {
				f.Close()
			}
			name := fmt.Sprintf("%s-%02d", path, i/8)
			var e error
			f, e = os.Create(name)
			if e != nil {
				return true
			}
			files = append(files, name)
		}
		if _, e := f.Write(chunk); e != nil {
			return true
		}
	}
	return false
}

func realConfig(t *testing.T) DriverConfig {
	t.Helper()
	path := os.Getenv("ORAFO_SANDBOX_RUNSC_PROFILE")
	if path == "" {
		t.Skip("explicit verified runsc required; not an isolation pass")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var c DriverConfig
	if json.Unmarshal(b, &c) != nil {
		t.Fatal("invalid test profile")
	}
	return c
}
func copyTestRoot(t *testing.T, source, target string) {
	t.Helper()
	if e := filepath.WalkDir(source, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		rel, _ := filepath.Rel(source, path)
		dest := filepath.Join(target, rel)
		if d.IsDir() {
			return os.MkdirAll(dest, 0755)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("test root is not allowlisted regular files")
		}
		in, e := os.Open(path)
		if e != nil {
			return e
		}
		defer in.Close()
		out, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
		if e != nil {
			return e
		}
		_, e = io.Copy(out, in)
		closeErr := out.Close()
		if e != nil {
			return e
		}
		return closeErr
	}); e != nil {
		t.Fatal(e)
	}
}
func probeDriver(t *testing.T) *RunscDriver {
	t.Helper()
	base := realConfig(t)
	root := t.TempDir()
	rootfs := filepath.Join(root, "rootfs")
	copyTestRoot(t, base.RootFS, rootfs)
	if e := os.Chmod(filepath.Join(rootfs, "etc"), 0777); e != nil {
		t.Fatal(e)
	}
	self, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(self)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(rootfs, "opt", "orafo", "probe"), b, 0755); e != nil {
		t.Fatal(e)
	}
	cfg, e := MakeProfile(rootfs, base.Runsc, filepath.Join(root, "data"))
	if e != nil {
		t.Fatal(e)
	}
	d, e := NewRunscDriver(cfg)
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func runProbe(t *testing.T, d *RunscDriver, mode string, memory int64, timeout time.Duration) (map[string]bool, string) {
	t.Helper()
	id := "probe-" + mode
	dir := filepath.Join(d.config.Root, "operations", id)
	input := filepath.Join(dir, "input")
	output := filepath.Join(dir, "output")
	if e := os.MkdirAll(input, 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.MkdirAll(output, 0777); e != nil {
		t.Fatal(e)
	}
	if e := syscall.Mount("tmpfs", output, "tmpfs", syscall.MS_NODEV|syscall.MS_NOSUID|syscall.MS_NOEXEC, "size=16777216,mode=0777"); e != nil {
		t.Fatal(e)
	}
	defer syscall.Unmount(output, 0)
	if e := os.WriteFile(filepath.Join(input, "manifest.json"), []byte("immutable"), 0666); e != nil {
		t.Fatal(e)
	}
	if e := os.Chmod(filepath.Join(input, "manifest.json"), 0666); e != nil {
		t.Fatal(e)
	}
	sentinel := filepath.Join(t.TempDir(), "host-only")
	if e := os.WriteFile(sentinel, []byte("synthetic secret"), 0600); e != nil {
		t.Fatal(e)
	}
	spec := d.spec(input, output, d.name(id))
	process := spec["process"].(map[string]any)
	process["args"] = []string{"/opt/orafo/probe"}
	process["env"] = []string{"PATH=/usr/bin:/bin", "ORAFO_SANDBOX_PROBE_GUEST=true", "ORAFO_SANDBOX_PROBE_MODE=" + mode, "ORAFO_SANDBOX_PROBE_SENTINEL=" + sentinel}
	if memory > 0 {
		spec["linux"].(map[string]any)["resources"].(map[string]any)["memory"] = map[string]any{"limit": memory, "swap": memory}
	}
	b, _ := json.Marshal(spec)
	if e := os.WriteFile(filepath.Join(dir, "config.json"), b, 0600); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := d.command(ctx, "run", "--bundle", dir, d.name(id))
	logs := &boundedLog{max: 32 << 10}
	cmd.Stdout = logs
	cmd.Stderr = logs
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	var observedLimit, observedSwap string
	var pidsMaxEvents, oomKills int64
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	var runErr error
	observe := func() {
		base := "/sys/fs/cgroup/orafo-sandbox-20261018/" + d.name(id)
		if raw, e := os.ReadFile(base + "/memory.max"); e == nil {
			observedLimit = strings.TrimSpace(string(raw))
		}
		if raw, e := os.ReadFile(base + "/memory.swap.max"); e == nil {
			observedSwap = strings.TrimSpace(string(raw))
		}
		for file, target := range map[string]*int64{"pids.events": &pidsMaxEvents, "memory.events": &oomKills} {
			if raw, e := os.ReadFile(base + "/" + file); e == nil {
				parts := strings.Fields(string(raw))
				for i := 0; i+1 < len(parts); i += 2 {
					if (file == "pids.events" && parts[i] == "max") || (file == "memory.events" && parts[i] == "oom_kill") {
						n, _ := strconv.ParseInt(parts[i+1], 10, 64)
						if n > *target {
							*target = n
						}
					}
				}
			}
		}
	}
	for {
		observe()
		select {
		case runErr = <-wait:
			observe()
			goto waited
		case <-time.After(2 * time.Millisecond):
		}
	}
waited:
	cleanup, done := context.WithTimeout(context.Background(), 15*time.Second)
	defer done()
	if e := d.stopInstance(cleanup, id); e != nil {
		t.Fatal(e)
	}
	if mode == "memory" {
		if runErr == nil || observedLimit != strconv.FormatInt(memory, 10) || observedSwap != "0" || !strings.Contains(logs.String(), "memory-allocation-started") || strings.Contains(logs.String(), "memory-allocation-succeeded") || oomKills == 0 {
			t.Fatalf("memory allocation was not stopped by observed cgroup OOM: err=%v observed=%s oomKills=%d logs=%s", runErr, observedLimit, oomKills, logs.String())
		}
		return map[string]bool{"memoryAllocationStopped": true, "externalLimitObserved": true, "actualCgroupOOMObserved": true, "swapDisabledObserved": true}, logs.String()
	}
	if mode == "pids" && runErr != nil {
		if pidsMaxEvents == 0 || !strings.Contains(logs.String(), "fork-challenge-started") {
			t.Fatalf("fork failed without observed hard PID exhaustion: %v maxEvents=%d logs=%s", runErr, pidsMaxEvents, logs.String())
		}
		return map[string]bool{"pidsHardLimit": true, "actualCgroupPidsExhaustion": true, "runtimeTerminationBounded": true}, logs.String()
	}
	if mode == "logs" {
		if logs.Len() != 32<<10 || logs.dropped == 0 {
			t.Fatal("unbounded or unexercised logs", logs.Len(), logs.dropped)
		}
		return map[string]bool{"logsBounded": true, "droppedBytesObserved": true, "childTreeStopped": true}, logs.String()
	}
	raw, e := os.ReadFile(filepath.Join(output, "challenge.json"))
	if e != nil {
		t.Fatalf("probe produced no evidence: %v logs=%s run=%v", e, logs.String(), runErr)
	}
	var facts map[string]bool
	if json.Unmarshal(raw, &facts) != nil {
		t.Fatal("bad challenge evidence")
	}
	for name, pass := range facts {
		if !pass {
			t.Error("actual isolation challenge failed", name)
		}
	}
	if runErr != nil {
		t.Fatalf("probe failed: %v logs=%s facts=%v", runErr, logs.String(), facts)
	}
	return facts, logs.String()
}
func TestRealRunscIsolationChallenges(t *testing.T) {
	d := probeDriver(t)
	t.Setenv("ORAFO_SANDBOX_TOKEN", "synthetic-host-only-token-never-copied")
	results := map[string]any{}
	facts, _ := runProbe(t, d, "boundaries", 0, 20*time.Second)
	results["boundaries"] = facts
	facts, _ = runProbe(t, d, "pids", 0, 20*time.Second)
	results["pids"] = facts
	facts, _ = runProbe(t, d, "memory", 128<<20, 10*time.Second)
	results["memory"] = facts
	facts, _ = runProbe(t, d, "logs", 0, 2*time.Second)
	results["logs"] = facts
	if path := os.Getenv("ORAFO_SANDBOX_EVIDENCE_DIR"); path != "" {
		if e := os.MkdirAll(path, 0700); e != nil {
			t.Fatal(e)
		}
		b, _ := json.MarshalIndent(results, "", "  ")
		if e := os.WriteFile(filepath.Join(path, "actual-isolation.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestRealDaemonCrashStopsOrphanAndNeverReexecutes(t *testing.T) {
	cfg := realConfig(t)
	cfg.Root = filepath.Join(t.TempDir(), "data")
	if e := os.MkdirAll(cfg.Root, 0700); e != nil {
		t.Fatal(e)
	}
	configPath := filepath.Join(cfg.Root, "profile.json")
	b, _ := json.Marshal(cfg)
	if e := os.WriteFile(configPath, b, 0600); e != nil {
		t.Fatal(e)
	}
	token := "synthetic-crash-test-token-with-32bytes"
	tokenPath := filepath.Join(cfg.Root, "token")
	if e := os.WriteFile(tokenPath, []byte(token), 0600); e != nil {
		t.Fatal(e)
	}
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	address := l.Addr().String()
	l.Close()
	client := NewHTTPClient("http://"+address, token)
	client.AllowLoopbackHTTP = true
	start := func() *exec.Cmd {
		cmd := exec.Command(filepath.Join(cfg.RootFS, "opt", "orafo", "sandboxd"), "--profile", configPath, "--token-file", tokenPath, "--listen", address, "--test-loopback")
		cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C", "ORAFO_SANDBOX_TEST_PROFILE=true"}
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
		if e := cmd.Start(); e != nil {
			t.Fatal(e)
		}
		for until := time.Now().Add(10 * time.Second); time.Now().Before(until); {
			req, _ := http.NewRequest("GET", "http://"+address+"/v1/capabilities", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			resp, e := client.HTTP.Do(req)
			if e == nil {
				resp.Body.Close()
				if resp.StatusCode == 200 {
					return cmd
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal("private daemon not ready")
		return nil
	}
	// Many valid large images keep real ffmpeg active long enough to kill the
	// daemon only after the authenticated runtime reports this instance running.
	im := image.NewRGBA(image.Rect(0, 0, 4096, 4096))
	for y := 0; y < 4096; y++ {
		for x := 0; x < 4096; x++ {
			im.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var buf bytes.Buffer
	if e := png.Encode(&buf, im); e != nil {
		t.Fatal(e)
	}
	r := Request{OperationID: "actual-daemon-crash", Manifest: Manifest{SchemaVersion: 1, Files: []InputFile{}}}
	for i := 0; i < 16; i++ {
		r.Manifest.Files = append(r.Manifest.Files, InputFile{AssetID: fmt.Sprintf("asset-%02d", i), Data: buf.Bytes(), SHA256: Sum(buf.Bytes()), MediaType: "image/png"})
	}
	cmd := start()
	if _, e := client.Start(context.Background(), r); e != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal(e)
	}
	driver := &RunscDriver{config: cfg}
	observed := false
	for until := time.Now().Add(15 * time.Second); time.Now().Before(until); {
		raw, e := driver.command(context.Background(), "state", driver.name(r.OperationID)).Output()
		if e == nil && bytes.Contains(raw, []byte(`"running"`)) {
			observed = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !observed {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal("did not observe the real guest before SIGKILL")
	}
	if e := cmd.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	_ = cmd.Wait()
	marker := filepath.Join(cfg.Root, "operations", r.OperationID, "termination-proven")
	cleaned := false
	for until := time.Now().Add(20 * time.Second); time.Now().Before(until); {
		if _, e := os.Stat(marker); e == nil {
			cleaned = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !cleaned {
		t.Fatal("independent watchdog did not stop the orphan")
	}
	restarted := start()
	defer func() { _ = restarted.Process.Signal(syscall.SIGTERM); _ = restarted.Wait() }()
	o, e := client.Get(context.Background(), r.OperationID)
	if e != nil || o.State != "unknown" {
		t.Fatal("restart changed unknown into rerunnable", o.State, e)
	}
	o, e = client.Cancel(context.Background(), r.OperationID)
	if e != nil || o.State != "cancelled" || !o.TerminationProven {
		t.Fatal("cannot stop original orphan after restart", o.State, e)
	}
	again, e := client.Start(context.Background(), r)
	if e != nil || again.State != "cancelled" || again.RequestHash != o.RequestHash {
		t.Fatal("original was re-executed after restart", again.State, e)
	}
	entries, e := os.ReadDir(filepath.Join(cfg.Root, "operations"))
	if e != nil || len(entries) != 1 {
		t.Fatal("unexpected replacement incarnation", e, len(entries))
	}
	if path := os.Getenv("ORAFO_SANDBOX_EVIDENCE_DIR"); path != "" {
		if e := os.MkdirAll(path, 0700); e != nil {
			t.Fatal(e)
		}
		raw, _ := json.MarshalIndent(map[string]any{"observedRealGuest": true, "daemonSIGKILL": true, "watchdogTerminated": true, "restartState": "unknown", "cancelState": o.State, "terminationProven": o.TerminationProven, "sameOperationNotReexecuted": true}, "", "  ")
		if e := os.WriteFile(filepath.Join(path, "actual-daemon-crash.json"), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
