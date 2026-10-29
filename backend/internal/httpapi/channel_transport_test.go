package httpapi

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func TestChannelTransportHTTPDeveloperBoundary(t *testing.T) {
	server := &Server{Gateway: &gateway.Gateway{}}
	router := chi.NewRouter()
	server.registerChannelKeys(router)
	for _, test := range []struct {
		developer   bool
		token, path string
		status      int
	}{
		{false, "", "text", 403}, {true, "read", "text", 403}, {true, "", "unknown", 400}, {true, "", "text?extra=1", 400}, {true, "", "text", 200},
	} {
		request := httptest.NewRequest("GET", "/developer/models/channels/"+test.path+"/transport-check", nil)
		// Query belongs after the path rather than in channelID.
		if test.path == "text?extra=1" {
			request = httptest.NewRequest("GET", "/developer/models/channels/text/transport-check?extra=1", nil)
		}
		session := data.Session{Developer: test.developer, Principal: data.Principal{UserID: "fa417fb5-0d37-482d-851f-991adbf98511", WorkspaceID: "be5a394e-780c-4c2a-b8c1-c96ddf2b9459", TokenScope: test.token}}
		request = request.WithContext(context.WithValue(request.Context(), sessionKey, session))
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != test.status {
			t.Fatal(test, recorder.Code, recorder.Body.String())
		}
		if recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cached transport result")
		}
	}
}
