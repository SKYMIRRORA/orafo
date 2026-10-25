package sandbox

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestGuestInputPermissionsSubprocess(t *testing.T) {
	switch os.Getenv("ORAFO_GUEST_INPUT_TEST_HELPER") {
	case "file":
		syscall.Umask(0077)
		file := filepath.Join(os.Getenv("ORAFO_GUEST_INPUT_TEST_DIRECTORY"), "program.py")
		if err := writeGuestInput(file, []byte("fixed guest input")); err != nil {
			t.Fatal(err)
		}
		if previous := syscall.Umask(0077); previous != 0077 {
			t.Fatal("guest input changed the daemon process umask", previous)
		}
	case "real":
		// Change only this child process. The existing real challenge checks
		// every asset, manifest, program and three checkpoint input files.
		syscall.Umask(0077)
		TestRealPythonCheckpointReadOnlyRestore(t)
	}
}

func TestGuestInputPrivateUmaskAndExclusiveWrite(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestGuestInputPermissionsSubprocess$")
	cmd.Env = append(os.Environ(), "ORAFO_GUEST_INPUT_TEST_HELPER=file", "ORAFO_GUEST_INPUT_TEST_DIRECTORY="+dir)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("private-umask subprocess: %v %s", err, output)
	}
	file := filepath.Join(dir, "program.py")
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0444 {
		t.Fatal("guest input not readable after umask 077", info, err)
	}
	if err := writeGuestInput(file, []byte("replacement")); err == nil {
		t.Fatal("existing input replaced")
	}
	actual, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(actual, []byte("fixed guest input")) {
		t.Fatal("original input changed", err)
	}
	link := filepath.Join(dir, "link.py")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if err := writeGuestInput(link, []byte("replacement")); err == nil {
		t.Fatal("symlink input followed")
	}
	actual, err = os.ReadFile(file)
	if err != nil || !bytes.Equal(actual, []byte("fixed guest input")) {
		t.Fatal("symlink changed original input", err)
	}
}

func TestRealPythonPrivateUmaskInputAndCheckpoint(t *testing.T) {
	_ = realPythonDriver(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestGuestInputPermissionsSubprocess$", "-test.v")
	cmd.Env = append(os.Environ(), "ORAFO_GUEST_INPUT_TEST_HELPER=real")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("actual uid-65532 private-umask input/checkpoint challenge: %v\n%s", err, output)
	}
}
