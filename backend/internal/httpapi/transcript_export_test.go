package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"orafo/internal/domain"
	"testing"
)

func TestSubtitleExportPreflightAndEditableUnreviewedArchive(t *testing.T) {
	api, store := testAPI(t)
	w := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "字幕审校", "password": "local-test-password"}, nil, "")
	session := asRow(t, w, 201)
	cookie := w.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	pr := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "字幕来源预检", "kind": "blank"}, cookie, csrf), 201)
	id := domain.String(pr, "id")
	branch := domain.String(pr, "branchId")
	_, err := store.Pool.Exec(context.Background(), `INSERT INTO captions(id,workspace_id,project_id,branch_id,timeline_id,start_tick,end_tick,text,source_anchor) VALUES($1,$2,$3,$4,$5,0,1000,'待复核原字幕','{"needsReview":true}')`, domain.ID(), pr["workspaceId"], id, branch, pr["timelineId"])
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"srt", "vtt"} {
		for _, r := range []*struct {
			method, path string
			body         any
		}{{"GET", "/api/v1/projects/" + id + "/export?format=" + format + "&branchId=" + branch, nil}, {"POST", "/api/v1/projects/" + id + "/exports", domain.Row{"format": format, "branchId": branch}}} {
			out := request(api, r.method, r.path, r.body, cookie, csrf)
			if out.Code < 400 || out.Code >= 500 {
				t.Fatalf("%s %s: %d %s", r.method, r.path, out.Code, out.Body.String())
			}
			var body domain.Row
			json.Unmarshal(out.Body.Bytes(), &body)
			if !bytes.Contains(out.Body.Bytes(), []byte("caption_review_required")) {
				t.Fatalf("wrong rejection %s", out.Body.String())
			}
			if out.Header().Get("Content-Disposition") != "" {
				t.Fatal("failed subtitle returned attachment header")
			}
		}
	}
	out := request(api, "GET", "/api/v1/projects/"+id+"/export?format=zip&branchId="+branch, nil, cookie, "")
	if out.Code != 200 {
		t.Fatalf("editable archive blocked %d %s", out.Code, out.Body.String())
	}
	archive, err := zip.NewReader(bytes.NewReader(out.Body.Bytes()), int64(out.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string][]byte{}
	for _, f := range archive.File {
		r, _ := f.Open()
		entries[f.Name], _ = io.ReadAll(r)
		r.Close()
	}
	if entries["captions.srt"] != nil || entries["captions-unreviewed.srt"] == nil || entries["captions-unreviewed.vtt"] == nil {
		t.Fatalf("ambiguous subtitle filenames %v", entries)
	}
	var manifest domain.Row
	json.Unmarshal(entries["manifest.json"], &manifest)
	if manifest["captionReviewRequired"] != true {
		t.Fatal("archive omitted review flag")
	}
	var importedManifest archiveManifest
	if err = decodeArchiveJSON(entries["manifest.json"], &importedManifest); err != nil || !importedManifest.CaptionReviewRequired {
		t.Fatalf("our own review metadata cannot be imported: %v", err)
	}
	if _, err = store.Pool.Exec(context.Background(), `UPDATE captions SET source_anchor='{}' WHERE project_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	out = request(api, "GET", "/api/v1/projects/"+id+"/export?format=srt&branchId="+branch, nil, cookie, "")
	if out.Code != 200 || !bytes.Contains(out.Body.Bytes(), []byte("00:00:00,000 --> 00:00:01,000")) {
		t.Fatal("manual subtitle rejected")
	}
}
