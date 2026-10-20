package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"orafo/internal/domain"
	"reflect"
	"strconv"
	"testing"
)

func researchHTTPCurrentScriptPin(t *testing.T, f assetSearchHTTPFixture, run string, in domain.ResearchMethodRefreshRequestV1, previous domain.ResearchMethodTextPinV1) {
	t.Helper()
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID + "/scripts/" + in.Text.ScriptID + "/revisions/"
	query := "?branchId=" + in.Action.BranchID
	before := researchHTTPHashes(t, f)
	var current ScriptRevisionSnapshot
	researchHTTPDecode(t, f, "GET", base+strconv.FormatInt(in.Text.Revision, 10)+query, nil, &current, "http-import-current-script-pin")
	if current.ID != in.Text.ScriptID || current.ProjectID != f.project.ID || current.WorkspaceID != f.actor.WorkspaceID || current.BranchID != in.Action.BranchID || current.Revision != in.Text.Revision || current.DocumentSHA256 != in.Text.SHA256 || current.DocumentSHA256 != domain.ScriptDocumentSHA256(current.Document) {
		t.Fatal("actual original Script revision pin differs")
	}
	var old ScriptRevisionSnapshot
	researchHTTPDecode(t, f, "GET", base+strconv.FormatInt(previous.Revision, 10)+query, nil, &old, "http-import-old-script-pin")
	if old.DocumentSHA256 != previous.SHA256 || !reflect.DeepEqual(old.Document, previous.Document) || old.DocumentSHA256 == current.DocumentSHA256 {
		t.Fatal("old fixed source changed or new editor source not distinguished")
	}
	stale := in
	copy := *in.Text
	copy.Revision, copy.SHA256 = old.Revision, old.DocumentSHA256
	stale.Text = &copy
	r := request(f.api, "POST", run+"/refresh-preview", stale, f.cookie, f.csrf)
	if r.Code == http.StatusOK {
		t.Fatal("immutable old GET was treated as current import head")
	}
	researchSourceWire(t, "http-import-old-head-rejected", json.RawMessage(r.Body.Bytes()))
	for _, bad := range []string{base + strconv.FormatInt(in.Text.Revision, 10) + "?branchId=" + domain.ID(), "/api/v1/projects/" + domain.ID() + "/scripts/" + in.Text.ScriptID + "/revisions/" + strconv.FormatInt(in.Text.Revision, 10) + query} {
		if request(f.api, "GET", bad, nil, f.cookie, f.csrf).Code == http.StatusOK {
			t.Fatal("cross branch/project returned original canonical document")
		}
	}
	if request(f.api, "GET", base+strconv.FormatInt(in.Text.Revision, 10)+query, nil, nil, "").Code == http.StatusOK || !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("unauthenticated read or readonly original pin made business changes")
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	revoked := request(f.api, "GET", base+strconv.FormatInt(in.Text.Revision, 10)+query, nil, f.cookie, f.csrf)
	if revoked.Code == http.StatusOK {
		t.Fatal("revoked member retained document pin read")
	}
	researchSourceWire(t, "http-import-permission-revoked", json.RawMessage(revoked.Body.Bytes()))
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=NULL WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
}
