package assetsearch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"
)

type Service struct {
	Store  *data.Store
	Assets *assets.Service
}
type searchScope struct {
	Workspace string `json:"workspace"`
	Project   string `json:"project"`
	Branch    string `json:"branch"`
}
type pageCursor struct {
	Version         int                     `json:"version"`
	Scope           searchScope             `json:"scope"`
	Query           domain.AssetSearchQuery `json:"query"`
	ProjectRevision int64                   `json:"projectRevision"`
	BranchRevision  int64                   `json:"branchRevision"`
	Digest          string                  `json:"digest"`
	Offset          int                     `json:"offset"`
	Matcher         string                  `json:"matcher"`
}
type evidenceIdentity struct {
	Version  int                       `json:"version"`
	Scope    searchScope               `json:"scope"`
	AssetID  string                    `json:"assetId"`
	AssetSHA string                    `json:"assetSHA"`
	Source   domain.AssetSearchSource  `json:"source"`
	Locator  domain.AssetSearchLocator `json:"locator"`
	Query    string                    `json:"query"`
	FirstCp  int                       `json:"firstCp"`
	Matcher  string                    `json:"matcher"`
}
type container struct {
	asset   domain.AssetSearchAsset
	source  domain.AssetSearchSource
	locator domain.AssetSearchLocator
	text    []rune
	offset  int
}

