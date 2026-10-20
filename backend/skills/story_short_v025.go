package skills

import (
	"embed"
	"io/fs"
)

//go:embed story-short-v0.2.5
var storyShortV025 embed.FS

const StoryShortV025ManifestSHA256 = "324f5f2b9b6065704faff2914451f459d24c977ead78a26be204fd5303158b7b"

func StoryShortV025FS() fs.FS {
	sub, e := fs.Sub(storyShortV025, "story-short-v0.2.5")
	if e != nil {
		panic(e)
	}
	return sub
}
func StoryShortV025() (ValidatedPackage, error) { return ValidateStoryShortV025(StoryShortV025FS()) }
func ValidateStoryShortV025(fsys fs.FS) (ValidatedPackage, error) {
	return validateStoryPackage(fsys, "0.2.5", StoryShortV025ManifestSHA256, 21, true)
}
