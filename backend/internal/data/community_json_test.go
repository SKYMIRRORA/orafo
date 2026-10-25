package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestCommunityJSONSourceNumbersKeepTheirOriginalIntegerValue(t *testing.T) {
	// A private source projection must preserve PostgreSQL bigint values rather
	// than round them while preparing its independent public-distribution gate.
	raw := []byte(`{"id":"source-id","size":9007199254740993,"generation":9007199254740995,"recordRevision":9223372036854775807,"conditions":{"public":false}}`)
	row := communityDecodeJSON(raw)
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	for _, integer := range []string{"9007199254740993", "9007199254740995", "9223372036854775807"} {
		if !strings.Contains(string(b), integer) {
			t.Fatal("raw source JSON integer changed", integer, string(b))
		}
	}
	if domain.String(row, "id") != "source-id" || domain.DecodeRow(row["conditions"])["public"] != false {
		t.Fatal("source object shape was lost", row)
	}
}

func TestCommunityPGOriginalReceiptDoesNotRoundLargeRevisionAfterLaterChanges(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	initial := CommunityRequest{ClientMutationID: domain.ID(), Handle: "large-receipt", DisplayName: "大版本原回执"}
	if _, err := s.CommunityMutation(ctx, p, "profile", "", initial, false); err != nil {
		t.Fatal(err)
	}
	const before int64 = 9007199254740992
	if _, err := s.Pool.Exec(ctx, `UPDATE community_profiles SET revision=$2 WHERE user_id=$1`, p.UserID, before); err != nil {
		t.Fatal(err)
	}
	in := initial
	in.ClientMutationID, in.ExpectedRevision, in.DisplayName = domain.ID(), before, "原命令更新"
	first, err := s.CommunityMutation(ctx, p, "profile", "", in, false)
	if err != nil {
		t.Fatal(err)
	}
	assertOriginal := func(receipt domain.Row) {
		t.Helper()
		b, err := json.Marshal(receipt)
		if err != nil || !strings.Contains(string(b), `"revision":9007199254740993`) || domain.String(receipt, "mutationId") != in.ClientMutationID {
			t.Fatal("original command receipt changed its exact identity or revision", string(b), err)
		}
	}
	assertOriginal(first)
	later := in
	later.ClientMutationID, later.ExpectedRevision, later.DisplayName = domain.ID(), before+1, "后续新资料"
	if _, err = s.CommunityMutation(ctx, p, "profile", "", later, false); err != nil {
		t.Fatal(err)
	}
	replayed, err := s.CommunityMutation(ctx, p, "profile", "", in, false)
	if err != nil {
		t.Fatal(err)
	}
	assertOriginal(replayed)
	found, err := s.CommunityReceipt(ctx, p, in.ClientMutationID)
	if err != nil {
		t.Fatal(err)
	}
	assertOriginal(found)
}
