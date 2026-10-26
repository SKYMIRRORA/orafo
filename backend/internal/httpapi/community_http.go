package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func communityModerator(p data.Principal) bool {
	for _, id := range strings.Split(os.Getenv("ORAFO_COMMUNITY_MODERATOR_IDS"), ",") {
		if p.UserID != "" && strings.TrimSpace(id) == p.UserID {
			return true
		}
	}
	return false
}
func (s *Server) communityOptional(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Cookie, Authorization")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		has := r.Header.Get("Authorization") != ""
		if c, e := r.Cookie("orafo_session"); e == nil && c.Value != "" {
			has = true
		}
		if has {
			s.authenticate(next).ServeHTTP(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			fail(w, r, domain.E("unauthenticated", "请先登录"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
func communityQuery(r *http.Request) data.CommunityQuery {
	n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	q := r.URL.Query()
	return data.CommunityQuery{Tab: q.Get("tab"), Format: q.Get("format"), Topic: q.Get("topic"), Language: q.Get("language"), Q: q.Get("q"), Cursor: q.Get("cursor"), RootID: q.Get("rootId"), FolderID: q.Get("folderId"), Scene: q.Get("scene"), Limit: n}
}
func communityDecode(w http.ResponseWriter, r *http.Request, out any) bool {
	if e := decode(w, r, out); e != nil {
		fail(w, r, e)
		return false
	}
	return true
}
func (s *Server) communityWrite(op, key string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in data.CommunityRequest
		if !communityDecode(w, r, &in) {
			return
		}
		target := chi.URLParam(r, key)
		out, e := s.Store.CommunityMutation(r.Context(), p, op, target, in, communityModerator(p))
		if e != nil {
			fail(w, r, e)
			return
		}
		if strings.HasPrefix(op, "post.") {
			id := domain.String(out, "objectId")
			if dto, err := s.Store.CommunityPost(r.Context(), p, id, true); err == nil {
				out["post"] = dto
			}
		}
		if op == "profile" {
			if dto, err := s.Store.CommunityList(r.Context(), p, "me.profile", "", data.CommunityQuery{}); err == nil {
				out["profile"] = dto
			}
		}
		respond(w, 200, out)
	}
}
func (s *Server) registerCommunity(r chi.Router) {
	r.Route("/community", func(r chi.Router) {
		r.Use(s.communityOptional)
		r.Get("/feed", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			out, e := s.Store.CommunityFeed(r.Context(), p, communityQuery(r))
			if e != nil {
				fail(w, r, e)
				return
			}
			respond(w, 200, out)
		})
		r.Get("/posts/{id}", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			out, e := s.Store.CommunityPost(r.Context(), p, chi.URLParam(r, "id"), false)
			if e != nil {
				fail(w, r, e)
				return
			}
			respond(w, 200, out)
		})
		r.Get("/profiles/{handle}", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			out, e := s.Store.CommunityProfile(r.Context(), p, chi.URLParam(r, "handle"))
			if e != nil {
				fail(w, r, e)
				return
			}
			respond(w, 200, out)
		})
		r.Get("/posts/{id}/comments", s.communityList("comments", "id"))
		r.Get("/profiles/{handle}/posts", s.communityList("author.posts", "handle"))
		r.Get("/posts/{id}/media/{mediaId}", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			b, mime, e := s.Store.CommunityMediaBytes(r.Context(), p, chi.URLParam(r, "id"), chi.URLParam(r, "mediaId"))
			if e != nil {
				fail(w, r, e)
				return
			}
			w.Header().Set("Content-Type", mime)
			http.ServeContent(w, r, "community-media", time.Time{}, bytes.NewReader(b))
		})
		r.Group(func(r chi.Router) {
			r.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					p, ok := Principal(r)
					if !ok || p.UserID == "" {
						fail(w, r, domain.E("unauthenticated", "请先登录"))
						return
					}
					if r.Method != "GET" && p.TokenScope != "" {
						fail(w, r, domain.E("forbidden", "社区写入需要浏览器账号会话"))
						return
					}
					next.ServeHTTP(w, r)
				})
			})
			r.Get("/me/capabilities", func(w http.ResponseWriter, r *http.Request) {
				p, _ := Principal(r)
				respond(w, 200, domain.Row{"moderator": communityModerator(p)})
			})
			r.Get("/me/media/{id}", func(w http.ResponseWriter, r *http.Request) {
				p, _ := Principal(r)
				b, mime, e := s.Store.CommunityPreviewMedia(r.Context(), p, chi.URLParam(r, "id"), communityModerator(p))
				if e != nil {
					fail(w, r, e)
					return
				}
				w.Header().Set("Content-Type", mime)
				http.ServeContent(w, r, "community-preview", time.Time{}, bytes.NewReader(b))
			})
			r.Get("/me/profile", s.communityList("me.profile", ""))
			r.Put("/me/profile", s.communityWrite("profile", ""))
			r.Get("/me/posts", s.communityList("me.posts", ""))
			r.Get("/me/posts/{id}", func(w http.ResponseWriter, r *http.Request) {
				p, _ := Principal(r)
				out, e := s.Store.CommunityPost(r.Context(), p, chi.URLParam(r, "id"), true)
				if e != nil {
					fail(w, r, e)
					return
				}
				respond(w, 200, out)
			})
			r.Post("/posts", s.communityWrite("post.create", ""))
			r.Patch("/posts/{id}", s.communityWrite("post.edit", "id"))
			r.Post("/posts/{id}/submit", s.communityWrite("post.submit", "id"))
			r.Post("/posts/{id}/withdraw", s.communityWrite("post.withdraw", "id"))
			r.Patch("/posts/{id}/comment-settings", s.communityWrite("post.settings", "id"))
			r.Put("/posts/{id}/like", s.communityWrite("like.put", "id"))
			r.Delete("/posts/{id}/like", s.communityWrite("like.delete", "id"))
			r.Put("/posts/{id}/bookmark", s.communityWrite("bookmark.put", "id"))
			r.Delete("/posts/{id}/bookmark", s.communityWrite("bookmark.delete", "id"))
			r.Post("/posts/{id}/comments", s.communityWrite("comment.create", "id"))
			r.Patch("/comments/{id}", s.communityWrite("comment.edit", "id"))
			r.Delete("/comments/{id}", s.communityWrite("comment.delete", "id"))
			r.Get("/me/bookmarks", s.communityList("bookmarks", ""))
			r.Get("/me/folders", s.communityList("folders", ""))
			r.Post("/me/folders", s.communityWrite("folder.create", ""))
			r.Patch("/me/folders/{id}", s.communityWrite("folder.edit", "id"))
			r.Delete("/me/folders/{id}", s.communityWrite("folder.delete", "id"))
			r.Get("/me/bookmarks/{id}/folders", s.communityList("assignments", "id"))
			r.Put("/me/bookmarks/{id}/folders", s.communityWrite("folders.assign", "id"))
			for _, kind := range []string{"follow", "block"} {
				r.Put("/profiles/{id}/"+kind, s.communityWrite(kind+".put", "id"))
				r.Delete("/profiles/{id}/"+kind, s.communityWrite(kind+".delete", "id"))
			}
			r.Get("/me/preferences", s.communityList("preferences", ""))
			r.Patch("/me/preferences", s.communityWrite("preferences", ""))
			r.Post("/me/preferences/reset", s.communityWrite("preferences.reset", ""))
			r.Get("/me/feedback", s.communityList("feedback", ""))
			r.Put("/me/feedback/posts/{id}", s.communityWrite("feedback.put", "id"))
			r.Delete("/me/feedback/posts/{id}", s.communityWrite("feedback.delete", "id"))
			r.Get("/me/notifications", s.communityList("notifications", ""))
			r.Post("/me/notifications/read", s.communityWrite("notifications.read", ""))
			r.Post("/reports", s.communityWrite("report", ""))
			r.Get("/me/mutations/{id}", func(w http.ResponseWriter, r *http.Request) {
				p, _ := Principal(r)
				out, e := s.Store.CommunityReceipt(r.Context(), p, chi.URLParam(r, "id"))
				if e != nil {
					fail(w, r, e)
					return
				}
				respond(w, 200, out)
			})
			r.Post("/events", func(w http.ResponseWriter, r *http.Request) {
				var in struct {
					Events []data.CommunityEventInput `json:"events"`
				}
				if !communityDecode(w, r, &in) {
					return
				}
				p, _ := Principal(r)
				out, e := s.Store.CommunityEvents(r.Context(), p, in.Events)
				if e != nil {
					fail(w, r, e)
					return
				}
				respond(w, 200, out)
			})
			r.Post("/posts/{id}/start-project", s.communityWrite("start-project", "id"))
			r.Get("/me/sources", s.communityList("sources", ""))
			r.Post("/media", s.communityUpload)
			r.Get("/moderation/posts", func(w http.ResponseWriter, r *http.Request) {
				p, _ := Principal(r)
				if !communityModerator(p) {
					fail(w, r, domain.E("forbidden", "需要平台审核权限"))
					return
				}
				s.communityList("moderation.posts", "")(w, r)
			})
			r.Post("/moderation/posts/{id}/decision", s.communityWrite("post.decision", "id"))
		})
	})
}
func (s *Server) communityList(kind, key string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.CommunityList(r.Context(), p, kind, chi.URLParam(r, key), communityQuery(r))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, out)
	}
}

