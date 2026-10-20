package assets

import "io"

// ImageOrientation reuses the original editor's strict primary-raster metadata
// reader. It neither changes bytes nor trusts a caller's declared direction.
func ImageOrientation(input io.Reader, format string) (int, error) {
	return projectRecipeOrientation(input, format)
}
