package skills

import (
	"embed"
	"io/fs"
)

//go:embed story-short-v0.2.2
var storyShortV022 embed.FS

const StoryShortV022ManifestSHA256 = "0d82effeb60838d380c7068ab9fbcd2a40bf6427a48bd5cf8fb049119a18ace0"

func StoryShortV022FS() fs.FS {
	sub, e := fs.Sub(storyShortV022, "story-short-v0.2.2")
	if e != nil {
		panic(e)
	}
	return sub
}
func StoryShortV022() (ValidatedPackage, error) { return ValidateStoryShortV022(StoryShortV022FS()) }
func ValidateStoryShortV022(fsys fs.FS) (ValidatedPackage, error) {
	return validateStoryPackage(fsys, "0.2.2", StoryShortV022ManifestSHA256, 21, true)
}
