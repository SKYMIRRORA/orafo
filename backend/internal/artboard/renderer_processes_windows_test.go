package artboard

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Only images underneath the test's explicit renderer bundle are returned.
// Other local applications are never stopped or treated as test children.
func rendererProcesses(t *testing.T) []string {
	t.Helper()
	root := filepath.Clean(os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR"))
	if !filepath.IsAbs(root) {
		t.Fatal("Windows renderer process proof requires the owned absolute bundle")
	}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	var found []string
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		process, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if e != nil {
			continue
		}
		name := make([]uint16, 32768)
		size := uint32(len(name))
		e = windows.QueryFullProcessImageName(process, 0, &name[0], &size)
		windows.CloseHandle(process)
		if e != nil {
			continue
		}
		image := filepath.Clean(windows.UTF16ToString(name[:size]))
		if strings.HasPrefix(strings.ToLower(image), strings.ToLower(root)+string(filepath.Separator)) {
			found = append(found, fmt.Sprintf("%d %s", entry.ProcessID, image))
		}
	}
	if err != windows.ERROR_NO_MORE_FILES {
		t.Fatal(err)
	}
	return found
}
