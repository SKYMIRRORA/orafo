package skills

import (
	"embed"
	"io/fs"
)

//go:embed story-short-v0.2.0
var storyShortV020 embed.FS

const StoryShortV020ManifestSHA256 = "edc80786342454552501f5a321b3b1c41410051fec0da6784bda2edb7ef7e0ef"

func StoryShortV020FS() fs.FS {
	sub, e := fs.Sub(storyShortV020, "story-short-v0.2.0")
	if e != nil {
		panic(e)
	}
	return sub
}
func StoryShortV020() (ValidatedPackage, error) { return ValidateStoryShortV020(StoryShortV020FS()) }
func ValidateStoryShortV020(fsys fs.FS) (ValidatedPackage, error) {
	return validateStoryPackage(fsys, "0.2.0", StoryShortV020ManifestSHA256, 21, true)
}
