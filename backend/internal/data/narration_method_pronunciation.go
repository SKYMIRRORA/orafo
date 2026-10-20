package data

import (
	"orafo/internal/domain"
	"sort"
)

func (x *commandTx) narrationPronunciationCommand(r domain.NarrationStepRequestV1) (domain.Command, error) {
	c := x.c
	c.Scope = domain.Scope{EntityIDs: []string{}}
	c.ExpectedRevisions = map[string]int64{}
	x.c = c
	edit := r.Operation.Pronunciation
	dictionary, _, e := PronunciationRules(x.ctx, x.tx, x.p.WorkspaceID, c.ProjectID, c.BranchID)
	if e != nil {
		return c, e
	}
	id := domain.NarrationMethodDerivedID(c.BranchID, "dictionary", "pronunciation")
	revision := int64(0)
	if dictionary != nil {
		id = domain.String(dictionary, "id")
		revision = int64(domain.Number(dictionary, "revision"))
		if _, e = x.load("pronunciationDictionary", id, true); e != nil {
			return c, e
		}
	}
	if revision != edit.DictionaryRevision {
		return c, narrationStepConflict("发音词典已变化，请重新读取当前分支的词典")
	}
	x.c.ExpectedRevisions[id] = revision
	// The original pronunciation primitive reevaluates every speech document in
	// this branch. Pin every one, including documents outside this Invocation.
	// This is intentionally not presented as an isolated sentence operation.
	docs, e := rows(x.ctx, x.tx, `SELECT to_jsonb(d) FROM speech_documents d WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 ORDER BY id FOR UPDATE`, x.p.WorkspaceID, c.ProjectID, c.BranchID)
	if e != nil {
		return c, e
	}
	for _, row := range docs {
		if _, e = x.load("speechDocument", domain.String(row, "id"), true); e != nil {
			return c, e
		}
		entity := domain.String(row, "entity_id")
		if _, e = x.load("entity", entity, true); e != nil {
			return c, e
		}
		if e = x.scoped(entity); e != nil {
			return c, e
		}
	}
	c = x.c
	if r.Operation.Kind == "pronunciation-save" {
		c.Type = "pronunciation.entry.save"
		c.Payload = marshalJSON(domain.Row{"dictionaryId": id, "entry": edit.Entry})
	} else {
		c.Type = "pronunciation.entry.withdraw"
		c.Payload = marshalJSON(domain.Row{"dictionaryId": id, "termId": edit.TermID})
	}
	return c, nil
}

func (x *commandTx) narrationPronunciationImpact() (domain.NarrationPronunciationImpactV1, error) {
	out := domain.NarrationPronunciationImpactV1{BranchID: x.c.BranchID, Documents: []domain.NarrationPronunciationDocumentImpactV1{}}
	for _, change := range normalizedFilmChanges(x.changes) {
		if change.ResourceType == "pronunciationDictionary" {
			out.DictionaryID = change.ResourceID
		}
		if change.ResourceType != "speechDocument" || change.Before == nil || change.After == nil {
			continue
		}
		doc, e := decodeSpeech(change.After)
		if e != nil {
			return out, e
		}
		entityID := domain.String(change.After, "entity_id")
		entity, e := x.load("entity", entityID, true)
		if e != nil {
			return out, e
		}
		item := domain.NarrationPronunciationDocumentImpactV1{DocumentID: change.ResourceID, EntityID: entityID, Title: domain.String(entity, "title"), RevisionBefore: int64(domain.Number(change.Before, "revision")), RevisionAfter: int64(domain.Number(change.After, "revision")), ReviewSegmentIDs: []string{}}
		for _, line := range doc.Segments {
			if line.ReadingNeedsConfirmation {
				item.ReviewSegmentIDs = append(item.ReviewSegmentIDs, line.ID)
			}
		}
		out.Documents = append(out.Documents, item)
	}
	sort.Slice(out.Documents, func(i, j int) bool { return out.Documents[i].DocumentID < out.Documents[j].DocumentID })
	return out, nil
}
