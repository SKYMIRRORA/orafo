package domain

// Only Story may opt into stage-scoped visual materials. The older shared
// character policy deliberately does not accept this discriminator.
const StoryStageVisualContextV1 = "stage-visual-v1"
const StoryStageVisualContextV2 = "stage-visual-v2"

func ValidateStoryImageContext(value string) error {
	if value == StoryStageVisualContextV1 || value == StoryStageVisualContextV2 || value == StorySeedreamVisualContextV1 {
		return nil
	}
	return ValidateDomainImageContext(value)
}
