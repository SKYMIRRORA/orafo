package domain

import (
	"encoding/json"
	"testing"
)

func TestNarrationPauseAndListeningBoundariesRequireExplicitCompleteAction(t *testing.T) {
	pause := NarrationStepOperationV1{Kind: "pause-edit", Pause: &NarrationPauseEditV1{SegmentID: ID(), PauseAfterMS: 5000, Confirmed: true}}
	if e := pause.Validate(); e != nil {
		t.Fatal(e)
	}
	pause.Pause.PauseAfterMS = 5001
	if pause.Validate() == nil {
		t.Fatal("pause overflow accepted")
	}
	pause.Pause.PauseAfterMS = 5000
	pause.Pause.Confirmed = false
	if pause.Validate() == nil {
		t.Fatal("unchecked impact accepted")
	}
	for _, raw := range []string{`{"kind":"pause-edit","pause":{"segmentId":"` + ID() + `","pauseAfterMs":500,"confirmed":true},"accept":null}`, `{"kind":"speech-adopt","accept":{"operationId":"` + ID() + `","segmentId":"` + ID() + `","takeId":"` + ID() + `","candidateDigest":"` + ScriptHash("real candidate") + `","listened":false}}`} {
		var op NarrationStepOperationV1
		if json.Unmarshal([]byte(raw), &op) == nil {
			t.Fatal("cross-kind or unconfirmed action accepted", raw)
		}
	}
}
