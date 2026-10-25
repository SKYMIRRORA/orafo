package httpapi

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"testing"
)

func TestModelMetadataPGHTTPDeveloperSaveReadStatusAndMissingRegistration(t *testing.T) {
	api, store := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "model-fixture", "password": "model-fixture-password"}, nil, "")
	asRow(t, setup, 201)
	var session data.Session
	if err := json.Unmarshal(setup.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	cookie := setup.Result().Cookies()[0]
	csrf := session.CSRFToken
	api.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: "https://fixture.test", Model: "studio-model", APIKey: "must-never-appear"}}
	const base = "/api/v1/developer/models"
	asRow(t, request(api, "GET", base, nil, cookie, csrf), 403)
	actorID, ok := session.User["id"].(string)
	if !ok || !domain.ValidID(actorID) {
		t.Fatal("public setup response did not identify the current actor", session.User)
	}
	api.developerUserIDs = map[string]bool{actorID: true}
	get := request(api, "GET", base, nil, cookie, csrf)
	asRow(t, get, 200)
	var view ModelManagementView
	if err := json.Unmarshal(get.Body.Bytes(), &view); err != nil || len(view.MissingMetadata) != 1 {
		t.Fatal(view, err)
	}
	row := view.MissingMetadata[0]
	row.Name = "真实通道资料"
	row.Summary = "没有单价仍会拒绝报价"
	row.Tags = "插画"
	save := data.SaveModelMetadataInput{CommandID: domain.ID(), Metadata: row}
	first := request(api, "POST", base, save, cookie, csrf)
	asRow(t, first, 200)
	asRow(t, request(api, "GET", base+"/commands/"+save.CommandID, nil, cookie, csrf), 200)
	var saved gateway.ModelMetadata
	json.Unmarshal(first.Body.Bytes(), &saved)
	if saved.Revision != 1 {
		t.Fatal(saved)
	}
	stop := data.SaveModelMetadataInput{CommandID: domain.ID(), ExpectedRevision: 1, StatusOnly: true, Metadata: gateway.ModelMetadata{ID: row.ID, Revision: 1, Status: 0}}
	stopped := request(api, "POST", base, stop, cookie, csrf)
	asRow(t, stopped, 200)
	json.Unmarshal(stopped.Body.Bytes(), &saved)
	if saved.Summary != row.Summary || saved.Tags != row.Tags || saved.Status != 0 || saved.Revision != 2 {
		t.Fatal(saved)
	}
	// A same-command replay after the row changed returns its original version.
	original := request(api, "POST", base, save, cookie, csrf)
	asRow(t, original, 200)
	var old gateway.ModelMetadata
	json.Unmarshal(original.Body.Bytes(), &old)
	if old.Revision != 1 || old.Status != 1 {
		t.Fatal("original receipt replaced", old)
	}
	stale := save
	stale.CommandID = domain.ID()
	asRow(t, request(api, "POST", base, stale, cookie, csrf), 409)
	asRow(t, request(api, "POST", base, domain.Row{"commandId": domain.ID(), "expectedRevision": 2, "metadata": saved, "apiKey": "forbidden"}, cookie, csrf), 400)
	var runs, attempts int
	if err := store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&runs, &attempts); err != nil || runs != 0 || attempts != 0 {
		t.Fatal("metadata writes created generation", runs, attempts, err)
	}
	api.developerUserIDs = map[string]bool{}
	asRow(t, request(api, "GET", base, nil, cookie, csrf), 403)
	asRow(t, request(api, "POST", base, stop, cookie, csrf), 403)
}
