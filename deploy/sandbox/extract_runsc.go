// Extract only regular files/directories from the checksum-verified official
// bundle. The Go stdlib decoder avoids an undeclared host bzip2 dependency.
package main

import (
	"archive/tar"
	"compress/bzip2"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	f, err := os.Open("gvisor.tar.bz2")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	r := tar.NewReader(bzip2.NewReader(f))
	for {
		h, e := r.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			panic(e)
		}
		name := filepath.Clean(h.Name)
		if filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			panic("unsafe bundle path")
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if e = os.MkdirAll(name, 0755); e != nil {
				panic(e)
			}
		case tar.TypeReg:
			if e = os.MkdirAll(filepath.Dir(name), 0755); e != nil {
				panic(e)
			}
			out, e := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, os.FileMode(h.Mode)&0777)
			if e != nil {
				panic(e)
			}
			_, e = io.Copy(out, r)
			out.Close()
			if e != nil {
				panic(e)
			}
		default:
			panic("unsupported bundle entry")
		}
	}
}
