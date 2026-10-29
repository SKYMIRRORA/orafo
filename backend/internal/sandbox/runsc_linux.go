package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type RunscDriver struct{ config DriverConfig }

func NewRunscDriver(c DriverConfig) (*RunscDriver, error) {
	var actual DriverConfig
	var e error
	if c.Profile == PythonProfile {
		actual, e = MakePythonProfile(c.RootFS, c.Runsc, c.Root)
	} else if c.Profile == "" || c.Profile == Profile {
		actual, e = MakeProfile(c.RootFS, c.Runsc, c.Root)
	} else {
		return nil, failure("profile_unsupported")
	}
	if e != nil {
		return nil, e
	}
	if actual.ProfileDigest != c.ProfileDigest || actual.RootFSDigest != c.RootFSDigest || actual.RuntimeDigest != c.RuntimeDigest {
		return nil, failure("profile_unsupported")
	}
	if os.Geteuid() != 0 {
		return nil, failure("sandbox_unavailable")
	}
	if e = os.MkdirAll(c.Root, 0700); e != nil {
		return nil, e
	}
	if _, e = os.Stat(filepath.Join(c.RootFS, "opt", "orafo", "sandboxd")); e != nil {
		return nil, failure("profile_unsupported")
	}
	if c.Profile == PythonProfile {
		if _, e = os.Stat(filepath.Join(c.RootFS, "usr", "local", "bin", "python3")); e != nil {
			return nil, failure("profile_unsupported")
		}
	}
	return &RunscDriver{config: c}, nil
}
func (d *RunscDriver) ProfileDigest() string { return d.config.ProfileDigest }
func (d *RunscDriver) ProfileName() string {
	if d.config.Profile == "" {
		return Profile
	}
	return d.config.Profile
}
func (d *RunscDriver) name(id string) string { return "orafo-" + Sum([]byte(id))[:32] }
func (d *RunscDriver) command(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, d.config.Runsc, append([]string{"--root=" + filepath.Join(d.config.Root, "runtime"), "--platform=systrap", "--network=none", "--directfs=false", "--gofer-network-namespace=new"}, args...)...)
	c.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C", "HOME=" + d.config.Root}
	c.Dir = d.config.Root
	return c
}
func (d *RunscDriver) Stop(ctx context.Context, id string) error {
	if e := d.stopInstance(ctx, id); e != nil {
		return e
	}
	output := filepath.Join(d.config.Root, "operations", id, "output")
	if e := syscall.Unmount(output, 0); e != nil && !errors.Is(e, syscall.EINVAL) && !errors.Is(e, syscall.ENOENT) {
		return failure("cleanup_unknown")
	}
	return d.markComplete(id)
}
func (d *RunscDriver) stopInstance(ctx context.Context, id string) error {
	if !ValidateID(id) {
		return failure("input_invalid")
	}
	name := d.name(id)
	_ = d.command(ctx, "kill", "--all", name, "KILL").Run()
	if e := d.command(ctx, "delete", "--force", name).Run(); e != nil {
		// This query is against the authenticated local runtime store, never a
		// guest report or an HTTP 404. Failed/corrupt queries remain unknown.
		b, queryErr := d.command(ctx, "list", "--format=json").Output()
		if queryErr != nil {
			return failure("termination_unknown")
		}
		var states []struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(b, &states) != nil {
			return failure("termination_unknown")
		}
		for _, state := range states {
			if state.ID == name {
				return failure("termination_unknown")
			}
		}
	}
	return nil
}
func (d *RunscDriver) markComplete(id string) error {
	if !ValidateID(id) {
		return failure("input_invalid")
	}
	dir := filepath.Join(d.config.Root, "operations", id)
	if _, e := os.Stat(dir); errors.Is(e, os.ErrNotExist) {
		return nil
	} else if e != nil {
		return e
	}
	input := filepath.Join(dir, "input")
	relative, e := filepath.Rel(d.config.Root, input)
	if e != nil || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || relative == ".." || filepath.IsAbs(relative) {
		return failure("cleanup_unknown")
	}
	// No future execution may reuse this input. Recovery reads the immutable
	// result/journal only; removing private originals bounds retained disk data.
	if e = os.RemoveAll(input); e != nil {
		return failure("cleanup_unknown")
	}
	return os.WriteFile(filepath.Join(dir, "termination-proven"), []byte("runtime-absent-output-unmounted\n"), 0600)
}
func (d *RunscDriver) Execute(ctx context.Context, r Request) (out Operation, err error) {
	h, e := Validate(r)
	out = Operation{OperationID: r.OperationID, RequestHash: h, State: "running", ProfileDigest: d.ProfileDigest()}
	if e != nil {
		return out, e
	}
	if RequestProfile(r) != d.ProfileName() {
		return out, failure("profile_unsupported")
	}
	dir := filepath.Join(d.config.Root, "operations", r.OperationID)
	if e = os.MkdirAll(filepath.Dir(dir), 0700); e != nil {
		return out, e
	}
	if e = os.Mkdir(dir, 0700); e != nil {
		return out, failure("operation_unknown")
	}
	input := filepath.Join(dir, "input")
	output := filepath.Join(dir, "output")
	if e = os.Mkdir(input, 0755); e != nil {
		return out, e
	}
	// The daemon may inherit a private umask from credential preparation.
	// Only this newly created guest input tree is traversable by uid 65532.
	if e = os.Chmod(input, 0755); e != nil {
		return out, e
	}
	if e = os.Mkdir(output, 0777); e != nil {
		return out, e
	}
	if e = os.Chmod(output, 0777); e != nil {
		return out, e
	}
	var watchdogDone <-chan error
	m := wireManifest{SchemaVersion: 1, Files: []wireInput{}}
	for i, f := range r.Manifest.Files {
		name := fmt.Sprintf("asset-%02d", i)
		if e = writeGuestInput(filepath.Join(input, name), f.Data); e != nil {
			return out, e
		}
		m.Files = append(m.Files, wireInput{AssetID: f.AssetID, SHA256: f.SHA256, MediaType: f.MediaType, Bytes: len(f.Data), Path: "/input/" + name})
	}
	if len(r.ContextFiles) > 0 {
		if e = os.Mkdir(filepath.Join(input, "workspace"), 0755); e != nil {
			return out, e
		}
		if e = os.Chmod(filepath.Join(input, "workspace"), 0755); e != nil {
			return out, e
		}
		for _, f := range r.ContextFiles {
			name, _ := PythonOutputFilename(PythonOutputSpec{Slot: f.Slot, MediaType: f.MediaType})
			if e = writeGuestInput(filepath.Join(input, "workspace", name), f.Data); e != nil {
				return out, e
			}
			m.ContextFiles = append(m.ContextFiles, wireContextInput{Slot: f.Slot, MediaType: f.MediaType, SHA256: f.SHA256, Bytes: len(f.Data), Path: "/input/workspace/" + name})
		}
	}
	b, _ := json.Marshal(m)
	if e = writeGuestInput(filepath.Join(input, "manifest.json"), b); e != nil {
		return out, e
	}
	if r.Profile == PythonProfile {
		if e = writeGuestInput(filepath.Join(input, "program.py"), []byte(r.Program.Code)); e != nil {
			return out, e
		}
		b, _ = json.Marshal(pythonGuestPlan{CodeSHA256: r.Program.SHA256, Outputs: r.Outputs})
		if e = writeGuestInput(filepath.Join(input, "python.json"), b); e != nil {
			return out, e
		}
	}
	spec := d.spec(input, output, d.name(r.OperationID))
	b, _ = json.Marshal(spec)
	if e = os.WriteFile(filepath.Join(dir, "config.json"), b, 0600); e != nil {
		return out, e
	}
	// The independent, bounded trusted watchdog survives daemon SIGKILL.
	// It can only stop this one exact runtime identity; it cannot start work.
	guardConfig := filepath.Join(dir, "driver.json")
	guardBytes, _ := json.Marshal(d.config)
	if e = os.WriteFile(guardConfig, guardBytes, 0600); e != nil {
		return out, e
	}
	deadline := time.Now().Add(120 * time.Second).Unix()
	if e = os.WriteFile(filepath.Join(dir, "deadline"), []byte(fmt.Sprint(deadline)), 0600); e != nil {
		return out, e
	}
	guard := exec.Command(filepath.Join(d.config.RootFS, "opt", "orafo", "sandboxd"), "--watchdog", "--profile", guardConfig, "--operation", r.OperationID, "--deadline", fmt.Sprint(deadline), "--parent-pid", fmt.Sprint(os.Getpid()))
	guard.Env = []string{"PATH=/usr/bin:/bin", "LANG=C"}
	guard.Dir = d.config.Root
	guard.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if e = guard.Start(); e != nil {
		return out, failure("sandbox_unavailable")
	}
	guardDone := make(chan error, 1)
	watchdogDone = guardDone
	go func() { guardDone <- guard.Wait() }()
	readyDeadline := time.Now().Add(3 * time.Second)
	for {
		if _, e = os.Stat(filepath.Join(dir, "watchdog-ready")); e == nil {
			break
		}
		select {
		case <-guardDone:
			return out, failure("sandbox_unavailable")
		default:
		}
		if time.Now().After(readyDeadline) {
			return out, failure("sandbox_unavailable")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Mount only after the watchdog is ready. A SIGKILL in this function can no
	// longer leave a tmpfs whose cleanup process does not exist yet.
	mountOptions := "size=16777216,mode=0777"
	if r.Profile == PythonProfile {
		mountOptions = "size=4194304,mode=1777"
	}
	if e = syscall.Mount("tmpfs", output, "tmpfs", syscall.MS_NODEV|syscall.MS_NOSUID|syscall.MS_NOEXEC, mountOptions); e != nil {
		return out, failure("sandbox_unavailable")
	}
	defer func() {
		if e := syscall.Unmount(output, 0); e != nil && err == nil {
			out.State = "unknown"
			out.ErrorCode = "cleanup_unknown"
			err = failure("cleanup_unknown")
		} else if e == nil && out.TerminationProven {
			if cleanupErr := d.markComplete(r.OperationID); cleanupErr != nil && err == nil {
				out.State = "unknown"
				out.ErrorCode = "cleanup_unknown"
				err = cleanupErr
			}
			if watchdogDone != nil {
				select {
				case <-watchdogDone:
				case <-time.After(2 * time.Second):
					if err == nil {
						out.State = "unknown"
						out.ErrorCode = "cleanup_unknown"
						err = failure("cleanup_unknown")
					}
				}
			}
		}
	}()
	runCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmd := d.command(runCtx, "run", "--bundle", dir, d.name(r.OperationID))
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	logs := &boundedLog{max: 32 << 10}
	cmd.Stdout = logs
	cmd.Stderr = logs
	runErr := cmd.Run()
	out.DroppedLogBytes = logs.dropped
	_ = os.WriteFile(filepath.Join(dir, "runtime.log"), logs.Bytes(), 0600)
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer stopCancel()
	var stopErr error
	if cmd.Process != nil {
		stopErr = d.stopInstance(stopCtx, r.OperationID)
	}
	if stopErr != nil {
		out.State = "unknown"
		out.ErrorCode = "termination_unknown"
		return out, stopErr
	}
	out.TerminationProven = true
	if runErr != nil {
		out.State = "failed"
		out.ErrorCode = "execution_failed"
		if r.Profile == PythonProfile {
			out.ErrorCode = "python_failed"
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			out.State = "cancelled"
			out.ErrorCode = ""
		} else if runCtx.Err() != nil {
			out.ErrorCode = "resource_exhausted"
		}
		return out, nil
	}
	if e = syscall.Mount("", output, "", syscall.MS_REMOUNT|syscall.MS_RDONLY|syscall.MS_NODEV|syscall.MS_NOSUID|syscall.MS_NOEXEC, ""); e != nil {
		return out, failure("seal_failed")
	}
	out.Sealed = true
	if r.Profile == PythonProfile {
		report, outputs, e := ImportPythonFrozen(output, r)
		if e != nil {
			out.State = "failed"
			out.ErrorCode = "output_invalid"
			return out, nil
		}
		out.Report = report
		out.ReportSHA256 = Sum(report)
		out.Outputs = outputs
		out.State = "succeeded"
		return out, nil
	}
	report, png, e := ImportFrozen(output, r)
	if e != nil {
		out.State = "failed"
		out.ErrorCode = "output_invalid"
		return out, nil
	}
	out.Report = report
	out.ContactSheet = png
	out.ReportSHA256 = Sum(report)
	out.ContactSheetSHA256 = Sum(png)
	out.State = "succeeded"
	return out, nil
}

// Set permissions on the opened, exclusively created file; changing the
// process umask would race unrelated private credential and journal writes.
func writeGuestInput(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err = file.Write(data); err != nil {
		return err
	}
	return file.Chmod(0444)
}

func RunWatchdog(c DriverConfig, id string, deadline int64, parentPID int) error {
	if !ValidateID(id) || deadline < time.Now().Add(-10*time.Second).Unix() || deadline > time.Now().Add(130*time.Second).Unix() || parentPID < 1 {
		return failure("input_invalid")
	}
	d := &RunscDriver{config: c}
	done := filepath.Join(c.Root, "operations", id, "termination-proven")
	if e := os.WriteFile(filepath.Join(c.Root, "operations", id, "watchdog-ready"), []byte("bounded-cleanup-only\n"), 0600); e != nil {
		return e
	}
	for {
		if _, e := os.Stat(done); e == nil {
			return nil
		}

		if time.Now().Unix() >= deadline || syscall.Kill(parentPID, 0) != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			e := d.Stop(ctx, id)
			cancel()
			if e == nil {
				return nil
			}
			if time.Now().Unix() > deadline+30 {
				return e
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
}
func (d *RunscDriver) spec(input, output, id string) map[string]any {
	bind := func(dest, src string, readOnly bool) map[string]any {
		o := []string{"rbind", "nosuid", "nodev", "noexec"}
		if readOnly {
			o = append(o, "ro")
		}
		return map[string]any{"destination": dest, "type": "bind", "source": src, "options": o}
	}
	spec := map[string]any{"ociVersion": "1.0.2", "hostname": "orafo-inspect", "root": map[string]any{"path": d.config.RootFS, "readonly": true}, "process": map[string]any{"terminal": false, "user": map[string]any{"uid": 65532, "gid": 65532}, "args": []string{"/opt/orafo/sandboxd", "--guest-media-inspect"}, "env": []string{"PATH=/usr/bin:/bin", "LANG=C", "LC_ALL=C", "HOME=/work", "TMPDIR=/tmp"}, "cwd": "/work", "noNewPrivileges": true, "capabilities": map[string]any{"bounding": []string{}, "effective": []string{}, "inheritable": []string{}, "permitted": []string{}, "ambient": []string{}}, "rlimits": []map[string]any{{"type": "RLIMIT_NOFILE", "hard": 128, "soft": 128}, {"type": "RLIMIT_NPROC", "hard": 64, "soft": 64}, {"type": "RLIMIT_FSIZE", "hard": 16777216, "soft": 16777216}, {"type": "RLIMIT_CPU", "hard": 60, "soft": 60}}}, "mounts": []any{map[string]any{"destination": "/proc", "type": "proc", "source": "proc", "options": []string{"nosuid", "nodev", "noexec"}}, map[string]any{"destination": "/dev", "type": "tmpfs", "source": "tmpfs", "options": []string{"nosuid", "strictatime", "mode=755", "size=65536k"}}, map[string]any{"destination": "/tmp", "type": "tmpfs", "source": "tmpfs", "options": []string{"nosuid", "nodev", "noexec", "size=67108864", "mode=1777"}}, map[string]any{"destination": "/work", "type": "tmpfs", "source": "tmpfs", "options": []string{"nosuid", "nodev", "noexec", "size=268435456", "mode=1777"}}, bind("/input", input, true), bind("/output", output, false)}, "linux": map[string]any{"cgroupsPath": "/orafo-sandbox-20261018/" + id, "namespaces": []map[string]any{{"type": "pid"}, {"type": "network"}, {"type": "ipc"}, {"type": "uts"}, {"type": "mount"}}, "resources": map[string]any{"memory": map[string]any{"limit": 1073741824, "swap": 1073741824}, "cpu": map[string]any{"quota": 200000, "period": 100000}, "pids": map[string]any{"limit": 64}}, "maskedPaths": []string{"/proc/acpi", "/proc/kcore", "/proc/keys", "/proc/timer_list", "/proc/scsi", "/sys/firmware"}, "readonlyPaths": []string{"/proc/bus", "/proc/fs", "/proc/irq", "/proc/sys", "/proc/sysrq-trigger"}}, "annotations": map[string]string{"orafo.owner": "sandbox-v1", "orafo.operation": strings.TrimPrefix(id, "orafo-")}}
	if d.ProfileName() == PythonProfile {
		process := spec["process"].(map[string]any)
		process["args"] = []string{"/opt/orafo/sandboxd", "--guest-python-offline"}
		process["user"] = map[string]any{"uid": 0, "gid": 0}
		process["capabilities"] = map[string]any{"bounding": []string{"CAP_SETUID", "CAP_SETGID"}, "effective": []string{"CAP_SETUID", "CAP_SETGID"}, "permitted": []string{"CAP_SETUID", "CAP_SETGID"}, "inheritable": []string{}, "ambient": []string{}}
		spec["hostname"] = "orafo-python"
	}
	return spec
}
