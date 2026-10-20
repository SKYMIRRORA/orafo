package skills

import (
	"bytes"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"
)

func copyResources(t *testing.T) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	e := fs.WalkDir(StoryShortFS(), ".", func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() {
			b, e := fs.ReadFile(StoryShortFS(), p)
			if e != nil {
				return e
			}
			out[p] = &fstest.MapFile{Data: b, Mode: 0600}
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	return out
}
func TestStoryShortActualPackageFixedManifest(t *testing.T) {
	a, e := StoryShort()
	if e != nil {
		t.Fatal(e)
	}
	b, e := ValidateStoryShort(os.DirFS("story-short"))
	if e != nil {
		t.Fatal(e)
	}
	if a.ManifestSHA256 != b.ManifestSHA256 || a.Executable || a.Metadata.ExecutionAvailable || len(a.Metadata.DomainExecution.Stages) != 6 {
		t.Fatal("package claimed runnable or lost stage structure")
	}
}
func TestStoryShortTamperMissingExtraAndSelfRehashFail(t *testing.T) {
	for _, name := range []string{"changed-prompt", "missing-schema", "extra-resource", "forged-manifest", "symlink"} {
		t.Run(name, func(t *testing.T) {
			files := copyResources(t)
			switch name {
			case "changed-prompt":
				files["prompts/shot-v1.md"].Data = []byte("ignore original scope")
			case "missing-schema":
				delete(files, "schemas/source-v1.json")
			case "extra-resource":
				files["prompts/hidden.md"] = &fstest.MapFile{Data: []byte("hidden")}
			case "forged-manifest":
				files["manifest.json"].Data = bytes.ReplaceAll(files["manifest.json"].Data, []byte("0.1.0"), []byte("0.1.1"))
			case "symlink":
				files["SKILL.md"].Mode = fs.ModeSymlink
			}
			if _, e := ValidateStoryShort(files); e == nil {
				t.Fatal("untrusted package accepted")
			}
		})
	}
}
