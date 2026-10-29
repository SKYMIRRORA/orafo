package drama

import (
	"embed"
	"fmt"
	"regexp"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const ProfessionalTextExecution = "professional_text"
const ProfessionalReadOperation = "drama.professional.input.read"

// Professional tasks produce reviewable text plans, analyses or translations.
// They do not observe media, create media files, approve fees or adopt output.
//
//go:embed professional_catalog.json professional.schema.json
var professionalFS embed.FS

type ProfessionalTaskDefinition struct {
	TaskType      string         `json:"taskType"`
	RoleID        string         `json:"roleId"`
	DisplayName   string         `json:"displayName"`
	OutputType    string         `json:"outputType"`
	Instructions  string         `json:"instructions"`
	PayloadSchema map[string]any `json:"payloadSchema"`
}

var professionalDefinitions []ProfessionalTaskDefinition

// ProfessionalTasks returns independent copies in the reviewed catalog order.
func ProfessionalTasks() []ProfessionalTaskDefinition {
	if err := ready(); err != nil {
		panic("drama professional registry initialization failed: " + err.Error())
	}
	out := make([]ProfessionalTaskDefinition, len(professionalDefinitions))
	for i, d := range professionalDefinitions {
		out[i] = cloneProfessionalDefinition(d)
	}
	return out
}

func ProfessionalTask(taskType string) (ProfessionalTaskDefinition, bool) {
	if ready() != nil {
		return ProfessionalTaskDefinition{}, false
	}
	for _, d := range professionalDefinitions {
		if d.TaskType == taskType {
			return cloneProfessionalDefinition(d), true
		}
	}
	return ProfessionalTaskDefinition{}, false
}

func ProfessionalTaskForRole(roleID string) (ProfessionalTaskDefinition, bool) {
	d, ok := ProfessionalTask("professional." + roleID)
	return d, ok && d.RoleID == roleID
}

func cloneProfessionalDefinition(d ProfessionalTaskDefinition) ProfessionalTaskDefinition {
	d.PayloadSchema = cloneMap(d.PayloadSchema)
	return d
}

func registerProfessionalTasks(compiler *jsonschema.Compiler, roles *[]RoleDefinition, tasks *[]TaskDefinition, ops *[]OperationDefinition) error {
	const documentID = schemaBase + "professional.schema.json"
	raw, err := professionalFS.ReadFile("professional.schema.json")
	if err != nil {
		return err
	}
	doc, err := parseJSON(raw)
	if err != nil {
		return err
	}
	state.documents[documentID] = doc
	if err := compiler.AddResource(documentID, doc); err != nil {
		return err
	}
	var source []struct {
		TaskType, RoleID, DisplayName, OutputType, Instructions, PayloadDefinition string
	}
	raw, err = professionalFS.ReadFile("professional_catalog.json")
	if err != nil {
		return err
	}
	if err := StrictDecode(raw, &source); err != nil {
		return err
	}
	if len(source) != 36 {
		return fmt.Errorf("professional catalog must contain 36 reviewed roles")
	}
	idPattern := regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	seenRoles, seenOutputs := map[string]bool{}, map[string]bool{}
	allRoles := make([]string, 0, len(source))
	newDefinitions := make([]ProfessionalTaskDefinition, 0, len(source))
	ref := func(name string) map[string]any { return map[string]any{"$ref": documentID + "#/$defs/" + name} }
	for _, entry := range source {
		if !idPattern.MatchString(entry.RoleID) || entry.TaskType != "professional."+entry.RoleID || !idPattern.MatchString(entry.OutputType) || entry.DisplayName == "" || entry.Instructions == "" || seenRoles[entry.RoleID] || seenOutputs[entry.OutputType] {
			return fmt.Errorf("invalid or duplicate professional task %s", entry.TaskType)
		}
		if _, exists := state.tasks[entry.TaskType]; exists {
			return fmt.Errorf("professional task collides with existing task %s", entry.TaskType)
		}
		seenRoles[entry.RoleID], seenOutputs[entry.OutputType] = true, true
		allRoles = append(allRoles, entry.RoleID)
		payload, err := inlineSchema(ref(entry.PayloadDefinition), documentID, map[string]bool{})
		if err != nil {
			return err
		}
		payloadSchema := payload.(map[string]any)
		kind, ok := payloadSchema["properties"].(map[string]any)["kind"].(map[string]any)["const"].(string)
		if !ok || kind != entry.OutputType {
			return fmt.Errorf("professional payload kind differs from outputType: %s", entry.TaskType)
		}
		resultSchema := closedObject(map[string]any{
			"schemaVersion": map[string]any{"const": 1}, "taskType": map[string]any{"const": entry.TaskType},
			"inputDigest": ref("Digest"), "payload": payloadSchema,
			"unresolved": map[string]any{"type": "array", "maxItems": 32, "items": ref("Text")},
		}, []string{"schemaVersion", "taskType", "inputDigest", "payload", "unresolved"})
		id := schemaBase + entry.TaskType + ".result.json"
		resultSchema["$id"], resultSchema["$schema"] = id, "https://json-schema.org/draft/2020-12/schema"
		if err := compiler.AddResource(id, resultSchema); err != nil {
			return err
		}
		compiled, err := compiler.Compile(id)
		if err != nil {
			return err
		}
		state.validators[entry.TaskType+":payload"] = compiled
		inlined, err := inlineSchema(resultSchema, documentID, map[string]bool{})
		if err != nil {
			return err
		}
		state.taskSchemas[entry.TaskType] = inlined.(map[string]any)
		submitID := "drama.professional." + entry.RoleID + ".submit"
		submit := OperationDefinition{OperationID: submitID, Available: true, AllowedRoles: []string{entry.RoleID}, SideEffect: "proposal", Idempotency: "callId+inputDigest+argsDigest; equal replay original proposal; mismatch reject; never adoption"}
		submit.InputSchema = closedObject(map[string]any{
			"expectedInputDigest": ref("Digest"), "payload": payloadSchema,
			"replacesProposalId": map[string]any{"anyOf": []any{ref("ID"), map[string]any{"type": "null"}}},
		}, []string{"expectedInputDigest", "payload", "replacesProposalId"})
		submit.OutputSchema = closedObject(map[string]any{
			"proposalRefId": ref("ID"), "outputType": map[string]any{"const": entry.OutputType},
			"state": map[string]any{"const": "submitted"}, "inputDigest": ref("Digest"), "notApplied": map[string]any{"const": true},
		}, []string{"proposalRefId", "outputType", "state", "inputDigest", "notApplied"})
		if err := registerProfessionalOperation(compiler, submit, ops); err != nil {
			return err
		}
		reviewer := "final_qc"
		if entry.RoleID == reviewer {
			reviewer = "script_reviewer"
		}
		task := TaskDefinition{TaskType: entry.TaskType, DisplayName: entry.DisplayName, ExecutionKind: ProfessionalTextExecution, TargetKinds: []string{"entity"}, RequiredInputs: []string{"frozen-source", "task-instruction"}, RoleID: entry.RoleID, OutputType: entry.OutputType, ReviewerRoleID: reviewer, ValidatorIDs: []string{"professional.schema", "professional.evidence", "professional.proposal_consistency"}, OperationIDs: []string{ProfessionalReadOperation, submitID}, Available: true}
		*tasks = append(*tasks, task)
		state.tasks[task.TaskType] = task
		newDefinitions = append(newDefinitions, ProfessionalTaskDefinition{entry.TaskType, entry.RoleID, entry.DisplayName, entry.OutputType, entry.Instructions, payloadSchema})
		found := false
		for i := range *roles {
			if (*roles)[i].RoleID == entry.RoleID {
				(*roles)[i].Available, (*roles)[i].AvailabilityReason, found = true, "", true
				break
			}
		}
		if !found {
			*roles = append(*roles, RoleDefinition{RoleID: entry.RoleID, RoleRevision: 1, Available: true})
		}
	}
	read := OperationDefinition{OperationID: ProfessionalReadOperation, Available: true, AllowedRoles: allRoles, SideEffect: "read", Idempotency: "callId+inputDigest+argsDigest; equal replay original frozen read receipt; no live fetch"}
	read.InputSchema = closedObject(map[string]any{"inputRefId": ref("ID")}, []string{"inputRefId"})
	read.OutputSchema = closedObject(map[string]any{
		"inputRefId": ref("ID"), "sourceDigest": ref("Digest"), "data": true,
		"storySeriesContext": map[string]any{"$ref": schemaBase + "roles.schema.json#/$defs/CreativeStorySeriesContext"},
		"coverage":           closedObject(map[string]any{"readReceiptId": ref("ID"), "complete": map[string]any{"const": true}}, []string{"readReceiptId", "complete"}),
	}, []string{"inputRefId", "sourceDigest", "data", "coverage"})
	if err := registerProfessionalOperation(compiler, read, ops); err != nil {
		return err
	}
	professionalDefinitions = newDefinitions
	return nil
}

func closedObject(properties map[string]any, required []string) map[string]any {
	// The offline compiler accepts JSON values (not native []string/int).
	return cloneMap(map[string]any{"type": "object", "additionalProperties": false, "properties": properties, "required": required})
}

func registerProfessionalOperation(compiler *jsonschema.Compiler, op OperationDefinition, ops *[]OperationDefinition) error {
	if _, exists := state.ops[op.OperationID]; exists {
		return fmt.Errorf("duplicate professional operation %s", op.OperationID)
	}
	for _, direction := range []string{"input", "output"} {
		schema := op.InputSchema
		if direction == "output" {
			schema = op.OutputSchema
		}
		id := schemaBase + op.OperationID + "." + direction + ".json"
		doc := cloneMap(schema)
		doc["$id"], doc["$schema"] = id, "https://json-schema.org/draft/2020-12/schema"
		if err := compiler.AddResource(id, doc); err != nil {
			return err
		}
		compiled, err := compiler.Compile(id)
		if err != nil {
			return err
		}
		state.validators[op.OperationID+":"+direction] = compiled
	}
	state.ops[op.OperationID] = op
	*ops = append(*ops, op)
	return nil
}
