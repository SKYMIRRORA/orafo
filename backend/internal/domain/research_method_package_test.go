package domain

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func researchPackageFixture(t *testing.T) (ResearchMethodPackageManifestV1, map[string][]byte, ResearchMethodPackageRequestV1, ResearchMethodInitialPlanV1, ResearchMethodWorkingStateV1) {
	t.Helper()
	m := researchDeliveryFixture(t)
	p, e := CompileResearchMethodInitialPlanV1(m.Input, m.Sources)
	if e != nil {
		t.Fatal(e)
	}
	w := NewResearchMethodWorkingStateV1()
	w.Claims = m.Claims
	w.ClaimReviews = m.Reviews
	w.Outline = &m.Outline
	w.OutlineReview = &m.OutlineReview
	w.Draft = &m.Draft
	w.DraftReview = &m.DraftReview
	a := ResearchMethodActionV1{SchemaVersion: 1, InvocationID: ID(), MessageID: ID(), BranchID: m.Draft.Text.BranchID, ExpectedRevision: 5, SourcesDigest: p.SourcesDigest}
	in := ResearchMethodPackageRequestV1{Action: a, Name: "观察记录 · 固定稿", Version: "1.0.0", Confirmed: true, Reason: "已逐段核对原文与证据，不声称完成外部事实核真"}
	out, files, e := CompileResearchMethodPackageV1(ResearchMethodScopeV1{WorkspaceID: ID(), ProjectID: ID(), BranchID: a.BranchID, ActorID: m.Reviews[0].ActorID}, in, p, w)
	if e != nil {
		t.Fatal(e)
	}
	return out, files, in, p, w
}

func TestResearchMethodPackageActualZIPExactAndBounded(t *testing.T) {
	m, files, _, _, _ := researchPackageFixture(t)
	var a, b bytes.Buffer
	if e := WriteResearchMethodPackageV1(context.Background(), &a, m, files, ResearchMethodPackageMaxBytesV1); e != nil {
		t.Fatal(e)
	}
	if e := WriteResearchMethodPackageV1(context.Background(), &b, m, files, ResearchMethodPackageMaxBytesV1); e != nil || !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("not deterministic", e)
	}
	sum, size, e := ResearchMethodPackageBytesV1(context.Background(), m, files)
	if e != nil || sum != ScriptHash(a.String()) || size != int64(a.Len()) {
		t.Fatal(sum, size, e)
	}
	z, e := zip.NewReader(bytes.NewReader(a.Bytes()), int64(a.Len()))
	if e != nil {
		t.Fatal(e)
	}
	if len(z.File) != len(files)+1 {
		t.Fatal("missing member")
	}
	for _, f := range z.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		raw, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
		if f.Name == "package.json" {
			var actual ResearchMethodPackageManifestV1
			if json.Unmarshal(raw, &actual) != nil || actual.Digest != m.Digest {
				t.Fatal("manifest changed")
			}
		} else if !bytes.Equal(raw, files[f.Name]) {
			t.Fatal("member changed", f.Name)
		}
	}
	if e := WriteResearchMethodPackageV1(context.Background(), io.Discard, m, files, 1); e == nil {
		t.Fatal("size cap ignored")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := WriteResearchMethodPackageV1(ctx, io.Discard, m, files, ResearchMethodPackageMaxBytesV1); e != context.Canceled {
		t.Fatal(e)
	}
	files["article-original.txt"] = []byte("replaced body")
	if e := WriteResearchMethodPackageV1(context.Background(), io.Discard, m, files, ResearchMethodPackageMaxBytesV1); e == nil {
		t.Fatal("tampered member accepted")
	}
}

func TestResearchMethodPackageStrictCurrentHumanReview(t *testing.T) {
	m, _, in, p, w := researchPackageFixture(t)
	w.DraftReview = nil
	if _, _, e := CompileResearchMethodPackageV1(m.Scope, in, p, w); e == nil {
		t.Fatal("missing full review accepted")
	}
	raw, _ := json.Marshal(in)
	for _, extra := range []string{`,"asset":{}`, `,"actorId":"forged"`, `,"manifest":{}`} {
		bad := strings.TrimSuffix(string(raw), "}") + extra + "}"
		var v ResearchMethodPackageRequestV1
		if json.Unmarshal([]byte(bad), &v) == nil {
			t.Fatal("unknown trusted field accepted")
		}
	}
	in.Version = "latest"
	if in.Validate() == nil {
		t.Fatal("mutable version")
	}
}
