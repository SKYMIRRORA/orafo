package gateway

import (
	"crypto/sha256"
	"fmt"
	"orafo/internal/domain"
	"strings"
	"unicode/utf8"
)

// ModelMetadata changes presentation and new-dispatch admission only. It never
// changes a channel, an adapter identity, a quote or an existing attempt.
type ModelMetadata = domain.ModelMetadata

func (g *Gateway) WithModelMetadata(rows []ModelMetadata) *Gateway {
	if g == nil {
		g = &Gateway{}
	}
	copy := *g
	copy.modelMetadata = append([]ModelMetadata{}, rows...)
	return &copy
}

func (g *Gateway) modelMetas() []modelMeta {
	metas := officialModels()
	for _, row := range g.modelMetadata {
		found := false
		for i := range metas {
			if metas[i].id != row.ID {
				continue
			}
			metas[i].name, metas[i].summary, metas[i].tags, metas[i].status = row.Name, row.Summary, row.Tags, row.Status
			found = true
			break
		}
		if !found {
			metas = append(metas, modelMeta{id: row.ID, modality: row.Modality, name: row.Name, summary: row.Summary, vendor: row.Vendor, tags: row.Tags, endpoints: []string{row.Endpoint}, patterns: []string{row.Upstream}, status: row.Status})
		}
	}
	return metas
}

func (g *Gateway) ValidateModelMetadata(row ModelMetadata) error {
	bad := func() error {
		return &Error{"MODEL_METADATA_INVALID", "模型资料无效；只可修改已登记资料或为当前缺失上游补资料。", "not_dispatched", false}
	}
	if row.Modality != "image" && row.Modality != "video" && row.Modality != "audio" && row.Modality != "text" && row.Modality != "dictation" && row.Modality != "transcription" && row.Modality != "decision" {
		return bad()
	}
	if row.Status != 0 && row.Status != 1 || strings.TrimSpace(row.Name) == "" || utf8.RuneCountInString(row.Name) > 120 || utf8.RuneCountInString(row.Summary) > 2000 || utf8.RuneCountInString(row.Tags) > 300 {
		return bad()
	}
	for _, value := range []string{row.Name, row.Summary, row.Tags, row.Upstream, row.Vendor} {
		if strings.ContainsAny(value, "\x00\r") {
			return bad()
		}
	}
	for _, meta := range officialModels() {
		if meta.id == row.ID {
			// Official routing remains code-owned. Omitting immutable values is valid.
			if row.Modality != meta.modality || row.Vendor != meta.vendor || row.Endpoint != "" || row.Upstream != "" {
				return bad()
			}
			return nil
		}
	}
	if row.ID != CustomModelID(row.Endpoint, row.Upstream) || row.Upstream == "" || len(row.Upstream) > 256 || row.Vendor != "custom" {
		return bad()
	}
	// Existing custom metadata remains editable after a channel is removed.
	for _, old := range g.modelMetadata {
		if old.ID == row.ID && old.Modality == row.Modality && old.Endpoint == row.Endpoint && old.Upstream == row.Upstream {
			return nil
		}
	}
	for _, cap := range g.Capabilities() {
		modality := cap.Modality
		if modality == "speech" {
			modality = "audio"
		}
		if cap.ID == row.Endpoint && cap.Model == row.Upstream && cap.Available && modality == row.Modality {
			for _, meta := range g.modelMetas() {
				for _, endpoint := range meta.endpoints {
					if endpoint == cap.ID {
						for _, pattern := range meta.patterns {
							if modelNameMatches(meta.rule, pattern, cap.Model) {
								return bad()
							}
						}
					}
				}
			}
			return nil
		}
	}
	return bad()
}

func CustomModelID(endpoint, upstream string) string {
	return fmt.Sprintf("custom-%x", sha256.Sum256([]byte(endpoint+"\x00"+upstream)))
}

func OfficialModelMetadata(id string) (ModelMetadata, bool) {
	for _, row := range officialModels() {
		if row.id == id {
			return ModelMetadata{ID: row.id, Modality: row.modality, Name: row.name, Summary: row.summary, Tags: row.tags, Status: row.status, Vendor: row.vendor}, true
		}
	}
	return ModelMetadata{}, false
}

