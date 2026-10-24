package data

import (
	"context"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// PropOriginQuerier is shared by ordinary reads and the existing Runtime
// transaction. Foreign originals are never authorized by Take provenance.
type PropOriginQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type PropAssetOrigin struct {
	LinkID               string           `json:"linkId"`
	LinkRevision         int64            `json:"linkRevision"`
	SourceProjectID      string           `json:"sourceProjectId"`
	SourceBranchID       string           `json:"sourceBranchId"`
	SourceScriptID       string           `json:"sourceScriptId"`
	SourceEntityID       string           `json:"sourceEntityId"`
	SourceEntityRevision int64            `json:"sourceEntityRevision"`
	SourceTakeID         string           `json:"sourceTakeId"`
	SourceTakeRevision   int64            `json:"sourceTakeRevision"`
	SourceTakeStatus     string           `json:"sourceTakeStatus"`
	AssetID              string           `json:"assetId"`
	SHA256               string           `json:"sha256"`
	CommandID            string           `json:"commandId"`
	BasisRevisions       map[string]int64 `json:"basisRevisions"`
}

type VerifiedPropAsset struct {
	// Raw server-side original; storage_key must never enter a public DTO.
	Asset        domain.Row
	Origin       *PropAssetOrigin
	SourceDigest string
}

type NovelEpisodePropView struct {
	LinkID         string       `json:"linkId"`
	LinkRevision   int64        `json:"linkRevision"`
	Entity         domain.Row   `json:"entity"`
	Takes          []domain.Row `json:"takes"`
	Assets         []domain.Row `json:"assets"`
	Fresh          bool         `json:"fresh"`
	Reason         string       `json:"reason,omitempty"`
	ChildEntityIDs []string     `json:"childEntityIds"`
}

type NovelEpisodePropsView struct {
	Links []domain.Row           `json:"links"`
	Props []NovelEpisodePropView `json:"props"`
}

type NovelEpisodeProjection struct {
	Links      []domain.Row
	References []domain.Row
	Assets     []domain.Row
}

func VerifyPropAssetOrigin(ctx context.Context, q PropOriginQuerier, p Principal, childProjectID, childBranchID, childPropID, childTakeID, assetID string, lock bool) (VerifiedPropAsset, error) {
	return verifyPropAssetOrigin(ctx, q, p, childProjectID, childBranchID, childPropID, childTakeID, assetID, lock)
}

func (s *Store) NovelEpisodeProps(ctx context.Context, p Principal, project, branch string) (NovelEpisodePropsView, error) {
	out, err := s.novelEpisodeProps(ctx, p, project, branch)
	if err == nil {
		err = s.CheckProject(ctx, p, project)
	}
	if err != nil {
		return NovelEpisodePropsView{Links: []domain.Row{}, Props: []NovelEpisodePropView{}}, err
	}
	return out, nil
}

func LoadNovelEpisodeProjection(ctx context.Context, q PropOriginQuerier, workspaceID, project, branch string) (NovelEpisodeProjection, error) {
	return loadNovelEpisodeProjection(ctx, q, workspaceID, project, branch)
}
