package httpapi

import (
	"context"
	"net/http"
	"testing"

	"orafo/internal/domain"
)

func TestPersonalAgentPreferencesGETPUTCAS(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(context.Background(), "personal-prefs-http-owner", "personal-prefs-test-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	base := "/api/v1/personal-agent/preferences"

	asRow(t, request(api, "GET", base, nil, nil, ""), 401)

	got := asRow(t, request(api, "GET", base, nil, cookie, ""), 200)
	if got["personalMemoryEnabled"] != true || domain.Number(got, "revision") != 0 {
		t.Fatal("default prefs", got)
	}
	if request(api, "GET", base, nil, cookie, "").Header().Get("Cache-Control") != "no-store" {
		t.Fatal("cache")
	}

	asRow(t, request(api, "PUT", base, domain.Row{"expectedRevision": 0, "preferences": domain.Row{"personalMemoryEnabled": false}}, cookie, ""), 403)

	saved := asRow(t, request(api, "PUT", base, domain.Row{"expectedRevision": 0, "preferences": domain.Row{"personalMemoryEnabled": false}}, cookie, ss.CSRFToken), 200)
	if saved["personalMemoryEnabled"] != false || domain.Number(saved, "revision") != 1 {
		t.Fatal(saved)
	}

	replay := asRow(t, request(api, "PUT", base, domain.Row{"expectedRevision": 0, "preferences": domain.Row{"personalMemoryEnabled": false}}, cookie, ss.CSRFToken), 200)
	if replay["personalMemoryEnabled"] != false || domain.Number(replay, "revision") != 1 {
		t.Fatal("lost-ack", replay)
	}

	asRow(t, request(api, "PUT", base, domain.Row{"expectedRevision": 0, "preferences": domain.Row{"personalMemoryEnabled": true}}, cookie, ss.CSRFToken), 409)

	on := asRow(t, request(api, "PUT", base, domain.Row{"expectedRevision": 1, "preferences": domain.Row{"personalMemoryEnabled": true}}, cookie, ss.CSRFToken), 200)
	if on["personalMemoryEnabled"] != true || domain.Number(on, "revision") != 2 {
		t.Fatal(on)
	}

	asRow(t, request(api, "PUT", base, domain.Row{"preferences": domain.Row{"personalMemoryEnabled": false}}, cookie, ss.CSRFToken), 400)
	asRow(t, request(api, "PUT", base, domain.Row{"expectedRevision": 2, "preferences": domain.Row{}}, cookie, ss.CSRFToken), 400)
}
