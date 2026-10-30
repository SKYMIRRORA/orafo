package skills

import "io/fs"

// CurrentStoryShortVersion is the default story-short package for new installs.
// Older ValidateStoryShortV02x helpers remain read-only compatible (D-X5).
const CurrentStoryShortVersion = "0.2.5"

// CurrentStoryShort is the explicit current pointer for product defaults.
func CurrentStoryShort() (ValidatedPackage, error) {
	return StoryShortV025()
}

// CurrentStoryShortFS returns the embedded FS for the current story-short package.
func CurrentStoryShortFS() fs.FS {
	return StoryShortV025FS()
}
