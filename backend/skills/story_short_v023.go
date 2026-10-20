package skills

import (
	"embed"
	"io/fs"
)

//go:embed story-short-v0.2.3
var storyShortV023 embed.FS

const StoryShortV023ManifestSHA256 = "b18ab0cf4dc79e6c4c2e705c9f593fba3ed97f8a499b4603ac53c6470fd27279"

func StoryShortV023FS() fs.FS {
	sub, e := fs.Sub(storyShortV023, "story-short-v0.2.3")
	if e != nil {
		panic(e)
	}
	return sub
}
func StoryShortV023() (ValidatedPackage, error) { return ValidateStoryShortV023(StoryShortV023FS()) }
func ValidateStoryShortV023(fsys fs.FS) (ValidatedPackage, error) {
	return validateStoryPackage(fsys, "0.2.3", StoryShortV023ManifestSHA256, 21, true)
}