func (g *Gateway) MissingModelMetadata() []ModelMetadata {
	out := []ModelMetadata{}
	seen := map[string]bool{}
	for _, cap := range g.Capabilities() {
		identity := CustomModelID(cap.ID, cap.Model)
		if !cap.Available || cap.Model == "" || seen[identity] {
			continue
		}
		covered := false
		for _, meta := range g.modelMetas() {
			for _, endpoint := range meta.endpoints {
				if endpoint == cap.ID {
					for _, pattern := range meta.patterns {
						if modelNameMatches(meta.rule, pattern, cap.Model) {
							covered = true
						}
					}
				}
			}
		}
		if covered {
			continue
		}
		seen[identity] = true
		modality := cap.Modality
		if modality == "speech" {
			modality = "audio"
		}
		if modality != "image" && modality != "video" && modality != "audio" && modality != "text" && modality != "dictation" && modality != "transcription" && modality != "decision" {
			continue
		}
		out = append(out, ModelMetadata{ID: CustomModelID(cap.ID, cap.Model), Modality: modality, Name: cap.Model, Vendor: "custom", Endpoint: cap.ID, Upstream: cap.Model, Status: 1})
	}
	return out
}

// CheckModelAdmission is called only for a new dispatch, after original attempt
// recovery and again after Meter admission. Retrieval/settlement never calls it.
func (g *Gateway) CheckModelAdmission(req Request) error {
	endpoint, model := g.requestModelIdentity(req)
	if err := g.CheckNamedModelAdmission(endpoint, model); err != nil {
		return err
	}
	if req.Modality == "image" && req.ImageEdit != nil && !g.dedicatedImageEdit() {
		// The fallback editor uses the original Image channel. Its exact edit
		// registration and the existing shared-channel stop both apply.
		return g.CheckNamedModelAdmission("image.generate", model)
	}
	return nil
}

// Exact capability/model identity is supplied by an implemented adapter, never
// an arbitrary UI routing string. Recovery of an original ticket does not use it.
func (g *Gateway) CheckNamedModelAdmission(endpoint, model string) error {
	for _, meta := range g.modelMetas() {
		if meta.status != 0 || !draftAllows(g, meta) {
			continue
		}
		for _, cap := range meta.endpoints {
			if cap == endpoint {
				for _, pattern := range meta.patterns {
					if modelNameMatches(meta.rule, pattern, model) {
						return &Error{"MODEL_DISABLED", "该模型已停用，新的请求不会发送。原任务仍可按原ID查询。", "not_dispatched", false}
					}
				}
			}
		}
	}
	return nil
}

func (g *Gateway) requestModelIdentity(r Request) (string, string) {
	switch r.Modality {
	case "text":
		return "text.generate", g.Text.Model
	case "video":
		model, _ := g.SelectedVideoModel(r)
		return "video.generate", model
	case "speech":
		if r.Speech != nil {
			for _, meta := range officialModels() {
				if meta.id == r.Speech.Model && meta.modality == "audio" && len(meta.endpoints) > 0 && len(meta.patterns) > 0 {
					return meta.endpoints[0], meta.patterns[0]
				}
			}
		}
		return "audio.tts", g.Speech.Model
	case "image":
		if r.ImageEdit != nil {
			return "image.edit", g.imageEditChannel().Model
		}
		if r.ImageReferencePlan != nil {
			return SeedreamReferenceCapability, g.ImageEditModel
		}
		if r.ImageProvider != "" {
			if route, ok := g.OpenImageProvider(r.ImageProvider); ok {
				// Match the implemented route, never the first capability with a
				// coincidentally equal upstream name on a different channel.
				switch route.ID {
				case "image-01-live":
					return "image.live", route.Model
				case "qwen-image-3.0-pro":
					return "image.qwen-pro", route.Model
				case "qwen-image-3.0":
					return "image.qwen", route.Model
				case "qwen-image-2.1":
					return "image.local", route.Model
				}
			}
		}
		return "image.generate", g.Image.Model
	case "decision":
		return "decision.systemone", g.Decision.Model
	}
	return "", ""
}
