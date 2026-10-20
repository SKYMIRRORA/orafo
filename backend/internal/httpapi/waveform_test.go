package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func TestWaveformQueryStrictnessAndResourceBounds(t *testing.T) {
	id := domain.ID()
	base := "sha256=" + strings.Repeat("a", 64) + "&size=100"
	q, e := parseWaveformRequest(id, base)
	if e != nil || q.Level != 8 || q.BinCount != 2048 || q.StreamIndex != nil {
		t.Fatal(q, e)
	}
	for _, query := range []string{base + "&level=8&level=8", base + "&ignored=1", base + "&level=11", base + "&streamIndex=64", base + "&binCount=0", base + "&binCount=4097", base + "&startBin=337500", base + "&level=-1", base + "&level=1.0", base + "&level=+1", base + "&level=", base + "&level=9999999999999999999999", base + "&level=999999999999999999", base + "&%", strings.Replace(base, "size=100", "size=0", 1), strings.Replace(base, "sha256=", "sha256=X", 1)} {
		if _, e := parseWaveformRequest(id, query); e == nil {
			t.Fatalf("accepted %s", query)
		}
	}
	_, e = parseWaveformRequest(id, strings.Replace(base, "size=100", "size=268435457", 1))
	if de, ok := e.(*domain.Error); !ok || de.Code != "waveform_limit" {
		t.Fatal(e)
	}
}
func TestWaveformHTTPRealBytesPermissionScopeAndReadOnly(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	t.Cleanup(f.api.Media.Close)
	file := filepath.Join(t.TempDir(), "stereo.wav")
	out, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "aevalsrc=0.25*sin(2*PI*440*t)|0.5*sin(2*PI*880*t):s=48000:d=0.1", "-c:a", "pcm_f32le", file).CombinedOutput()
	if e != nil {
		t.Fatal(e, string(out))
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	a := f.upload(t, "独立合成立体声.wav", string(raw))
	route := fmt.Sprintf("/api/v1/assets/%s/waveform?sha256=%s&size=%d&level=0&binCount=10", a.ID, a.SHA256, a.Size)
	before := programHTTPState(t, f)
	w := request(f.api, "GET", route, nil, f.cookie, "")
	asRow(t, w, 200)
	var got domain.WaveformResponse
	if e = json.Unmarshal(w.Body.Bytes(), &got); e != nil {
		t.Fatal(e)
	}
	if got.State != "ready" || got.ChannelCount != 2 || got.SampleCount != 4800 || got.Window.BinCount != 10 || got.Scope.ActorID != f.actor.UserID || got.Source.SHA256 != a.SHA256 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal(got, w.Header())
	}
	w2 := request(f.api, "GET", route, nil, f.cookie, "")
	asRow(t, w2, 200)
	if w.Body.String() != w2.Body.String() {
		t.Fatal("cache changed identical response")
	}
	if !reflect.DeepEqual(before, programHTTPState(t, f)) {
		t.Fatal("waveform GET changed project/commands/assets")
	}
	original, e := f.api.Assets.Resolve(context.Background(), f.actor, a.ID)
	if e != nil {
		t.Fatal(e)
	}
	hash, size, e := objectstore.HashFileContext(context.Background(), original)
	if e != nil || hash != a.SHA256 || size != a.Size {
		t.Fatal("original changed", e)
	}
	asRow(t, request(f.api, "GET", route, nil, nil, ""), 401)
	asRow(t, request(f.api, "GET", strings.Replace(route, a.ID, domain.ID(), 1), nil, f.cookie, ""), 404)
	query, err := parseWaveformRequest(a.ID, strings.SplitN(route, "?", 2)[1])
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.api.Waveforms.Read(context.Background(), data.Principal{UserID: f.actor.UserID, WorkspaceID: domain.ID()}, query)
	if de, ok := err.(*domain.Error); !ok || de.Code != "not_found" {
		t.Fatal("cross-workspace asset leaked", err)
	}
	asRow(t, request(f.api, "GET", strings.Replace(route, a.SHA256, strings.Repeat("a", 64), 1), nil, f.cookie, ""), 409)
	asRow(t, request(f.api, "GET", route+"&streamIndex=63", nil, f.cookie, ""), 400)
	asRow(t, request(f.api, "GET", route+"&binCount=1", nil, f.cookie, ""), 400)
	// A second authorized reader gets their own scope; then revocation blocks a warm cache.
	inv := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": inv["token"], "name": "waveform-reader", "password": "waveform-reader-password"}, nil, "")
	session := asRow(t, joined, 201)
	cookie := joined.Result().Cookies()[0]
	other := domain.String(domain.DecodeRow(session["user"]), "id")
	reader := asRow(t, request(f.api, "GET", route, nil, cookie, ""), 200)
	if domain.String(domain.DecodeRow(reader["scope"]), "actorId") != other || other == f.actor.UserID {
		t.Fatal(reader)
	}
	if _, e = f.store.Pool.Exec(context.Background(), "UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2", f.actor.WorkspaceID, other); e != nil {
		t.Fatal(e)
	}
	revoked := request(f.api, "GET", route, nil, cookie, "")
	if revoked.Code != 401 && revoked.Code != 403 && revoked.Code != 404 {
		t.Fatal("warm revoked read", revoked.Code, revoked.Body.String())
	}
	// Fresh service does not trust valid metadata when the actual original is corrupt.
	if e = os.WriteFile(original, []byte("corrupt isolated original"), 0600); e != nil {
		t.Fatal(e)
	}
	// A new actor-independent service is created without clearing or changing original metadata.
	newAPI := New(f.store, f.api.Assets)
	t.Cleanup(newAPI.Media.Close)
	asRow(t, request(newAPI, "GET", route, nil, f.cookie, ""), 409)
}
