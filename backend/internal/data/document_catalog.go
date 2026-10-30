package data

import "strings"

const (
	planeDocument  = "document"
	planeHistory   = "history"
	planeRuntime   = "runtime"
	planeAccount   = "account"
	planeCommunity = "community"
	planePersonal  = "personal"
	planeKnowledge = "knowledge"
	planeSandbox   = "sandbox"
	planeSystem    = "system"
)

// explicitPlanes holds tables whose name does not already say which plane
// they belong to. Prefixed families are classified by automaticPlane.
var explicitPlanes = map[string]string{
	"access_tokens":                       planeAccount,
	"account_preferences":                 planeAccount,
	"archive_import_objects":              planeRuntime,
	"archive_import_operations":           planeRuntime,
	"asset_metadata":                      planeDocument,
	"asset_reuse_receipts":                planeRuntime,
	"asset_trash":                         planeRuntime,
	"asset_trash_requests":                planeRuntime,
	"asset_use_record_events":             planeHistory,
	"asset_use_records":                   planeHistory,
	"assets":                              planeDocument,
	"board_items":                         planeDocument,
	"boards":                              planeDocument,
	"branch_identities":                   planeHistory,
	"branches":                            planeDocument,
	"brand_kit_revisions":                 planeDocument,
	"brand_kits":                          planeDocument,
	"brief_revisions":                     planeHistory,
	"briefs":                              planeDocument,
	"cache_authority":                     planeSystem,
	"captions":                            planeDocument,
	"character_identities":                planeRuntime,
	"character_identity_bindings":         planeRuntime,
	"character_identity_save_requests":    planeRuntime,
	"character_identity_versions":         planeRuntime,
	"checkpoints":                         planeDocument,
	"clips":                               planeDocument,
	"collection_asset_member_versions":    planeHistory,
	"commands":                            planeHistory,
	"console_asset_verification_receipts": planeSystem,
	"console_worker_heartbeats":           planeSystem,
	"constraints":                         planeDocument,
	"creation_share_commands":             planeHistory,
	"creation_shares":                     planeHistory,
	"creation_versions":                   planeHistory,
	"creative_collections":                planeDocument,
	"creative_entities":                   planeDocument,
	"delivery_drafts":                     planeDocument,
	"delivery_packages":                   planeHistory,
	"delivery_revisions":                  planeHistory,
	"delivery_use_decisions":              planeHistory,
	"domain_events":                       planeHistory,
	"drama_knowledge_previews":            planeRuntime,
	"entity_detail_decisions":             planeDocument,
	"entity_detail_documents":             planeDocument,
	"entity_detail_versions":              planeDocument,
	"entity_revisions":                    planeHistory,
	"media_exports":                       planeHistory,
	"media_candidate_reviews":             planeHistory,
	"story_series":                        planeRuntime,
	"memberships":                         planeAccount,
	"model_metadata":                      planeSystem,
	"model_metadata_commands":             planeSystem,
	"novel_episode_links":                 planeRuntime,
	"outbox":                              planeHistory,
	"paper_edits":                         planeDocument,
	"platform_message_reads":              planeAccount,
	"platform_message_requests":           planeAccount,
	"platform_messages":                   planeAccount,
	"project_asset_references":            planeRuntime,
	"project_brand_kit_pins":              planeDocument,
	"project_imports":                     planeHistory,
	"project_lifecycle_events":            planeHistory,
	"project_team_execution_bindings":     planeRuntime,
	"project_team_items":                  planeDocument,
	"project_team_submissions":            planeHistory,
	"projects":                            planeDocument,
	"pronunciation_dictionaries":          planeDocument,
	"reference_bindings":                  planeDocument,
	"relations":                           planeDocument,
	"requirement_changes":                 planeHistory,
	"review_comments":                     planeDocument,
	"review_decisions":                    planeHistory,
	"review_rounds":                       planeDocument,
	"reviewer_requirements":               planeHistory,
	"script_documents":                    planeDocument,
	"script_revisions":                    planeHistory,
	// Setter records include private drafts and original Run/application receipts.
	// Their source revisions bind the original branch and cannot be copied as a
	// current document or inherited approval in snapshots/new branches.
	"script_setter_records": planeRuntime,
	"speech_documents":      planeDocument,
	"speech_revisions":      planeHistory,
	"support_feedback":      planeAccount,
	"takes":                 planeDocument,
	"timelines":             planeDocument,
	"tracks":                planeDocument,
	"transcript_revisions":  planeHistory,
	"transcripts":           planeDocument,
	"user_draft_requests":   planePersonal,
	"user_drafts":           planePersonal,
	"user_profiles":         planeAccount,
	"users":                 planeAccount,
	"workspace_audit":       planeAccount,
	"workspace_invitations": planeAccount,
	"workspaces":            planeAccount,
}

