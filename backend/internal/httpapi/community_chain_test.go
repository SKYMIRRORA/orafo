package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"orafo/internal/community"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type communityHTTPAccount struct {
	id, workspace, csrf string
	cookie              *http.Cookie
}

func communityHTTPRegister(t *testing.T, api *Server, name string, setup bool) communityHTTPAccount {
	t.Helper()
	path := "/api/v1/auth/register"
	if setup {
		path = "/api/v1/auth/setup"
	}
	w := request(api, "POST", path, domain.Row{"name": name, "password": "community-isolated-test-only"}, nil, "")
	ss := asRow(t, w, 201)
	return communityHTTPAccount{id: domain.String(domain.DecodeRow(ss["user"]), "id"), workspace: domain.String(domain.DecodeRow(ss["workspace"]), "id"), csrf: domain.String(ss, "csrfToken"), cookie: w.Result().Cookies()[0]}
}

func communityHTTPItems(t *testing.T, row domain.Row) []domain.Row {
	t.Helper()
	items, ok := row["items"].([]any)
	if !ok {
		t.Fatal("missing real paginated items", row)
	}
	out := []domain.Row{}
	for _, item := range items {
		out = append(out, domain.DecodeRow(item))
	}
	return out
}

// This uses actual registration/login sessions, the production HTTP middleware,
// all migrations and isolated PostgreSQL. No persistent API, worker or provider.
func TestCommunityHTTPPGPublishingRecommendationAccountChain(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	moderator := communityHTTPRegister(t, api, "community-moderator", true)
	author := communityHTTPRegister(t, api, "community-author", false)
	reader := communityHTTPRegister(t, api, "community-reader", false)
	observer := communityHTTPRegister(t, api, "community-observer", false)
	t.Setenv("ORAFO_COMMUNITY_MODERATOR_IDS", moderator.id)
	if author.workspace == reader.workspace || author.id == reader.id {
		t.Fatal("accounts must own separate workspaces")
	}
	call := func(a communityHTTPAccount, method, path string, in any, status int) domain.Row {
		t.Helper()
		return asRow(t, request(api, method, "/api/v1/community"+path, in, a.cookie, a.csrf), status)
	}
	mutation := func() data.CommunityRequest { return data.CommunityRequest{ClientMutationID: domain.ID()} }
	for name, account := range map[string]communityHTTPAccount{"author": author, "reader": reader} {
		in := mutation()
		in.Handle, in.DisplayName = "chain-"+name, "公开"+name
		call(account, "PUT", "/me/profile", in, 200)
	}
	privateProject := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "PRIVATE_PROJECT_CANARY", "kind": "blank"}, author.cookie, author.csrf), 201)
	privateID := domain.String(privateProject, "id")
	privateDraft := mutation()
	privateDraft.Title, privateDraft.Body = "PRIVATE_DRAFT_CANARY", "PRIVATE_BODY_CANARY"
	draft := call(author, "POST", "/posts", privateDraft, 200)
	draftID := domain.String(draft, "objectId")
	privacy := func(v any) {
		t.Helper()
		b, _ := json.Marshal(v)
		for _, secret := range []string{privateID, author.workspace, "PRIVATE_PROJECT_CANARY", "PRIVATE_DRAFT_CANARY", "PRIVATE_BODY_CANARY", "PRIVATE_MODERATION_CANARY", "password_hash", "storage_key", "source_asset_id", "apiKey", "snapshot", "prompt"} {
			if strings.Contains(string(b), secret) {
				t.Fatalf("public response leaked %q: %s", secret, b)
			}
		}
	}
	// Authentication, CSRF, moderation and private draft management are distinct.
	call(communityHTTPAccount{}, "POST", "/posts", mutation(), 401)
	asRow(t, request(api, "POST", "/api/v1/community/posts", mutation(), author.cookie, ""), 403)
	call(author, "POST", "/posts", domain.Row{"clientMutationId": domain.ID(), "title": "bad", "prompt": "PRIVATE_PROMPT_CANARY"}, 400)
	call(reader, "GET", "/me/posts/"+draftID, nil, 404)
	call(communityHTTPAccount{}, "GET", "/posts/"+draftID, nil, 404)
	call(reader, "GET", "/moderation/posts", nil, 403)
	call(reader, "POST", "/posts/"+draftID+"/withdraw", mutation(), 403)
	create := mutation()
	create.Title, create.Body, create.Tags, create.ReuseMode = "公开文字作品", "只公开这段正文", []string{"film"}, "idea"
	created := call(author, "POST", "/posts", create, 200)
	postID := domain.String(created, "objectId")
	submit := mutation()
	submit.ExpectedRevision = 1
	call(author, "POST", "/posts/"+postID+"/submit", submit, 200)
	decision := mutation()
	decision.ExpectedRevision, decision.Action, decision.Reason = 2, "approve", "PRIVATE_MODERATION_CANARY"
	call(author, "POST", "/moderation/posts/"+postID+"/decision", decision, 403)
	call(communityHTTPAccount{}, "GET", "/posts/"+postID, nil, 404)
	call(moderator, "POST", "/moderation/posts/"+postID+"/decision", decision, 200)
	public := call(communityHTTPAccount{}, "GET", "/posts/"+postID, nil, 200)
	privacy(public)
	if public["body"] != create.Body || public["revision"] != float64(3) {
		t.Fatal("public fixed approved revision was not used", public)
	}
	feed := call(reader, "GET", "/feed?tab=recommend&scene=explore", nil, 200)
	privacy(feed)
	items := communityHTTPItems(t, feed)
	if len(items) != 1 || items[0]["id"] != postID || domain.String(items[0], "recommendationReason") == "" {
		t.Fatal("actual recommendation did not consume the approved public post", feed)
	}
	token := domain.String(items[0], "exposureToken")
	started := time.Now()
	time.Sleep(1100 * time.Millisecond)
	event := data.CommunityEventInput{EventID: domain.ID(), PostID: postID, Token: token, Kind: "exposure", VisibleMillis: 1100, VisibleFraction: .8, Foreground: true}
	if got := call(reader, "POST", "/events", domain.Row{"events": []data.CommunityEventInput{event}}, 200); got["accepted"] != float64(1) {
		t.Fatal("eligible actual exposure not recorded", got)
	}
	if got := call(reader, "POST", "/events", domain.Row{"events": []data.CommunityEventInput{event}}, 200); got["accepted"] != float64(0) {
		t.Fatal("same event counted twice", got)
	}
	like, bookmark, follow := mutation(), mutation(), mutation()
	like.ExposureToken, bookmark.ExposureToken = token, token
	for _, sample := range []struct {
		path string
		in   data.CommunityRequest
	}{{"/posts/" + postID + "/like", like}, {"/posts/" + postID + "/bookmark", bookmark}, {"/profiles/" + author.id + "/follow", follow}} {
		first := call(reader, "PUT", sample.path, sample.in, 200)
		again := call(reader, "PUT", sample.path, sample.in, 200)
		if first["mutationId"] != again["mutationId"] || first["stateRevision"] != again["stateRevision"] {
			t.Fatal("same original mutation did not return its receipt", first, again)
		}
		stale := sample.in
		stale.ClientMutationID = domain.ID()
		call(reader, "PUT", sample.path, stale, 409)
		repeated := sample.in
		repeated.ClientMutationID, repeated.ExpectedStateRevision = domain.ID(), 1
		call(reader, "PUT", sample.path, repeated, 200)
	}
	if receipt := call(reader, "GET", "/me/mutations/"+like.ClientMutationID, nil, 200); receipt["objectId"] != postID || receipt["stateRevision"] != float64(1) {
		t.Fatal("GET replaced the original mutation with current state", receipt)
	}
	call(observer, "GET", "/me/mutations/"+like.ClientMutationID, nil, 404)
	comment := mutation()
	comment.Body = "独立公开评论"
	firstComment := call(reader, "POST", "/posts/"+postID+"/comments", comment, 200)
	if again := call(reader, "POST", "/posts/"+postID+"/comments", comment, 200); again["objectId"] != firstComment["objectId"] {
		t.Fatal("comment replay created another comment")
	}
	commentID := domain.String(firstComment, "objectId")
	editComment := mutation()
	editComment.ExpectedRevision, editComment.Body = 1, "本人更正的公开评论"
	call(author, "PATCH", "/comments/"+commentID, editComment, 403)
	call(reader, "PATCH", "/comments/"+commentID, editComment, 200)
	if got := communityHTTPItems(t, call(reader, "GET", "/posts/"+postID+"/comments", nil, 200)); len(got) != 1 || got[0]["body"] != editComment.Body {
		t.Fatal("comment owner update did not persist", got)
	}
	// Rebuild the HTTP server and log in again: every state comes from PG.
	api = New(store, api.Assets)
	login := request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "community-reader", "password": "community-isolated-test-only", "workspaceId": reader.workspace}, nil, "")
	loginRow := asRow(t, login, 200)
	reader.cookie, reader.csrf = login.Result().Cookies()[0], domain.String(loginRow, "csrfToken")
	fresh := call(reader, "GET", "/posts/"+postID, nil, 200)
	if fresh["liked"] != true || fresh["bookmarked"] != true || fresh["likesCount"] != float64(1) || fresh["commentsCount"] != float64(1) {
		t.Fatal("refreshed persisted interactions wrong", fresh)
	}
	if got := call(reader, "GET", "/profiles/chain-author", nil, 200); got["following"] != true {
		t.Fatal("refreshed follow missing", got)
	}
	if got := communityHTTPItems(t, call(reader, "GET", "/me/bookmarks", nil, 200)); len(got) != 1 || got[0]["postId"] != postID {
		t.Fatal("refreshed bookmark missing", got)
	}
	if remain := 10100*time.Millisecond - time.Since(started); remain > 0 {
		time.Sleep(remain)
	}
	event.EventID, event.Kind, event.VisibleMillis, event.ReachedMiddle = domain.ID(), "read", 10100, true
	if got := call(observer, "POST", "/events", domain.Row{"events": []data.CommunityEventInput{event}}, 200); got["accepted"] != float64(0) {
		t.Fatal("another account stole the exposure token", got)
	}
	if got := call(reader, "POST", "/events", domain.Row{"events": []data.CommunityEventInput{event}}, 200); got["accepted"] != float64(1) {
		t.Fatal("actual read not recorded", got)
	}
	qualityFeed := call(observer, "GET", "/feed?tab=recommend&scene=explore", nil, 200)
	var frozen []community.RankedCandidate
	var frozenBytes []byte
	if err := store.Pool.QueryRow(ctx, `SELECT items FROM community_feed_sessions WHERE id=$1 AND user_id=$2`, qualityFeed["sessionId"], observer.id).Scan(&frozenBytes); err != nil || json.Unmarshal(frozenBytes, &frozen) != nil {
		t.Fatal("cannot read actual recommendation inputs", err)
	}
	if len(frozen) != 1 || frozen[0].ID != postID || frozen[0].Exposures != 1 || frozen[0].Reads != 1 || frozen[0].Likes != 1 || frozen[0].Bookmarks != 1 || frozen[0].Score <= 0 {
		t.Fatal("recommendation did not use the exact persisted interaction cohort", string(frozenBytes))
	}
	privacy(qualityFeed)
	prefs := call(reader, "GET", "/me/preferences", nil, 200)
	disable := mutation()
	personalized := false
	disable.ExpectedRevision, disable.Personalized, disable.Topics = int64(domain.Number(prefs, "revision")), &personalized, []string{"film"}
	call(reader, "PATCH", "/me/preferences", disable, 200)
	if got := call(reader, "GET", "/me/preferences", nil, 200); got["personalized"] != false || len(got["topics"].([]any)) != 1 {
		t.Fatal("saved preferences lost their document fields", got)
	}
	block := mutation()
	call(reader, "PUT", "/profiles/"+author.id+"/block", block, 200)
	call(reader, "GET", "/posts/"+postID, nil, 404)
	call(reader, "GET", "/profiles/chain-author", nil, 404)
	call(author, "GET", "/profiles/chain-reader", nil, 404)
	call(reader, "GET", "/posts/"+postID+"/comments", nil, 404)
	call(reader, "PUT", "/profiles/"+author.id+"/follow", mutation(), 403)
	blockedFeed := call(reader, "GET", "/feed?tab=latest", nil, 200)
	if len(communityHTTPItems(t, blockedFeed)) != 0 {
		t.Fatal("blocked author remained in feed", blockedFeed)
	}
	if saved := communityHTTPItems(t, call(reader, "GET", "/me/bookmarks", nil, 200)); len(saved) != 1 || saved[0]["unavailable"] != true || saved[0]["post"] != nil {
		t.Fatal("bookmark leaked blocked body", saved)
	}
	// Explicit unblocking does not silently restore the previous follow edge.
	unblock := mutation()
	unblock.ExpectedStateRevision = 1
	call(reader, "DELETE", "/profiles/"+author.id+"/block", unblock, 200)
	if got := call(reader, "GET", "/profiles/chain-author", nil, 200); got["following"] != false {
		t.Fatal("unblock resurrected follow", got)
	}
	withdraw := mutation()
	withdraw.ExpectedRevision = 3
	call(author, "POST", "/posts/"+postID+"/withdraw", withdraw, 200)
	call(communityHTTPAccount{}, "GET", "/posts/"+postID, nil, 404)
	call(observer, "GET", "/posts/"+postID, nil, 404)
	call(reader, "GET", "/posts/"+postID+"/comments", nil, 404)
	call(reader, "POST", "/posts/"+postID+"/comments", comment, 200) // Original receipt, no new write.
	if got := call(communityHTTPAccount{}, "GET", "/feed?tab=latest", nil, 200); len(communityHTTPItems(t, got)) != 0 {
		t.Fatal("withdrawn or private draft appeared in feed", got)
	}
	var likes, bookmarks, follows, comments, runs, usage int
	if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM community_post_likes WHERE post_id=$1),(SELECT count(*) FROM community_bookmarks WHERE post_id=$1),(SELECT count(*) FROM community_follows WHERE user_id=$2 AND target_id=$3),(SELECT count(*) FROM community_comments WHERE post_id=$1),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM provider_usage)`, postID, reader.id, author.id).Scan(&likes, &bookmarks, &follows, &comments, &runs, &usage); err != nil || likes != 1 || bookmarks != 1 || follows != 1 || comments != 1 || runs != 0 || usage != 0 {
		t.Fatal("deduplication or zero-provider boundary failed", likes, bookmarks, follows, comments, runs, usage, err)
	}
}

func TestCommunityHTTPPGMediaAndFrozenFeedRecheckWithdrawal(t *testing.T) {
	api, _ := testAPI(t)
	moderator := communityHTTPRegister(t, api, "media-moderator", true)
	author := communityHTTPRegister(t, api, "media-author", false)
	reader := communityHTTPRegister(t, api, "media-reader", false)
	t.Setenv("ORAFO_COMMUNITY_MODERATOR_IDS", moderator.id)
	call := func(a communityHTTPAccount, method, path string, body any, want int) domain.Row {
		t.Helper()
		return asRow(t, request(api, method, "/api/v1/community"+path, body, a.cookie, a.csrf), want)
	}
	call(author, "PUT", "/me/profile", data.CommunityRequest{ClientMutationID: domain.ID(), Handle: "media-author", DisplayName: "公开图作者"}, 200)
	var upload bytes.Buffer
	form := multipart.NewWriter(&upload)
	_ = form.WriteField("clientMutationId", domain.ID())
	file, _ := form.CreateFormFile("file", "public.png")
	picture := image.NewRGBA(image.Rect(0, 0, 4, 4))
	picture.Set(1, 1, color.RGBA{R: 255, A: 255})
	if err := png.Encode(file, picture); err != nil {
		t.Fatal(err)
	}
	_ = form.Close()
	uploadBytes := append([]byte{}, upload.Bytes()...)
	req := httptest.NewRequest("POST", "/api/v1/community/media", bytes.NewReader(uploadBytes))
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("X-CSRF-Token", author.csrf)
	req.AddCookie(author.cookie)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	uploaded := asRow(t, w, 200)
	mediaID := domain.String(uploaded, "objectId")
	if dto := domain.DecodeRow(uploaded["media"]); dto["id"] != mediaID || dto["width"] != float64(4) {
		t.Fatal("prepared media DTO lost its persisted fields", uploaded)
	}
	replay := httptest.NewRequest("POST", "/api/v1/community/media", bytes.NewReader(uploadBytes))
	replay.Header.Set("Content-Type", form.FormDataContentType())
	replay.Header.Set("X-CSRF-Token", author.csrf)
	replay.AddCookie(author.cookie)
	replayed := httptest.NewRecorder()
	api.ServeHTTP(replayed, replay)
	if got := asRow(t, replayed, 200); got["objectId"] != mediaID {
		t.Fatal("same media upload mutation lost its original identity", got)
	}
	call(reader, "GET", "/me/media/"+mediaID, nil, 404)
	posts := []string{}
	for _, title := range []string{"公开图一", "公开图二"} {
		created := call(author, "POST", "/posts", data.CommunityRequest{ClientMutationID: domain.ID(), Title: title, Format: "image", MediaIDs: []string{mediaID}}, 200)
		id := domain.String(created, "objectId")
		posts = append(posts, id)
		call(author, "POST", "/posts/"+id+"/submit", data.CommunityRequest{ClientMutationID: domain.ID(), ExpectedRevision: 1}, 200)
		call(moderator, "POST", "/moderation/posts/"+id+"/decision", data.CommunityRequest{ClientMutationID: domain.ID(), ExpectedRevision: 2, Action: "approve", Reason: "隔离图像审核"}, 200)
	}
	// A different author is first, so the next page can actually return the
	// image author rather than being empty merely because of author diversity.
	call(reader, "PUT", "/me/profile", data.CommunityRequest{ClientMutationID: domain.ID(), Handle: "media-reader", DisplayName: "另一位作者"}, 200)
	other := call(reader, "POST", "/posts", data.CommunityRequest{ClientMutationID: domain.ID(), Title: "另一作者公开文字", Body: "独立作品"}, 200)
	otherID := domain.String(other, "objectId")
	call(reader, "POST", "/posts/"+otherID+"/submit", data.CommunityRequest{ClientMutationID: domain.ID(), ExpectedRevision: 1}, 200)
	call(moderator, "POST", "/moderation/posts/"+otherID+"/decision", data.CommunityRequest{ClientMutationID: domain.ID(), ExpectedRevision: 2, Action: "approve", Reason: "隔离文字审核"}, 200)
	feed := call(communityHTTPAccount{}, "GET", "/feed?tab=latest&limit=1", nil, 200)
	if first := communityHTTPItems(t, feed); len(first) != 1 || first[0]["id"] != otherID || domain.String(feed, "nextCursor") == "" {
		t.Fatal("fixture needs a real frozen second page", feed)
	}
	cursorPath := "/feed?tab=latest&limit=1&cursor=" + url.QueryEscape(domain.String(feed, "nextCursor"))
	if before := communityHTTPItems(t, call(communityHTTPAccount{}, "GET", cursorPath, nil, 200)); len(before) != 1 {
		t.Fatal("cursor did not resolve to a currently visible image before withdrawal", before)
	}
	call(reader, "PUT", "/profiles/"+author.id+"/block", data.CommunityRequest{ClientMutationID: domain.ID()}, 200)
	if got := request(api, "GET", "/api/v1/community/posts/"+posts[0]+"/media/"+mediaID, nil, reader.cookie, ""); got.Code != 404 {
		t.Fatal("blocked account could read the public media endpoint", got.Code)
	}
	for _, id := range posts {
		mediaPath := "/api/v1/community/posts/" + id + "/media/" + mediaID
		if got := request(api, "GET", mediaPath, nil, nil, ""); got.Code != 200 || got.Header().Get("Content-Type") != "image/png" {
			t.Fatal("approved public display file was not served", got.Code)
		}
		call(author, "POST", "/posts/"+id+"/withdraw", data.CommunityRequest{ClientMutationID: domain.ID(), ExpectedRevision: 3}, 200)
		if got := request(api, "GET", mediaPath, nil, nil, ""); got.Code != 404 {
			t.Fatal("original public media URL survived withdrawal", got.Code)
		}
	}
	page := call(communityHTTPAccount{}, "GET", cursorPath, nil, 200)
	if len(communityHTTPItems(t, page)) != 0 {
		t.Fatal("frozen feed cursor bypassed current withdrawal", page)
	}
}

func TestCommunityHTTPPGPrivateSourcePreparationDoesNotGrantPublicDistribution(t *testing.T) {
	api, _ := testAPI(t)
	author := communityHTTPRegister(t, api, "private-source-owner", true)
	reader := communityHTTPRegister(t, api, "private-source-stranger", false)
	call := func(a communityHTTPAccount, method, path string, body any, want int) domain.Row {
		t.Helper()
		return asRow(t, request(api, method, "/api/v1/community"+path, body, a.cookie, a.csrf), want)
	}
	call(author, "PUT", "/me/profile", data.CommunityRequest{ClientMutationID: domain.ID(), Handle: "source-owner", DisplayName: "原件所有者"}, 200)
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "PRIVATE_SOURCE_PROJECT", "kind": "blank"}, author.cookie, author.csrf), 201)
	var upload bytes.Buffer
	form := multipart.NewWriter(&upload)
	file, _ := form.CreateFormFile("file", "PRIVATE_ORIGINAL_CANARY.png")
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	_ = form.Close()
	r := httptest.NewRequest("POST", "/api/v1/projects/"+domain.String(project, "id")+"/assets", &upload)
	r.AddCookie(author.cookie)
	r.Header.Set("X-CSRF-Token", author.csrf)
	r.Header.Set("Idempotency-Key", domain.ID())
	r.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	assetID := domain.String(domain.DecodeRow(asRow(t, w, 201)["asset"]), "id")
	prepare := func(account communityHTTPAccount, want int) domain.Row {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		_ = writer.WriteField("clientMutationId", domain.ID())
		_ = writer.WriteField("assetId", assetID)
		_ = writer.Close()
		req := httptest.NewRequest("POST", "/api/v1/community/media", &body)
		req.AddCookie(account.cookie)
		req.Header.Set("X-CSRF-Token", account.csrf)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		res := httptest.NewRecorder()
		api.ServeHTTP(res, req)
		return asRow(t, res, want)
	}
	prepare(reader, 404) // Original asset existence is hidden from strangers.
	mediaID := domain.String(prepare(author, 200), "objectId")
	call(reader, "GET", "/me/media/"+mediaID, nil, 404)
	if sources := communityHTTPItems(t, call(reader, "GET", "/me/sources", nil, 200)); len(sources) != 0 {
		t.Fatal("another workspace's source list was exposed", sources)
	}
	post := call(author, "POST", "/posts", data.CommunityRequest{ClientMutationID: domain.ID(), Title: "准备展示副本不是发布授权", Format: "image", MediaIDs: []string{mediaID}}, 200)
	id := domain.String(post, "objectId")
	call(author, "POST", "/posts/"+id+"/submit", data.CommunityRequest{ClientMutationID: domain.ID(), ExpectedRevision: 1}, 403)
	call(communityHTTPAccount{}, "GET", "/posts/"+id, nil, 404)
	if got := request(api, "GET", "/api/v1/community/posts/"+id+"/media/"+mediaID, nil, nil, ""); got.Code != 404 {
		t.Fatal("preparing a private original exposed unapproved bytes", got.Code)
	}
}
