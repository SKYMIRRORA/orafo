package skills

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestNarrationPackageLoaderImmutableResources(t *testing.T) {
	p, e := NarrationCaption()
	if e != nil {
		t.Fatal(e)
	}
	if p.Definition.Validate() != nil || p.Metadata.ID != "orafo.narration-caption" || p.ManifestSHA256 != NarrationCaptionManifestSHA256 {
		t.Fatal("invalid published package")
	}
	copyFS := func() fstest.MapFS {
		out := fstest.MapFS{}
		e := fs.WalkDir(NarrationCaptionFS(), ".", func(path string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.IsDir() {
				return nil
			}
			b, e := fs.ReadFile(NarrationCaptionFS(), path)
			out[path] = &fstest.MapFile{Data: b}
			return e
		})
		if e != nil {
			t.Fatal(e)
		}
		return out
	}
	for _, kind := range []string{"changed-resource", "unlisted-resource", "self-rehashed-manifest"} {
		t.Run(kind, func(t *testing.T) {
			v := copyFS()
			switch kind {
			case "changed-resource":
				v["SKILL.md"].Data = []byte("different instructions")
			case "unlisted-resource":
				v["prompts/hidden.md"] = &fstest.MapFile{Data: []byte("unlisted")}
			case "self-rehashed-manifest":
				v["manifest.json"].Data = append(v["manifest.json"].Data, ' ')
			}
			if _, e := ValidateNarrationCaption(v); e == nil {
				t.Fatal("changed fixed package admitted")
			}
		})
	}
}
