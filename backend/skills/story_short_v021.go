package skills

import (
	"embed"
	"io/fs"
)

//go:embed story-short-v0.2.1
var storyShortV021 embed.FS

const StoryShortV021ManifestSHA256 = "2bbac0578964f86b134134f8d32d1f9a0ceef6bc757590d7247b470821f8e3c1"

func StoryShortV021FS() fs.FS {
	sub, e := fs.Sub(storyShortV021, "story-short-v0.2.1")
	if e != nil {
		panic(e)
	}
	return sub
}
func StoryShortV021() (ValidatedPackage, error) { return ValidateStoryShortV021(StoryShortV021FS()) }
func ValidateStoryShortV021(fsys fs.FS) (ValidatedPackage, error) {
	return validateStoryPackage(fsys, "0.2.1", StoryShortV021ManifestSHA256, 21, true)
}
