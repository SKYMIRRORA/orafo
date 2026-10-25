package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
)

func referenceTestMeme() KnowledgeMeme {
	now, until := time.Now().UTC(), time.Now().UTC().Add(time.Hour)
	m := KnowledgeMeme{KnowledgeMemeInput: knowledgeFixtureInput(), Status: "verified", VerifiedAt: now.Format(time.RFC3339Nano), Revision: 3}
	m.ModelInputPermission = &KnowledgeModelInputPermission{Status: "allowed", Revision: 1, Basis: "原创试验资料，明确允许当前模型输入用途", ValidUntil: &until, GrantedBy: domain.ID(), GrantedAt: &now, SourceDigest: KnowledgeMemeSourceDigest(m)}
	return m
}

func TestKnowledgeReferenceDigestsCoverBodyAndPurposeSeparately(t *testing.T) {
	m := referenceTestMeme()
	ref, err := KnowledgeReferenceForMeme(m, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = ValidateKnowledgeReference(ref); err != nil {
		t.Fatal(err)
	}
	source, document, permission := KnowledgeMemeSourceDigest(m), ref.DocumentDigest, ref.PermissionDigest
	copy := m
	copy.Revision++
	p := *m.ModelInputPermission
	copy.ModelInputPermission = &p
	p.Basis = "另一许可依据"
	p.Revision++
	if KnowledgeMemeSourceDigest(copy) != source || KnowledgeMemeDocumentDigest(copy) == document || KnowledgePermissionDigest(copy.ModelInputPermission) == permission {
		t.Fatal("purpose and full document digests lost their distinct authorities")
	}
	copy.Summary += "正文悄然改版"
	if KnowledgeMemeSourceDigest(copy) == source {
		t.Fatal("curated body absent from source digest")
	}
	if _, err = KnowledgeReferenceForMeme(copy, time.Now()); err == nil {
		t.Fatal("old permission authorized changed body")
	}
	if strings.Contains(string(mustReferenceJSON(t, ref)), m.Summary) {
		t.Fatal("reference copied prose")
	}
}

func mustReferenceJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestKnowledgeReferenceRequiresVerifiedCurrentExplicitPermission(t *testing.T) {
	for name, change := range map[string]func(*KnowledgeMeme){
		"candidate":            func(m *KnowledgeMeme) { m.Status = "candidate" },
		"expired source":       func(m *KnowledgeMeme) { m.ExpiresAt = time.Now().Add(-time.Minute).Format(time.RFC3339Nano) },
		"missing permission":   func(m *KnowledgeMeme) { m.ModelInputPermission = nil },
		"withdrawn":            func(m *KnowledgeMeme) { m.ModelInputPermission.Status = "withdrawn" },
		"expired permission":   func(m *KnowledgeMeme) { v := time.Now().Add(-time.Second); m.ModelInputPermission.ValidUntil = &v },
		"unbounded permission": func(m *KnowledgeMeme) { m.ModelInputPermission.ValidUntil = nil },
		"unverified grant":     func(m *KnowledgeMeme) { m.ModelInputPermission.GrantedBy = "" },
		"changed content":      func(m *KnowledgeMeme) { m.Mechanism += "new" },
	} {
		t.Run(name, func(t *testing.T) {
			m := referenceTestMeme()
			change(&m)
			if _, err := KnowledgeReferenceForMeme(m, time.Now()); err == nil {
				t.Fatal("unusable source accepted")
			}
		})
	}
}

func TestKnowledgeReferencePGExactVersionGroupAndAuthority(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	m, _, _ := grantKnowledgeFixture(t, s, p)
	ref, err := KnowledgeReferenceForMeme(m, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := ReadKnowledgeReferencesTx(ctx, tx, p, []KnowledgeReference{ref}, 3, 12000)
	if err != nil || len(docs) != 1 || docs[0].ID != m.ID {
		t.Fatal(docs, err)
	}
	if _, err = ReadKnowledgeReferencesTx(ctx, tx, p, []KnowledgeReference{ref, ref}, 3, 12000); err == nil {
		t.Fatal("duplicate fixed source accepted")
	}
	if _, err = ReadKnowledgeReferencesTx(ctx, tx, p, []KnowledgeReference{ref}, 3, 1); errorCode(err) != "knowledge_group_overflow" {
		t.Fatal("whole group was silently trimmed", err)
	}
	if _, err = tx.Exec(ctx, `UPDATE knowledge_memes SET document=jsonb_set(document,'{summary}',to_jsonb($3::text)) WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, m.ID, "drift without revision"); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadKnowledgeReferencesTx(ctx, tx, p, []KnowledgeReference{ref}, 3, 12000); err == nil {
		t.Fatal("same revision changed content borrowed old permission")
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	tx, err = s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	other := p
	other.WorkspaceID = domain.ID()
	if _, err = ReadKnowledgeReferencesTx(ctx, tx, other, []KnowledgeReference{ref}, 3, 12000); errorCode(err) != "forbidden" {
		t.Fatal("cross workspace cached authority accepted", err)
	}
	if _, err = tx.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadKnowledgeReferencesTx(ctx, tx, p, []KnowledgeReference{ref}, 3, 12000); errorCode(err) != "forbidden" {
		t.Fatal("revoked current authority accepted", err)
	}
}