func (s *Server) communityUpload(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	r.Body = http.MaxBytesReader(w, r.Body, 65<<20)
	if e := r.ParseMultipartForm(2 << 20); e != nil {
		fail(w, r, domain.E("invalid_argument", "展示文件最多 64 MiB"))
		return
	}
	defer r.MultipartForm.RemoveAll()
	mutation, source := r.FormValue("clientMutationId"), r.FormValue("assetId")
	var reader io.ReadCloser
	var e error
	if source != "" {
		if !domain.ValidID(source) {
			fail(w, r, domain.E("invalid_argument", "来源编号无效"))
			return
		}
		path, err := s.Assets.Resolve(r.Context(), p, source)
		if err != nil {
			fail(w, r, err)
			return
		}
		reader, e = os.Open(path)
	} else {
		reader, _, e = r.FormFile("file")
	}
	if e != nil {
		fail(w, r, domain.E("invalid_argument", "请选择真实展示文件"))
		return
	}
	defer reader.Close()
	raw, e := io.ReadAll(io.LimitReader(reader, (64<<20)+1))
	if e != nil || len(raw) > 64<<20 {
		fail(w, r, domain.E("invalid_argument", "展示文件最多 64 MiB"))
		return
	}
	mime := http.DetectContentType(raw)
	prepared := []byte{}
	width, height := 0, 0
	duration := int64(0)
	if strings.HasPrefix(mime, "image/") {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 40000000 {
			fail(w, r, domain.E("invalid_argument", "图片无效或超过 4000 万像素"))
			return
		}
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			fail(w, r, domain.E("invalid_argument", "图片格式暂不支持"))
			return
		}
		var b bytes.Buffer
		if err = png.Encode(&b, img); err != nil {
			fail(w, r, err)
			return
		}
		prepared = b.Bytes()
		mime = "image/png"
		width, height = cfg.Width, cfg.Height
	} else if mime == "video/mp4" {
		dir, err := os.MkdirTemp("", "orafo-community-")
		if err != nil {
			fail(w, r, err)
			return
		}
		defer os.RemoveAll(dir)
		input, output := filepath.Join(dir, "input.mp4"), filepath.Join(dir, "public.mp4")
		if err = os.WriteFile(input, raw, 0600); err != nil {
			fail(w, r, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
		defer cancel()
		if err = remuxCommunityVideo(ctx, input, output); err != nil {
			fail(w, r, domain.E("dependency_unavailable", "视频安全转存未完成，请核对完整本地 MP4 与运行依赖；不支持播放清单或外部资源"))
			return
		}
		prepared, err = os.ReadFile(output)
		if err != nil {
			fail(w, r, err)
			return
		}
		b, err := assets.ReadLocalMediaProbe(ctx, output, true)
		if err != nil {
			fail(w, r, domain.E("dependency_unavailable", "视频信息核验暂不可用"))
			return
		}
		var info struct {
			Format struct {
				Duration string `json:"duration"`
			} `json:"format"`
			Streams []struct{ Width, Height int } `json:"streams"`
		}
		if json.Unmarshal(b, &info) != nil {
			fail(w, r, domain.E("invalid_argument", "视频信息无效"))
			return
		}
		seconds, _ := strconv.ParseFloat(info.Format.Duration, 64)
		duration = int64(seconds * 1000)
		for _, stream := range info.Streams {
			if stream.Width > 0 {
				width, height = stream.Width, stream.Height
				break
			}
		}
		if width == 0 || duration <= 0 {
			fail(w, r, domain.E("invalid_argument", "视频时长或尺寸无效"))
			return
		}
	} else {
		fail(w, r, domain.E("unsupported_format", "支持 PNG、JPEG 和 MP4 展示文件"))
		return
	}
	out, e := s.Store.CommunitySaveMedia(r.Context(), p, data.CommunityMediaInput{MutationID: mutation, SourceAssetID: source, MIME: mime, SHA: data.Hash(string(prepared)), Payload: prepared, Width: width, Height: height, DurationMS: duration})
	if e != nil {
		fail(w, r, e)
		return
	}
	if m, err := s.Store.CommunityMediaInfo(r.Context(), p, domain.String(out, "objectId")); err == nil {
		out["media"] = m
	}
	respond(w, 200, out)
}

func remuxCommunityVideo(ctx context.Context, input, output string) error {
	args, err := assets.LocalMediaInputArgs(input, true)
	if err != nil {
		return err
	}
	bin := os.Getenv("FFMPEG_PATH")
	if bin == "" {
		bin = "ffmpeg"
	}
	args = append([]string{"-nostdin", "-v", "error"}, args...)
	args = append(args, "-map", "0:v:0", "-map", "0:a:0?", "-map_metadata", "-1", "-map_chapters", "-1", "-c", "copy", "-movflags", "+faststart", output)
	return exec.CommandContext(ctx, bin, args...).Run()
}
