package skills

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestStoryShortV020FixedExecutableAndOldVersionUnchanged(t *testing.T) {
	p, e := StoryShortV020()
	if e != nil || !p.Executable || p.Metadata.Version != "0.2.0" || len(p.Metadata.MissingDependencies) != 0 {
		t.Fatal(p, e)
	}
	old, e := StoryShort()
	if e != nil || old.Executable || old.ManifestSHA256 != StoryShortManifestSHA256 {
		t.Fatal(old, e)
	}
	files := fstest.MapFS{}
	if e = fs.WalkDir(StoryShortV020FS(), ".", func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() {
			b, e := fs.ReadFile(StoryShortV020FS(), path)
			if e != nil {
				return e
			}
			files[path] = &fstest.MapFile{Data: b, Mode: 0600}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	files["prompts/structure-v1.md"].Data = []byte("changed instructions")
	if _, e = ValidateStoryShortV020(files); e == nil {
		t.Fatal("modified executable package accepted")
	}
}
