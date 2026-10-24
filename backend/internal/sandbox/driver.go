package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

type Driver interface {
	Execute(context.Context, Request) (Operation, error)
	Stop(context.Context, string) error
	ProfileDigest() string
}
type DriverConfig struct {
	Profile       string `json:"profile,omitempty"`
	RootFS        string `json:"rootFS"`
	Runsc         string `json:"runsc"`
	Root          string `json:"root"`
	RootFSDigest  string `json:"rootFSDigest"`
	RuntimeDigest string `json:"runtimeDigest"`
	ProfileDigest string `json:"profileDigest"`
}

// MakePythonProfile is deliberately separate: MakeProfile and its legacy
// digest remain byte-compatible for existing media inspection deployments.
func MakePythonProfile(rootfs, runsc, root string) (DriverConfig, error) {
	c, err := MakeProfile(rootfs, runsc, root)
	if err != nil {
		return c, err
	}
	c.Profile = PythonProfile
	b, _ := json.Marshal([]string{PythonProfile, c.RootFSDigest, c.RuntimeDigest, "systrap", "network-none", "gofer-network-new", "trusted-init-drop-65532", "stdlib-isolated-v1", "python-limits-v1"})
	c.ProfileDigest = Sum(b)
	return c, nil
}

func TreeDigest(root string) (string, error) {
	root, e := filepath.Abs(root)
	if e != nil {
		return "", e
	}
	var paths []string
	e = filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		paths = append(paths, path)
		return nil
	})
	if e != nil {
		return "", e
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, path := range paths {
		s, e := os.Lstat(path)
		if e != nil {
			return "", e
		}
		rel, _ := filepath.Rel(root, path)
		fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), s.Mode())
		if s.Mode()&os.ModeSymlink != 0 {
			target, e := os.Readlink(path)
			if e != nil {
				return "", e
			}
			fmt.Fprint(h, target)
		} else if s.Mode().IsRegular() {
			f, e := os.Open(path)
			if e != nil {
				return "", e
			}
			_, e = io.Copy(h, f)
			f.Close()
			if e != nil {
				return "", e
			}
		} else if !s.IsDir() {
			return "", failure("profile_unsupported")
		}
		fmt.Fprint(h, "\x00")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func MakeProfile(rootfs, runsc, root string) (DriverConfig, error) {
	c := DriverConfig{RootFS: rootfs, Runsc: runsc, Root: root}
	var e error
	if !filepath.IsAbs(rootfs) || !filepath.IsAbs(runsc) || !filepath.IsAbs(root) {
		return c, failure("profile_unsupported")
	}
	if c.RootFSDigest, e = TreeDigest(rootfs); e != nil {
		return c, e
	}
	if c.RuntimeDigest, e = TreeDigest(filepath.Dir(runsc)); e != nil {
		return c, e
	}
	b, _ := json.Marshal([]string{Profile, c.RootFSDigest, c.RuntimeDigest, "systrap", "network-none", "gofer-network-new", "nonroot-65532", "one-exec", "limits-v1"})
	c.ProfileDigest = Sum(b)
	return c, nil
}
