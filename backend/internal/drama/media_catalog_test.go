package drama

import (
	"reflect"
	"testing"
)

func TestAgentMediaRegistryHasExactRoleChannelsAndNoTextTasks(t *testing.T) {
	want := map[string][]string{
		AgentMediaImageOperation:  {"art", "scene_designer", "prop_designer", "storyboard_artist", "shot_execution"},
		AgentMediaSpeechOperation: {"sound", "voice_director", "localization_editor", "accessibility_editor"},
		AgentMediaVideoOperation:  {"shot_execution"},
	}
	registered := map[string]bool{}
	for _, operation := range Catalog().Operations {
		if !IsAgentMediaOperation(operation.OperationID) {
			continue
		}
		if !operation.Available || operation.SideEffect != "user_confirmed_media" || !reflect.DeepEqual(operation.AllowedRoles, want[operation.OperationID]) {
			t.Fatalf("media permission changed: %+v", operation)
		}
		registered[operation.OperationID] = true
		if _, err := Task(operation.OperationID); err == nil {
			t.Fatal("configuration permission became a text task", operation.OperationID)
		}
		for _, task := range Catalog().Tasks {
			for _, id := range task.OperationIDs {
				if id == operation.OperationID || AllowsOperation(task.TaskType, operation.OperationID) {
					t.Fatal("text task gained media dispatch", task.TaskType, operation.OperationID)
				}
			}
		}
		// Even accidental direct use of the ordinary argument/result validators
		// cannot turn metadata permissions into a callable provider tool.
		for _, raw := range [][]byte{[]byte(`{}`), []byte(`{"commandId":"fake","confirmed":true}`), []byte(`null`)} {
			if ValidateArguments(operation.OperationID, raw) == nil || ValidateResult(operation.OperationID, raw) == nil {
				t.Fatal("media permission accepted a model invocation", operation.OperationID, string(raw))
			}
		}
	}
	if len(registered) != 3 {
		t.Fatalf("media registration hook missing: got %d", len(registered))
	}
	for _, role := range ProfessionalTasks() {
		for _, modality := range []string{"image", "speech", "video"} {
			id, ok := MediaOperationFor(role.RoleID, modality)
			expected := map[string]string{"image": AgentMediaImageOperation, "speech": AgentMediaSpeechOperation, "video": AgentMediaVideoOperation}[modality]
			allowed := false
			for _, allowedRole := range want[expected] {
				allowed = allowed || allowedRole == role.RoleID
			}
			if ok != allowed || ok && id != expected || !ok && id != "" {
				t.Fatal("invented role channel", role.RoleID, modality, id, ok)
			}
		}
	}
}

func TestAgentMediaCatalogIsIndependentAndRejectsModalityAliases(t *testing.T) {
	first := AgentMediaOperations()
	first[0].AllowedRoles[0] = "producer"
	first[0].InputSchema["not"] = nil
	first[0].OutputSchema["not"] = nil
	again := AgentMediaOperations()
	if again[0].AllowedRoles[0] != "art" || again[0].InputSchema["not"] == nil || again[0].OutputSchema["not"] == nil {
		t.Fatal("shared mutable media permission")
	}
	for _, role := range []string{"sound", "voice_director", "music_supervisor", "shot_execution"} {
		for _, modality := range []string{"audio", "music", "sfx", "transcribe", "voice.clone", "Image", " video", ""} {
			if _, ok := MediaOperationFor(role, modality); ok {
				t.Fatal("invented media alias", role, modality)
			}
		}
	}
	for _, id := range []string{"drama.media.music.create", "drama.media.video.create.extra", ProfessionalReadOperation, ""} {
		if IsAgentMediaOperation(id) {
			t.Fatal("unknown media operation accepted", id)
		}
	}
}
