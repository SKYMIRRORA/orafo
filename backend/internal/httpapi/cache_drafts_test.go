package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestCacheDraftHTTPStrictQueryAndBody(t *testing.T) {
	for _, raw := range []string{"", "authorityId=x&dataEpoch=1&kind=personal&extra=1", "authorityId=x&dataEpoch=1&kind=personal&kind=node", "authorityId=%zz&dataEpoch=1"} {
		if _, _, _, err := cacheDraftQuery(raw, true); err == nil {
			t.Fatal(raw)
		}
	}
	for _, body := range []string{`null`, `[]`, `{"requestId":"one","requestId":"two"}`, `{"scope":{"kind":"personal","kind":"node"}}`, `{} {}`} {
		req := httptest.NewRequest("PUT", "/", bytes.NewBufferString(body))
		var input data.SaveUserDraftInput
		if err := decodeSaveUserDraft(httptest.NewRecorder(), req, &input); err == nil {
			t.Fatal(body)
		}
	}
}
func TestCacheDraftHTTPUnicodeEscapesPreserveScalars(t *testing.T) {
	for _, raw := range []string{`{"text":"\ud800"}`, `{"text":"\udfff"}`, `{"text":"\ud800\ud800"}`, `{"text":"\ud800x"}`, `{"text":"\uD83D\uZZZZ"}`} {
		if validDraftJSONUnicode([]byte(raw)) {
			t.Fatalf("accepted malformed surrogate escape: %s", raw)
		}
	}
	for _, raw := range []string{`{"text":"\uD83D\uDE00"}`, `{"text":"\\ud800"}`, `{"text":"\"\ud83d\ude00"}`, `{"text":"�😀"}`} {
		if !validDraftJSONUnicode([]byte(raw)) {
			t.Fatalf("rejected valid input: %s", raw)
		}
	}
}
func TestCacheDraftHTTPBootstrapSaveCASAndPrivateRecovery(t *testing.T) {
	api, _ := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "cache-http-owner", "password": "cache-password-123"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	anonymous := request(api, "GET", "/api/v1/cache/bootstrap", nil, nil, "")
	if anonymous.Code != 401 {
		t.Fatal(anonymous.Code)
	}
	bootstrapResponse := request(api, "GET", "/api/v1/cache/bootstrap", nil, cookie, "")
	boot := asRow(t, bootstrapResponse, 200)
	if bootstrapResponse.Header().Get("Cache-Control") != "private, no-store" || domain.String(boot, "actorId") != domain.String(domain.DecodeRow(session["user"]), "id") {
		t.Fatal(boot)
	}
	query := url.Values{"authorityId": {domain.String(boot, "authorityId")}, "dataEpoch": {domain.String(boot, "dataEpoch")}, "kind": {"personal"}}.Encode()
	missing := asRow(t, request(api, "GET", "/api/v1/cache/drafts?"+query, nil, cookie, ""), 200)
	if missing["draft"] != nil {
		t.Fatal(missing)
	}
	input := data.SaveUserDraftInput{AuthorityID: domain.String(boot, "authorityId"), DataEpoch: domain.String(boot, "dataEpoch"), RequestID: domain.ID(), ExpectedRevision: "0", DeviceID: domain.ID(), Scope: data.DraftScope{Kind: "personal"}, Text: "  未发送\n😀原文  ", Classification: "user_input"}
	encoded, _ := json.Marshal(input)
	malformed := bytes.Replace(encoded, []byte("😀"), []byte(`\ud800`), 1)
	var rejected data.SaveUserDraftInput
	if err := decodeSaveUserDraft(httptest.NewRecorder(), httptest.NewRequest("PUT", "/", bytes.NewReader(malformed)), &rejected); err == nil {
		t.Fatal("malformed Unicode was silently replaced before saving")
	}
	paired := bytes.Replace(encoded, []byte("😀"), []byte(`\ud83d\ude00`), 1)
	var decoded data.SaveUserDraftInput
	if err := decodeSaveUserDraft(httptest.NewRecorder(), httptest.NewRequest("PUT", "/", bytes.NewReader(paired)), &decoded); err != nil || decoded.Text != input.Text {
		t.Fatal("valid Unicode pair did not preserve the draft", decoded.Text, err)
	}
	if w := request(api, "PUT", "/api/v1/cache/drafts", input, cookie, ""); w.Code != 403 {
		t.Fatal("csrf bypass", w.Code)
	}
	response := request(api, "PUT", "/api/v1/cache/drafts", input, cookie, csrf)
	saved := asRow(t, response, 200)
	if response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("private draft cached")
	}
	draft := domain.DecodeRow(saved["draft"])
	if domain.String(draft, "text") != input.Text || domain.String(draft, "revision") != "1" {
		t.Fatal(draft)
	}
	latest := asRow(t, request(api, "GET", "/api/v1/cache/drafts?"+query, nil, cookie, ""), 200)
	if domain.String(domain.DecodeRow(latest["draft"]), "text") != input.Text {
		t.Fatal(latest)
	}
	receiptQuery := url.Values{"authorityId": {input.AuthorityID}, "dataEpoch": {input.DataEpoch}}.Encode()
	receipt := asRow(t, request(api, "GET", "/api/v1/cache/drafts/requests/"+input.RequestID+"?"+receiptQuery, nil, cookie, ""), 200)
	originalJSON, _ := json.Marshal(saved)
	receiptJSON, _ := json.Marshal(receipt)
	if string(originalJSON) != string(receiptJSON) {
		t.Fatal("receipt differs")
	}
	second := input
	second.RequestID = domain.ID()
	second.Text = "另一份并发稿"
	conflict := asRow(t, request(api, "PUT", "/api/v1/cache/drafts", second, cookie, csrf), 409)
	if domain.String(conflict, "code") != "draft_revision_conflict" {
		t.Fatal(conflict)
	}
	changed := input
	changed.Text = "same id changed"
	collision := asRow(t, request(api, "PUT", "/api/v1/cache/drafts", changed, cookie, csrf), 409)
	if domain.String(collision, "code") != "idempotency_conflict" {
		t.Fatal(collision)
	}
	wrong := input
	wrong.AuthorityID = domain.ID()
	mismatch := asRow(t, request(api, "PUT", "/api/v1/cache/drafts", wrong, cookie, csrf), 409)
	if domain.String(mismatch, "code") != "cache_authority_changed" {
		t.Fatal(mismatch)
	}
	// A rejected body must not be treated as a clear or save.
	raw := domain.Row{}
	body, _ := json.Marshal(input)
	json.Unmarshal(body, &raw)
	raw["actorId"] = domain.ID()
	asRow(t, request(api, "PUT", "/api/v1/cache/drafts", raw, cookie, csrf), 400)
	asRow(t, request(api, "GET", "/api/v1/cache/drafts?"+query+"&kind=node", nil, cookie, ""), 400)
}
