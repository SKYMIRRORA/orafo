package data

import (
	"encoding/json"
	"strings"
	"testing"
)

// These are the existing semantic mutation's typed json.Marshal bytes, after
// its existing Go TrimSpace normalization. They are not generic map JSON.
func TestPersonalAgentCommandTypedDigestGolden(t *testing.T) {
	const id = "d7e98e16-c5db-49a9-8657-8c9d7cc3a536"
	const messageID = "aa4ecd40-d6fa-46a1-a848-7649eb730cb9"
	const revision int64 = 9007199254740990
	status := "inactive"
	cases := []struct {
		kind    string
		payload any
		digest  string
	}{
		{"profile", PatchPersonalProfile{MessageID: messageID, ExpectedRevision: revision, Name: strings.TrimSpace("小拍<>&"), Instructions: strings.TrimSpace("CRLF\r\n🎬\u2028\u2029")}, "a0394d713d1d85300e89ce8646935ef38163e03445c6052adaf02459813800c6"},
		{"memory.create", CreatePersonalMemory{ID: id, MessageID: messageID, Text: strings.TrimSpace("<>&\r\n🎬\u2028\u2029 x")}, "babd7e35da742c2836f203cb84ba1da45d6dd6bdd31bdf2b9f393ba51925ce7a"},
		{"memory.patch", PatchPersonalMemory{MessageID: messageID, ExpectedRevision: revision, Status: &status}, "0b32cf4aff856ee320720912b76b8f41ca65aff465668ef6b9a432a5ff6885f8"},
		{"memory.delete", DeletePersonalMemory{MessageID: messageID, ExpectedRevision: revision}, "a583fdf806345b8d891ad1db1fe52e5cc3d60542ca09599b1d92088cb85830b7"},
	}
	for _, test := range cases {
		t.Run(test.kind, func(t *testing.T) {
			raw, err := json.Marshal(test.payload)
			if err != nil {
				t.Fatal(err)
			}
			digest := Hash(string(raw))
			t.Logf("typedJSON=%s digest=%s", raw, digest)
			if digest != test.digest {
				t.Fatalf("typed digest changed: %s", digest)
			}
		})
	}
}
