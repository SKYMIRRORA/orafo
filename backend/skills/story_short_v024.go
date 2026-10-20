package skills

import (
	"embed"
	"io/fs"
)

//go:embed story-short-v0.2.4
var storyShortV024 embed.FS

const StoryShortV024ManifestSHA256 = "cd3c4dce68251a0fdd329be1938a29c6ec88aeebac81283ea16006bd600821e5"

func StoryShortV024FS() fs.FS {
	sub, e := fs.Sub(storyShortV024, "story-short-v0.2.4")
	if e != nil {
		panic(e)
	}
	return sub
}
func StoryShortV024() (ValidatedPackage, error) { return ValidateStoryShortV024(StoryShortV024FS()) }
func ValidateStoryShortV024(fsys fs.FS) (ValidatedPackage, error) {
	return validateStoryPackage(fsys, "0.2.4", StoryShortV024ManifestSHA256, 21, true)
}
