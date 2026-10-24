package harness

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
)

func TestCrossProjectPropPinsInvalidateFilmEvidenceWithoutLeakingAuthorityIntoPrompt(t *testing.T) {
	shot := filmContinuityEntity{ID: uuid.NewString(), Kind: "shot", Title: "门廊", Design: filmRuntimeShot("robot", "girl", "scene")}
	subjects := []filmContinuityEntity{{ID: "robot", Kind: "character", Title: "机器人", Design: filmRuntimeCharacter("机器人")}, {ID: "girl", Kind: "character", Title: "女孩", Design: filmRuntimeCharacter("女孩")}, {ID: "scene", Kind: "location", Title: "门廊", Design: filmRuntimeScene()}}
	material, policy, err := filmStageMaterial(shot, subjects, "image")
	if err != nil {
		t.Fatal(err)
	}
	parent, link, command := uuid.NewString(), uuid.NewString(), uuid.NewString()
	prop := shotPropReference{EntityID: uuid.NewString(), Title: "红信封", Content: "封蜡完整", SHA256: strings.Repeat("a", 64), SourceDigest: strings.Repeat("b", 64), AssetOrigin: &data.PropAssetOrigin{SourceProjectID: parent, LinkID: link, CommandID: command}}
	addFilmPropMaterial(material, []shotPropReference{prop})
	digest, prompt := filmStageDigest(material), canonicalFilmPrompt(material, policy, []string{prop.EntityID})
	for _, private := range []string{parent, link, command, prop.SourceDigest, "storage_key", "assetOrigin"} {
		if strings.Contains(prompt, private) {
			t.Fatalf("source authority entered provider prompt: %s", private)
		}
	}
	prop.SourceDigest = strings.Repeat("c", 64)
	addFilmPropMaterial(material, []shotPropReference{prop})
	if digest == filmStageDigest(material) {
		t.Fatal("parent note/link pins did not invalidate frozen first-frame evidence")
	}
	if prompt != canonicalFilmPrompt(material, policy, []string{prop.EntityID}) {
		t.Fatal("authority-only change altered visual instructions")
	}
	raw, err := json.Marshal(prop)
	if err != nil || !strings.Contains(string(raw), parent) || !strings.Contains(string(raw), command) || strings.Contains(string(raw), "storage_key") {
		t.Fatal("frozen audit must retain original identities without storage credentials", string(raw), err)
	}
}
