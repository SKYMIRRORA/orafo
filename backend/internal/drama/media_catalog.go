package drama

import "github.com/santhosh-tekuri/jsonschema/v6"

const (
	AgentMediaImageOperation  = "drama.media.image.create"
	AgentMediaSpeechOperation = "drama.media.speech.create"
	AgentMediaVideoOperation  = "drama.media.video.create"
)

// AgentMediaOperations are configuration permissions for the dedicated,
// user-confirmed media entry. They are never language-model tools or tasks.
// Available means the permission is registered; a provider, exact quote,
// confirmation and current input still have to pass runtime admission.
func AgentMediaOperations() []OperationDefinition {
	definitions := []struct {
		id    string
		roles []string
	}{
		{AgentMediaImageOperation, []string{"art", "scene_designer", "prop_designer", "storyboard_artist", "shot_execution"}},
		{AgentMediaSpeechOperation, []string{"sound", "voice_director", "localization_editor", "accessibility_editor"}},
		{AgentMediaVideoOperation, []string{"shot_execution"}},
	}
	out := make([]OperationDefinition, 0, len(definitions))
	for _, entry := range definitions {
		// A false schema fails closed if one of these metadata permissions is
		// accidentally used through the ordinary model ToolInvocation path.
		forbiddenTool := func() map[string]any {
			return map[string]any{"not": map[string]any{}, "description": "Not a model tool. Use the dedicated user-confirmed media request and receipt contract."}
		}
		out = append(out, OperationDefinition{
			OperationID: entry.id, InputSchema: forbiddenTool(), OutputSchema: forbiddenTool(),
			SideEffect: "user_confirmed_media", Idempotency: "original prepared command, confirmed quote and request digest; unknown recovers original Run and attempt; never model dispatch or adoption",
			AllowedRoles: append([]string(nil), entry.roles...), Available: true,
		})
	}
	return out
}

func IsAgentMediaOperation(operationID string) bool {
	return operationID == AgentMediaImageOperation || operationID == AgentMediaSpeechOperation || operationID == AgentMediaVideoOperation
}

// MediaOperationFor is intentionally exact: speech is not music, sound effects,
// transcription, voice cloning or audio observation. There are no aliases.
func MediaOperationFor(roleID, modality string) (string, bool) {
	var operationID string
	switch modality {
	case "image":
		operationID = AgentMediaImageOperation
	case "speech":
		operationID = AgentMediaSpeechOperation
	case "video":
		operationID = AgentMediaVideoOperation
	default:
		return "", false
	}
	for _, operation := range AgentMediaOperations() {
		if operation.OperationID == operationID {
			for _, role := range operation.AllowedRoles {
				if role == roleID {
					return operationID, true
				}
			}
		}
	}
	return "", false
}

// Called by the shared catalog loader after professional role registration.
// No media task is registered, so ordinary text admission cannot execute one.
func registerAgentMediaOperations(compiler *jsonschema.Compiler, ops *[]OperationDefinition) error {
	for _, operation := range AgentMediaOperations() {
		if err := registerProfessionalOperation(compiler, operation, ops); err != nil {
			return err
		}
	}
	return nil
}