type snapshotTable struct {
	Name        string
	ProjectWide bool
}

// snapshotDocumentTables is the live editor read, in the order the snapshot
// has always returned. Project-wide rows are shared by every branch.
var snapshotDocumentTables = []snapshotTable{
	{"project_brand_kit_pins", false},
	{"creative_entities", false},
	{"board_items", false},
	{"relations", false},
	{"reference_bindings", false},
	{"paper_edits", false},
	{"transcripts", false},
	{"script_documents", false},
	{"assets", true},
	{"takes", false},
	{"tracks", false},
	{"clips", false},
	{"captions", false},
	{"review_comments", false},
	{"checkpoints", false},
	{"constraints", false},
	{"review_rounds", false},
	{"asset_metadata", true},
	{"brand_kits", false},
	{"brand_kit_revisions", false},
	{"speech_documents", false},
	{"pronunciation_dictionaries", false},
	{"creative_collections", false},
	{"entity_detail_documents", false},
	{"entity_detail_versions", false},
	{"entity_detail_decisions", false},
}

// snapshotSingletons are read as the one current row, not as a detail list.
var snapshotSingletons = []string{"briefs", "timelines"}

// documentOutsideSnapshot explains document tables that are not detail rows.
// Changing this list is a product decision: import and branch copy follow it.
var documentOutsideSnapshot = map[string]string{
	"projects":           "项目头写在快照的 project 字段",
	"branches":           "打开的分支由请求决定，不作为明细列表",
	"boards":             "画板随分支复制；快照用项目上的 boardId 和画板条目",
	"delivery_drafts":    "未冻结的交付草稿不进工程快照，也不随分支复制",
	"project_team_items": "协作责任从专用事项接口读取；固定正式作品仍从原工程快照读取",
}

// documentNotCopied explains document tables a new branch does not duplicate.
var documentNotCopied = map[string]string{
	"projects":            "项目只有一行",
	"branches":            "新分支是新的头，不复制旧头",
	"assets":              "素材按项目共享",
	"asset_metadata":      "素材说明跟着项目里的素材",
	"review_comments":     "意见留在提出它的分支",
	"review_rounds":       "审核轮次留在原分支",
	"checkpoints":         "检查点留在原分支",
	"brand_kits":          "品牌母版留在原分支，新分支只复制引用钉",
	"brand_kit_revisions": "品牌版本留在母版所在的分支",
	"delivery_drafts":     "未冻结交付草稿不带进新分支",
	"project_team_items":  "责任、审核与执行绑定保留在原分支；新分支不继承人员分派或原批准",
}

func tablePlane(name string) (string, bool) {
	if plane, ok := explicitPlanes[name]; ok {
		return plane, true
	}
	if plane, ok := automaticPlane(name); ok {
		return plane, true
	}
	return "", false
}

func automaticPlane(name string) (string, bool) {
	switch {
	case strings.HasPrefix(name, "council_"):
		return planeRuntime, true
	case strings.HasPrefix(name, "community_"), name == "source_publication_generations":
		return planeCommunity, true
	case strings.HasPrefix(name, "personal_"), strings.HasPrefix(name, "node_conversation"):
		return planePersonal, true
	case strings.HasPrefix(name, "knowledge_"):
		return planeKnowledge, true
	case strings.HasPrefix(name, "sandbox_"):
		return planeSandbox, true
	case strings.HasPrefix(name, "billing_"), strings.HasPrefix(name, "auth_"):
		return planeAccount, true
	case name == "schema_migrations":
		return planeSystem, true
	case strings.HasPrefix(name, "runtime_"):
		return planeRuntime, true
	}
	for _, prefix := range []string{
		"character_method_", "comic_method_", "interview_method_", "long_video_method_",
		"narration_method_", "product_visual_", "reference_video_", "research_method_",
		"series_adaptation_", "story_method_", "skill_invocation_", "production_",
		"render_plan_", "creative_decision_", "edit_lease", "edit_takeover",
		"upload_", "import_batch", "asset_organization", "text_revision_",
		"audio_delivery_", "clip_replacement_", "drama_agent_", "drama_script_",
		"collaboration_", "creative_team_", "drama_director_", "drama_memory_", "layer_animation_",
	} {
		if strings.HasPrefix(name, prefix) {
			return planeRuntime, true
		}
	}
	switch name {
	case "transcription_jobs", "provider_usage":
		return planeRuntime, true
	}
	return "", false
}
