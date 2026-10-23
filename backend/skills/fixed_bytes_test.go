package skills

import (
	"bytes"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"
)

// Every published package must remain byte-for-byte valid both before and after
// embedding. In particular, a checkout setting must not turn a fixed release
// into a different manifest or resource, even when its JSON still parses.
func TestPublishedPackagesKeepReleaseBytes(t *testing.T) {
	type packageCase struct {
		folder   string
		embedded fs.FS
		validate func(fs.FS) error
	}
	story := func(validate func(fs.FS) (ValidatedPackage, error)) func(fs.FS) error {
		return func(source fs.FS) error {
			_, err := validate(source)
			return err
		}
	}
	cases := []packageCase{
		{"story-short", StoryShortFS(), story(ValidateStoryShort)},
		{"story-short-v0.2.0", StoryShortV020FS(), story(ValidateStoryShortV020)},
		{"story-short-v0.2.1", StoryShortV021FS(), story(ValidateStoryShortV021)},
		{"story-short-v0.2.2", StoryShortV022FS(), story(ValidateStoryShortV022)},
		{"story-short-v0.2.3", StoryShortV023FS(), story(ValidateStoryShortV023)},
		{"story-short-v0.2.4", StoryShortV024FS(), story(ValidateStoryShortV024)},
		{"story-short-v0.2.5", StoryShortV025FS(), story(ValidateStoryShortV025)},
		{"series-adaptation", SeriesAdaptationFS(), func(source fs.FS) error {
			_, err := ValidateSeriesAdaptation(source)
			return err
		}},
		{"narration-caption", NarrationCaptionFS(), func(source fs.FS) error {
			_, err := ValidateNarrationCaption(source)
			return err
		}},
	}
	for _, current := range cases {
		t.Run(current.folder, func(t *testing.T) {
			if err := current.validate(current.embedded); err != nil {
				t.Fatalf("embedded release bytes: %v", err)
			}
			if err := current.validate(os.DirFS(current.folder)); err != nil {
				t.Fatalf("checked-out release bytes: %v", err)
			}
			altered := fstest.MapFS{}
			if err := fs.WalkDir(current.embedded, ".", func(name string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				content, err := fs.ReadFile(current.embedded, name)
				if err != nil {
					return err
				}
				altered[name] = &fstest.MapFile{Data: content, Mode: 0600}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"manifest.json", "SKILL.md"} {
				t.Run("changed-"+name, func(t *testing.T) {
					raw := altered[name].Data
					changed := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
					if bytes.Equal(raw, changed) {
						changed = bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
					}
					if bytes.Equal(raw, changed) {
						t.Fatal("fixture has no line endings to alter")
					}
					altered[name].Data = changed
					defer func() { altered[name].Data = raw }()
					if err := current.validate(altered); err == nil {
						t.Fatal("release validator accepted changed " + name + " line endings")
					}
				})
			}
		})
	}
}
