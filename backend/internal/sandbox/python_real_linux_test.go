//go:build linux

package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func realPythonDriver(t *testing.T) *RunscDriver {
	t.Helper()
	path := os.Getenv("ORAFO_PYTHON_SANDBOX_REAL_PROFILE")
	if path == "" {
		t.Skip("explicit verified Python runsc profile required; not an isolation pass")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var cfg DriverConfig
	if json.Unmarshal(b, &cfg) != nil || cfg.Profile != PythonProfile {
		t.Fatal("Python profile required")
	}
	cfg.Root = t.TempDir()
	driver, e := NewRunscDriver(cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if t.Failed() {
			paths, _ := filepath.Glob(filepath.Join(cfg.Root, "operations", "*", "runtime.log"))
			for _, path := range paths {
				if b, e := os.ReadFile(path); e == nil {
					if len(b) > 2048 {
						b = b[:2048]
					}
					t.Log("bounded real runtime diagnostic:", string(b))
				}
			}
		}
	})
	return driver
}
func TestRealPythonRunscSuccessAndIsolation(t *testing.T) {
	d := realPythonDriver(t)
	t.Setenv("ORAFO_PYTHON_CANARY", "synthetic-not-a-secret-must-not-reach-code")
	code := `import os,sys,json,socket,hashlib,importlib.util
def denied(path,mode='r'):
    try:
        with open(path,mode) as f: f.write('bad') if mode!='r' else f.read()
        return False
    except (OSError,PermissionError): return True
checks={'uid':os.getuid()==65532,'env':not os.getenv('ORAFO_PYTHON_CANARY'),'noSocket':not os.path.exists('/var/run/docker.sock'),'noHome':not os.path.exists('/root/.ssh'),'noShell':not os.path.exists('/bin/sh'),'noPip':importlib.util.find_spec('pip') is None,'flags':sys.flags.isolated==1 and sys.flags.no_site==1 and sys.flags.dont_write_bytecode==1,'inputRO':denied('/input/asset-00','ab'),'rootRO':denied('/etc/forbidden','w'),'reportProtected':denied('/output/report.json','w')}
try: os.unlink('/output/report.json'); checks['reportUnlink']=False
except OSError: checks['reportUnlink']=True
with open('/proc/self/status') as f: checks['caps']=all(int(x.split()[1],16)==0 for x in f if x.startswith(('CapEff:','CapPrm:','CapAmb:')))
s=socket.socket();s.settimeout(.3)
try: s.connect(('1.1.1.1',443));checks['network']=False
except OSError: checks['network']=True
s.close()
with open('/input/manifest.json') as f: m=json.load(f)
with open(m['files'][0]['path'],'rb') as f: data=f.read()
checks['inputHash']=hashlib.sha256(data).hexdigest()==m['files'][0]['sha256']
assert all(checks.values()),checks
with open('/output/result.json','w') as f:json.dump(checks,f)
with open('/output/result.txt','w') as f:f.write('stdlib offline verified')
with open('/output/result.png','wb') as f:f.write(data)
sys.stdout.write('x'*100000);sys.stderr.write('y'*100000)
`
	r := pythonRequest(t, code)
	r.OperationID = "python-isolation"
	r.Outputs = append(r.Outputs, PythonOutputSpec{Slot: "result-text", MediaType: "text/plain"}, PythonOutputSpec{Slot: "result-image", MediaType: "image/png"})
	o, e := d.Execute(context.Background(), r)
	if e != nil || o.State != "succeeded" || !o.Sealed || !o.TerminationProven || len(o.Outputs) != 3 {
		t.Fatalf("real runsc failed: state=%s code=%s error=%v root=%s", o.State, o.ErrorCode, e, d.config.Root)
	}
	v, e := ValidatePythonOutputs(r, o.Report, o.Outputs)
	if e != nil || v.StdoutDroppedBytes < 80000 || v.StderrDroppedBytes < 80000 || len(v.Stdout) != MaxPythonStdioBytes || len(v.Stderr) != MaxPythonStdioBytes {
		t.Fatalf("stdio/import bound: %+v %v", v, e)
	}
	var checks map[string]bool
	if json.Unmarshal(o.Outputs[0].Data, &checks) != nil || len(checks) < 10 {
		t.Fatal("missing actual probes")
	}
	for k, v := range checks {
		if !v {
			t.Fatal("isolation failed", k)
		}
	}
	if strings.Contains(string(o.Report), "synthetic-not-a-secret") {
		t.Fatal("host environment leaked")
	}
}
func TestRealPythonRunscFailureBoundaries(t *testing.T) {
	d := realPythonDriver(t)
	for _, tc := range []struct{ name, code string }{
		{"nonzero", "raise SystemExit(7)"},
		{"invalid-json", "open('/output/result.json','w').write('{}{}')"},
		{"symlink", "import os;os.symlink('/input/asset-00','/output/result.json')"},
		{"oversize", "open('/output/result.json','w').write('x'*(1048576+1))"},
		{"extra-file", "open('/output/result.json','w').write('{}');open('/output/extra','w').write('x')"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pythonRequest(t, tc.code)
			r.OperationID = "python-failure-" + tc.name
			o, e := d.Execute(context.Background(), r)
			if e != nil || o.State != "failed" || !o.TerminationProven || len(o.Outputs) != 0 {
				t.Fatalf("invalid result exposed: state=%s code=%s error=%v", o.State, o.ErrorCode, e)
			}
		})
	}
}
func TestRealPythonRunscCancelTreeAndDedup(t *testing.T) {
	d := realPythonDriver(t)
	j, e := OpenJournal(filepath.Join(d.config.Root, "journal"))
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	s, e := NewService(j, d, "synthetic-python-service-token-32-characters")
	if e != nil {
		t.Fatal(e)
	}
	r := pythonRequest(t, "import subprocess,sys,time\nsubprocess.Popen([sys.executable,'-I','-S','-B','-c','import time;time.sleep(90)'])\nwhile True: time.sleep(.1)")
	r.OperationID = "python-cancel-tree"
	if _, e = s.Start(context.Background(), r); e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(20 * time.Second)
	observed := false
	for time.Now().Before(deadline) {
		b, e := d.command(context.Background(), "list", "--format=json").Output()
		if e == nil && strings.Contains(string(b), d.name(r.OperationID)) {
			observed = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !observed {
		t.Fatal("no real runtime observed")
	}
	if _, e = s.Cancel(context.Background(), r.OperationID); e != nil {
		t.Fatal(e)
	}
	var o Operation
	for time.Now().Before(deadline) {
		o, e = s.Get(context.Background(), r.OperationID)
		if e == nil && o.Terminal() {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if o.State != "cancelled" || !o.TerminationProven || len(o.Outputs) != 0 || len(o.Report) != 0 {
		t.Fatalf("cancel not proven: %+v %v", o, e)
	}
	before, e := os.ReadFile(filepath.Join(d.config.Root, "operations", r.OperationID, "deadline"))
	if e != nil {
		t.Fatal(e)
	}
	replayed, e := s.Start(context.Background(), r)
	if e != nil || replayed.State != o.State {
		t.Fatal("dedup changed state", e)
	}
	after, _ := os.ReadFile(filepath.Join(d.config.Root, "operations", r.OperationID, "deadline"))
	if string(before) != string(after) {
		t.Fatal("reexecuted cancelled original")
	}
	r.Program.Code += "\n# changed"
	r.Program.SHA256 = Sum([]byte(r.Program.Code))
	if _, e = s.Start(context.Background(), r); ErrorCode(e) != "idempotency_conflict" {
		t.Fatal("conflicting code accepted", e)
	}
	if e = d.stopInstance(context.Background(), r.OperationID); e != nil {
		t.Fatal("runtime descendants remain", e)
	}
}

func TestRealPythonRunscMemoryHasNoSwapEscape(t *testing.T) {
	d := realPythonDriver(t)
	r := pythonRequest(t, "a=[]\nwhile True:\n b=bytearray(1024*1024)\n for i in range(0,len(b),4096): b[i]=1\n a.append(b)\n")
	r.OperationID = "python-real-oom"
	var observedOOM atomic.Bool
	var observedSwap atomic.Bool
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		path := filepath.Join("/sys/fs/cgroup/orafo-sandbox-20261018", d.name(r.OperationID))
		for {
			select {
			case <-stop:
				return
			default:
			}
			if b, e := os.ReadFile(filepath.Join(path, "memory.swap.max")); e == nil && strings.TrimSpace(string(b)) == "0" {
				observedSwap.Store(true)
			}
			if b, e := os.ReadFile(filepath.Join(path, "memory.events")); e == nil {
				for _, line := range strings.Split(string(b), "\n") {
					fields := strings.Fields(line)
					if len(fields) == 2 && fields[0] == "oom_kill" && fields[1] != "0" {
						observedOOM.Store(true)
					}
				}
			}
			time.Sleep(time.Millisecond)
		}
	}()
	o, e := d.Execute(context.Background(), r)
	close(stop)
	<-done
	if e != nil || o.State != "failed" || !o.TerminationProven || !observedOOM.Load() || !observedSwap.Load() {
		t.Fatalf("OOM not proved: state=%s code=%s oom=%v swapZero=%v error=%v", o.State, o.ErrorCode, observedOOM.Load(), observedSwap.Load(), e)
	}
}

func TestRealPythonDaemonRestartNeverReexecutes(t *testing.T) {
	d := realPythonDriver(t)
	cfg := d.config
	b, _ := json.Marshal(cfg)
	configPath := filepath.Join(cfg.Root, "profile.json")
	if e := os.WriteFile(configPath, b, 0600); e != nil {
		t.Fatal(e)
	}
	token := "synthetic-python-crash-token-32-characters"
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
	client := NewPythonHTTPClient("http://"+address, token)
	client.AllowLoopbackHTTP = true
	start := func() *exec.Cmd {
		cmd := exec.Command(filepath.Join(cfg.RootFS, "opt", "orafo", "sandboxd"), "--profile", configPath, "--token-file", tokenPath, "--listen", address, "--test-loopback")
		cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C", "ORAFO_SANDBOX_TEST_PROFILE=true"}
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
		if e := cmd.Start(); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				_ = cmd.Process.Signal(syscall.SIGTERM)
				_ = cmd.Wait()
			}
		})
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
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("owned Python daemon did not become ready")
		return nil
	}
	r := pythonRequest(t, "import subprocess,sys,time\nsubprocess.Popen([sys.executable,'-I','-S','-B','-c','import time;time.sleep(90)'])\nwhile True: time.sleep(.1)")
	r.OperationID = "python-real-daemon-crash"
	daemon := start()
	if _, e := client.Start(context.Background(), r); e != nil {
		t.Fatal(e)
	}
	observed := false
	for until := time.Now().Add(15 * time.Second); time.Now().Before(until); {
		b, e := d.command(context.Background(), "state", d.name(r.OperationID)).Output()
		if e == nil && bytes.Contains(b, []byte(`"running"`)) {
			observed = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !observed {
		t.Fatal("no real guest observed before daemon SIGKILL")
	}
	if e := daemon.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	_ = daemon.Wait()
	cleaned := false
	marker := filepath.Join(cfg.Root, "operations", r.OperationID, "termination-proven")
	for until := time.Now().Add(20 * time.Second); time.Now().Before(until); {
		if _, e := os.Stat(marker); e == nil {
			cleaned = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !cleaned {
		t.Fatal("watchdog did not terminate actual Python tree")
	}
	_ = start()
	o, e := client.Get(context.Background(), r.OperationID)
	if e != nil || o.State != "unknown" {
		t.Fatal("restart lost original unknown", o.State, e)
	}
	o, e = client.Cancel(context.Background(), r.OperationID)
	if e != nil || o.State != "cancelled" || !o.TerminationProven {
		t.Fatal("original termination not proven", o.State, e)
	}
	again, e := client.Start(context.Background(), r)
	if e != nil || again.State != "cancelled" || again.RequestHash != o.RequestHash || len(again.Outputs) != 0 {
		t.Fatal("replayed original", again.State, e)
	}
	entries, e := os.ReadDir(filepath.Join(cfg.Root, "operations"))
	if e != nil || len(entries) != 1 {
		t.Fatal("replacement operation appeared", e)
	}
}