func encode(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
func decodeOpaque(raw string, v any) error {
	if len(raw) == 0 || len(raw) > 8192 {
		return domain.E("invalid_argument", "检索定位标识无效")
	}
	b, e := base64.RawURLEncoding.DecodeString(raw)
	if e != nil || !utf8.Valid(b) {
		return domain.E("invalid_argument", "检索定位标识无效")
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if e = d.Decode(v); e != nil {
		return domain.E("invalid_argument", "检索定位标识无效")
	}
	var extra any
	if e = d.Decode(&extra); e != io.EOF {
		return domain.E("invalid_argument", "检索定位标识无效")
	}
	canonical, _ := json.Marshal(v)
	if !bytes.Equal(canonical, b) {
		return domain.E("invalid_argument", "检索定位标识编码无效")
	}
	return nil
}
func identity(scope searchScope, q string, c container, w matchedWindow) evidenceIdentity {
	return evidenceIdentity{1, scope, c.asset.ID, c.asset.SHA256, c.source, c.locator, q, w.matches[0].StartCp, domain.AssetSearchMatcher}
}
func makeHit(scope searchScope, q string, c container, w matchedWindow) domain.AssetSearchHit {
	return domain.AssetSearchHit{EvidenceKey: encode(identity(scope, q, c, w)), Asset: c.asset, Source: c.source, Excerpt: w.excerpt, Matches: w.matches, OmittedMatches: w.omitted, Locator: c.locator}
}

func (s *Service) Query(ctx context.Context, p data.Principal, project, branch string, in domain.AssetSearchQuery, limit int, cursor string) (domain.AssetSearchResult, error) {
	out := domain.AssetSearchResult{SchemaVersion: 1, ProjectID: project, BranchID: branch, MatcherVersion: domain.AssetSearchMatcher, Items: []domain.AssetSearchHit{}, Limits: domain.CurrentAssetSearchLimits()}
	q, e := NormalizeQuery(in)
	if e != nil {
		return out, e
	}
	out.Query = q
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > out.Limits.Page {
		return out, domain.E("invalid_argument", "每页依据数量须为1至50")
	}
	scope := searchScope{p.WorkspaceID, project, branch}
	var after pageCursor
	if cursor != "" {
		if e = decodeOpaque(cursor, &after); e != nil {
			return out, e
		}
		if after.Version != 1 || after.Scope != scope || after.Query != q || after.Matcher != domain.AssetSearchMatcher || after.Offset < 0 {
			return out, domain.E("invalid_argument", "翻页标识不属于当前检索")
		}
	}
	bounded, cancel := context.WithTimeout(ctx, time.Duration(out.Limits.DurationSeconds)*time.Second)
	defer cancel()
	inventory, e := s.Store.AssetSearchInventory(bounded, p, project, branch, q.Media, q.Source)
	if e != nil {
		return out, e
	}
	out.ProjectRevision, out.BranchRevision = inventory.ProjectRevision, inventory.BranchRevision
	if cursor != "" && (after.ProjectRevision != out.ProjectRevision || after.BranchRevision != out.BranchRevision) {
		return out, domain.E("search_cursor_stale", "项目或方案已变化，请重新搜索；没有混合不同修订的结果")
	}
	hasher := sha256.New()
	// Bind nonmatching source revisions and fixed references too. Encode one
	// bounded record at a time; encoding the whole inventory would duplicate it.
	fmt.Fprintf(hasher, "inventory/%d/%d/%d/%d/%d/%d\n", inventory.ProjectRevision, inventory.BranchRevision, inventory.TotalAssets, inventory.TotalText, inventory.TotalSegments, inventory.TotalDocuments)
	encoder := json.NewEncoder(hasher)
	for _, a := range inventory.Assets {
		_ = encoder.Encode(a)
	}
	for _, segment := range inventory.Segments {
		_ = encoder.Encode(segment)
	}
	matchedAssets := map[string]bool{}
	matcher := newMatcher(q.Q)
	coverage, e := s.scan(bounded, p, branch, q.Source, inventory, hasher, func(c container) error {
		w, err := matcher.scan(bounded, c.text, c.offset, out.Limits.ExcerptCp, nil)
		if err != nil {
			return err
		}
		if w.total == 0 {
			return nil
		}
		// Constant-size rolling evidence identity; do not retain every matching paragraph.
		id := identity(scope, q.Q, c, w)
		b, _ := json.Marshal(id)
		hasher.Write(b)
		fmt.Fprintf(hasher, "/%d/%d\n", w.total, w.omitted)
		out.Counts.MatchedEvidence++
		matchedAssets[c.asset.ID] = true
		if out.Counts.MatchedEvidence > after.Offset && len(out.Items) < limit {
			out.Items = append(out.Items, makeHit(scope, q.Q, c, w))
		}
		return nil
	})
	if e != nil {
		return out, e
	}
	out.Coverage = coverage
	out.Counts.MatchedAssets = len(matchedAssets)
	out.Counts.Complete = coverage.Complete
	b, _ := json.Marshal(coverage)
	hasher.Write(b)
	sum := hex.EncodeToString(hasher.Sum(nil))
	if cursor != "" && (after.Digest != sum || after.Offset > out.Counts.MatchedEvidence) {
		return out, domain.E("search_cursor_stale", "检索来源或读取范围已变化，请重新搜索")
	}
	if after.Offset+len(out.Items) < out.Counts.MatchedEvidence {
		out.NextCursor = encode(pageCursor{1, scope, q, out.ProjectRevision, out.BranchRevision, sum, after.Offset + len(out.Items), domain.AssetSearchMatcher})
	}
	// A cache/slow original read can never preserve a revoked authorization decision.
	if e = s.Store.CheckProject(bounded, p, project); e != nil {
		return domain.AssetSearchResult{}, e
	}
	return out, nil
}

var foundEvidence = errors.New("found exact current evidence")

func (s *Service) Evidence(ctx context.Context, p data.Principal, project, branch, key string) (domain.AssetSearchEvidence, error) {
	out := domain.AssetSearchEvidence{SchemaVersion: 1, ProjectID: project, BranchID: branch}
	var wanted evidenceIdentity
	if e := decodeOpaque(key, &wanted); e != nil {
		return out, e
	}
	scope := searchScope{p.WorkspaceID, project, branch}
	if wanted.Version != 1 || wanted.Scope != scope || wanted.Matcher != domain.AssetSearchMatcher || !domain.ValidID(wanted.AssetID) || wanted.FirstCp < 0 || !oneOf(wanted.Source.Kind, "metadata", "text", "transcript") {
		return out, domain.E("invalid_argument", "依据不属于当前项目或方案")
	}
	q, e := NormalizeQuery(domain.AssetSearchQuery{Q: wanted.Query, Source: wanted.Source.Kind})
	if e != nil || q.Q != wanted.Query {
		return out, domain.E("invalid_argument", "依据关键词无效")
	}
	transcript := ""
	if q.Source == "transcript" {
		transcript = wanted.Source.SourceID
	}
	limits := domain.CurrentAssetSearchLimits()
	bounded, cancel := context.WithTimeout(ctx, time.Duration(limits.DurationSeconds)*time.Second)
	defer cancel()
	inventory, e := s.Store.AssetSearchInventory(bounded, p, project, branch, "all", q.Source, wanted.AssetID, transcript)
	if e != nil {
		return out, e
	}
	if len(inventory.Assets) != 1 {
		return out, domain.E("not_found", "原件不存在或无权访问")
	}
	matcher := newMatcher(q.Q)
	coverage, e := s.scan(bounded, p, branch, q.Source, inventory, io.Discard, func(c container) error {
		if c.source.Kind != wanted.Source.Kind || c.source.SourceID != wanted.Source.SourceID || c.source.Paragraph != wanted.Source.Paragraph || c.source.SegmentID != wanted.Source.SegmentID || c.source.Field != wanted.Source.Field || c.source.FieldOrdinal != wanted.Source.FieldOrdinal {
			return nil
		}
		w, err := matcher.scan(bounded, c.text, c.offset, limits.ExcerptCp, nil)
		if err != nil {
			return err
		}
		if w.total == 0 {
			return nil
		}
		if !reflect.DeepEqual(identity(scope, q.Q, c, w), wanted) {
			return nil
		}
		window, err := matcher.scan(bounded, c.text, c.offset, limits.EvidenceCp, &wanted.FirstCp)
		if err != nil {
			return err
		}
		out.Hit = makeHit(scope, q.Q, c, w)
		out.Window = window.excerpt
		out.Matches = window.matches
		out.OmittedMatches = window.omitted
		out.OriginalURL = "/api/v1/assets/" + c.asset.ID + "/file"
		return foundEvidence
	})
	if e != nil && !errors.Is(e, foundEvidence) {
		return out, e
	}
	if !errors.Is(e, foundEvidence) {
		if coverage.Text.ReadFailed > 0 || coverage.Text.BudgetSkipped > 0 {
			return out, domain.E("search_source_unavailable", "原件暂时无法核对，请稍后重试读取")
		}
		return out, domain.E("search_evidence_stale", "这条依据的来源或位置已变化，请重新搜索")
	}
	if e = s.Store.CheckProject(bounded, p, project); e != nil {
		return domain.AssetSearchEvidence{}, e
	}
	return out, nil
}

func metadataContainers(a data.AssetSearchAssetRecord) []container {
	fields := []struct {
		name, text string
		ordinal    int
	}{{"name", a.Asset.Name, 0}, {"displayName", a.Metadata.DisplayName, 0}, {"purpose", a.Metadata.Purpose, 0}}
	for i, tag := range a.Metadata.Tags {
		fields = append(fields, struct {
			name, text string
			ordinal    int
		}{"tag", tag, i})
	}
	out := make([]container, 0, len(fields))
	for _, f := range fields {
		source := domain.AssetSearchSource{Kind: "metadata", SourceID: a.MetadataID, Revision: &a.MetadataRevision, Field: f.name, FieldOrdinal: f.ordinal, TextSHA256: digestText(f.text)}
		if f.name == "name" {
			source.SourceID = a.Asset.ID
			source.Revision = nil
		}
		out = append(out, container{a.Asset, source, domain.AssetSearchLocator{Kind: "metadata", Field: f.name, FieldOrdinal: f.ordinal}, []rune(f.text), 0})
	}
	return out
}
func validSegment(a data.AssetSearchAssetRecord, r data.AssetSearchSegmentRecord) bool {
	source, v := r.Source, r.Segment
	return r.AssetExists && r.BindingValid && domain.ValidID(v.ID) && source.AssetID == a.Asset.ID && source.SHA256 == a.Asset.SHA256 && source.Timebase == 1000 && source.DurationTick == a.DurationMs && source.DurationTick > 0 && source.StartTick >= 0 && source.EndTick > source.StartTick && source.EndTick <= a.DurationMs && v.StartTick >= source.StartTick && v.EndTick <= source.EndTick && v.EndTick > v.StartTick && oneOf(v.Alignment, "provider", "text_changed", "human_checked") && (strings.HasPrefix(a.Asset.MIMEType, "audio/") || strings.HasPrefix(a.Asset.MIMEType, "video/"))
}
func (s *Service) original(ctx context.Context, p data.Principal, a data.AssetSearchAssetRecord) ([]rune, error) {
	filename, e := s.Assets.Resolve(ctx, p, a.Asset.ID)
	if e != nil {
		return nil, e
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	f, e := os.Open(filename)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, domain.CurrentAssetSearchLimits().TextFileBytes+1))
	if e != nil {
		return nil, e
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	h := sha256.Sum256(b)
	if int64(len(b)) != a.Size || hex.EncodeToString(h[:]) != a.Asset.SHA256 {
		return nil, domain.E("checksum_mismatch", "原件与登记摘要不符，未建立正文依据")
	}
	return decodeOriginal(b)
}

func (s *Service) scan(ctx context.Context, p data.Principal, branch, source string, inv data.AssetSearchInventory, audit io.Writer, visit func(container) error) (domain.AssetSearchCoverage, error) {
	limits := domain.CurrentAssetSearchLimits()
	coverage := domain.AssetSearchCoverage{Complete: true, UnsupportedSources: []string{"caption", "ocr", "visual", "semantic"}}
	remaining := limits.ScanCp
	emit := func(c container, reserved bool) (bool, error) {
		fmt.Fprintf(audit, "container/%s/%s/%s/%s/%d/%d/%d/%d\n", c.asset.ID, c.source.Kind, c.source.SourceID, c.source.Field, c.source.FieldOrdinal, c.offset, len(c.text), remaining)
		if (!reserved && len(c.text) > remaining) || ctx.Err() != nil {
			return false, nil
		}
		if e := visit(c); e != nil {
			if errors.Is(e, context.DeadlineExceeded) {
				return false, nil
			}
			return false, e
		}
		if !reserved {
			remaining -= len(c.text)
		}
		return true, nil
	}
	byID := map[string]data.AssetSearchAssetRecord{}
	for _, a := range inv.Assets {
		byID[a.Asset.ID] = a
	}
	if source == "all" || source == "metadata" {
		coverage.Metadata.Eligible = inv.TotalAssets
		coverage.Metadata.BudgetSkipped = inv.TotalAssets - len(inv.Assets)
		for _, a := range inv.Assets {
			complete := true
			for _, c := range metadataContainers(a) {
				ok, e := emit(c, false)
				if e != nil {
					return coverage, e
				}
				if !ok {
					complete = false
					break
				}
			}
			if complete {
				coverage.Metadata.Searched++
			} else {
				coverage.Metadata.BudgetSkipped++
			}
		}
	}
	if source == "all" || source == "text" {
		coverage.Text.Eligible = inv.TotalText
		loaded := 0
		var readBytes int64
		for _, a := range inv.Assets {
			if !strings.HasPrefix(a.Asset.MIMEType, "text/") {
				continue
			}
			fmt.Fprintf(audit, "original/%s/%d/%d/%d\n", a.Asset.ID, loaded, readBytes, remaining)
			if a.Size > limits.TextFileBytes {
				fmt.Fprintln(audit, "too_large")
				coverage.Text.TooLarge++
				continue
			}
			if loaded >= limits.TextFiles || readBytes+a.Size > limits.TotalTextBytes || ctx.Err() != nil || remaining == 0 {
				fmt.Fprintln(audit, "budget_skipped")
				coverage.Text.BudgetSkipped++
				continue
			}
			loaded++
			readBytes += a.Size
			text, e := s.original(ctx, p, a)
			if e != nil {
				fmt.Fprintln(audit, "unreadable")
				var de *domain.Error
				if errors.As(e, &de) && de.Code == "invalid_encoding" {
					coverage.Text.InvalidEncoding++
				} else if ctx.Err() != nil {
					coverage.Text.BudgetSkipped++
				} else {
					coverage.Text.ReadFailed++
				}
				continue
			}
			hash := digestText(string(text))
			fmt.Fprintln(audit, "decoded/"+hash)
			// Charge the complete original, including whitespace and separators.
			// Reserving before extraction prevents empty files from evading ScanCp.
			if len(text) > remaining {
				coverage.Text.BudgetSkipped++
				continue
			}
			remaining -= len(text)
			complete := true
			var failed error
			paragraphErr := eachParagraph(ctx, text, func(number, start, end int) bool {
				c := container{a.Asset, domain.AssetSearchSource{Kind: "text", SourceID: a.Asset.ID, Paragraph: number, ExtractorVersion: domain.AssetSearchExtractor, TextSHA256: hash}, domain.AssetSearchLocator{Kind: "paragraph", Paragraph: number, StartCp: start, EndCp: end}, text[start:end], start}
				ok, e := emit(c, true)
				if e != nil {
					failed = e
					return false
				}
				if !ok {
					complete = false
					return false
				}
				return true
			})
			if paragraphErr != nil {
				if !errors.Is(paragraphErr, context.DeadlineExceeded) {
					return coverage, paragraphErr
				}
				complete = false
			}
			if failed != nil {
				return coverage, failed
			}
			if complete {
				coverage.Text.Searched++
			} else {
				coverage.Text.BudgetSkipped++
			}
		}
		covered := coverage.Text.Searched + coverage.Text.TooLarge + coverage.Text.ReadFailed + coverage.Text.InvalidEncoding + coverage.Text.BudgetSkipped
		coverage.Text.BudgetSkipped += max(0, coverage.Text.Eligible-covered)
	}
	if source == "all" || source == "transcript" {
		coverage.TranscriptDocuments = inv.TotalDocuments
		coverage.Transcript.Eligible = inv.TotalSegments
		coverage.Transcript.BudgetSkipped = inv.TotalSegments - len(inv.Segments)
		for _, r := range inv.Segments {
			a, ok := byID[r.Source.AssetID]
			if !r.AssetExists || !r.BindingValid {
				coverage.Transcript.InvalidSource++
				continue
			}
			if !ok {
				coverage.Transcript.BudgetSkipped++
				continue
			}
			if !validSegment(a, r) {
				coverage.Transcript.InvalidSource++
				continue
			}
			src := domain.AssetSearchSource{Kind: "transcript", SourceID: r.ID, Revision: &r.Revision, BranchID: &branch, SegmentID: r.Segment.ID, TextSHA256: digestText(r.Segment.Text), Alignment: r.Segment.Alignment, EntityID: r.Source.EntityID, TakeID: r.Source.TakeID}
			c := container{a.Asset, src, domain.AssetSearchLocator{Kind: "sourceTime", StartTick: r.Segment.StartTick, EndTick: r.Segment.EndTick, Timebase: 1000}, []rune(r.Segment.Text), 0}
			scanned, e := emit(c, false)
			if e != nil {
				return coverage, e
			}
			if scanned {
				coverage.Transcript.Searched++
			} else {
				coverage.Transcript.BudgetSkipped++
			}
		}
	}
	for _, part := range []domain.AssetSearchCoveragePart{coverage.Metadata, coverage.Text, coverage.Transcript} {
		if part.Searched != part.Eligible {
			coverage.Complete = false
		}
	}
	return coverage, nil
}
