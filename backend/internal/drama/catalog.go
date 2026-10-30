package drama

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const schemaBase = "https://schemas.orafo.local/drama-agents-v1/"

// These are copies of the reviewed design contracts. A source-parity test
// prevents the executable copy from silently diverging from that contract.
//
//go:embed contracts/*.json
var contractFS embed.FS

var initialTasks = map[string]bool{"episode.draft": true, "episode.revise": true, "script.audit": true, "script.recheck": true, "shot.plan": true, "shot.revise": true}
var initialOperations = map[string]bool{"drama.script.revision.read": true, "drama.script.draft.propose": true, "drama.script.patch.propose": true, "drama.review.findings.submit": true, "drama.capabilities.read": true, "drama.scene.design.propose": true, "drama.scene.coverage.propose": true, "drama.shots.plan.propose": true}
var initialRoles = map[string]bool{"episode_writer": true, "script_reviewer": true, "director": true}

// InitialTaskTypes and InitialRoleIDs expose the first-batch executable
// contract as a single source. Any allowlist derived from them (project
// collaboration metadata filtering) must call these instead of maintaining a
// second hand-written copy that can silently drift.
func InitialTaskTypes() []string {
	out := make([]string, 0, len(initialTasks))
	for task := range initialTasks {
		out = append(out, task)
	}
	sort.Strings(out)
	return out
}
func InitialRoleIDs() []string {
	out := make([]string, 0, len(initialRoles))
	for role := range initialRoles {
		out = append(out, role)
	}
	sort.Strings(out)
	return out
}
var state struct {
	sync.Once
	err         error
	catalog     CatalogSnapshot
	tasks       map[string]TaskDefinition
	ops         map[string]OperationDefinition
	documents   map[string]any
	taskSchemas map[string]map[string]any
	validators  map[string]*jsonschema.Schema
	routes      map[string]string
}

type denyLoader struct{}

func (denyLoader) Load(uri string) (any, error) {
	return nil, fmt.Errorf("unregistered offline schema %s", uri)
}

func ready() error { state.Do(func() { state.err = load() }); return state.err }
func load() error {
	state.tasks = map[string]TaskDefinition{}
	state.ops = map[string]OperationDefinition{}
	state.documents = map[string]any{}
	state.taskSchemas = map[string]map[string]any{}
	state.validators = map[string]*jsonschema.Schema{}
	state.routes = map[string]string{}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	compiler.UseLoader(denyLoader{})
	for _, name := range []string{"common.schema.json", "roles.schema.json"} {
		raw, err := contractFS.ReadFile("contracts/" + name)
		if err != nil {
			return err
		}
		doc, err := parseJSON(raw)
		if err != nil {
			return err
		}
		state.documents[schemaBase+name] = doc
		if err = compiler.AddResource(schemaBase+name, doc); err != nil {
			return err
		}
	}
	commonDefinitions := state.documents[schemaBase+"common.schema.json"].(map[string]any)["$defs"].(map[string]any)
	for name := range commonDefinitions {
		compiled, err := compiler.Compile(schemaBase + "common.schema.json#/$defs/" + name)
		if err != nil {
			return err
		}
		state.validators["common:"+name] = compiled
	}
	var tasks []TaskDefinition
	var ops []OperationDefinition
	var roles []RoleDefinition
	if err := readContract("tasks.json", &tasks); err != nil {
		return err
	}
	if err := readContract("operations.json", &ops); err != nil {
		return err
	}
	if err := readContract("roles.json", &roles); err != nil {
		return err
	}
	for i := range roles {
		roles[i].Available = initialRoles[roles[i].RoleID]
		if !roles[i].Available {
			roles[i].AvailabilityReason = "first_batch_not_implemented"
		}
	}
	for i := range tasks {
		task := &tasks[i]
		task.Available = initialTasks[task.TaskType]
		if !task.Available {
			task.AvailabilityReason = "first_batch_not_implemented"
		}
		state.tasks[task.TaskType] = *task
	}
	for i := range ops {
		op := &ops[i]
		op.Available = initialOperations[op.OperationID]
		if !op.Available {
			op.AvailabilityReason = "first_batch_not_implemented"
		}
		state.ops[op.OperationID] = *op
		for _, direction := range []string{"input", "output"} {
			schema := op.InputSchema
			if direction == "output" {
				schema = op.OutputSchema
			}
			id := schemaBase + op.OperationID + "." + direction + ".json"
			doc := cloneMap(schema)
			doc["$id"] = id
			doc["$schema"] = "https://json-schema.org/draft/2020-12/schema"
			if err := compiler.AddResource(id, doc); err != nil {
				return err
			}
			compiled, err := compiler.Compile(id)
			if err != nil {
				return err
			}
			state.validators[op.OperationID+":"+direction] = compiled
		}
	}
	roleDoc := state.documents[schemaBase+"roles.schema.json"].(map[string]any)
	branches := roleDoc["$defs"].(map[string]any)["RoleResult"].(map[string]any)["oneOf"].([]any)
	for _, branch := range branches {
		m := branch.(map[string]any)
		taskType := m["properties"].(map[string]any)["taskType"].(map[string]any)["const"].(string)
		if !initialTasks[taskType] {
			continue
		}
		schema := cloneMap(m)
		payload := schema["properties"].(map[string]any)["payload"].(map[string]any)
		if mode := modeForTask(taskType); mode != "" {
			payload["allOf"] = append(payload["allOf"].([]any), map[string]any{"properties": map[string]any{"mode": map[string]any{"const": mode}}})
		}
		if taskType == "shot.plan" || taskType == "shot.revise" {
			payload["allOf"] = append(payload["allOf"].([]any), map[string]any{"properties": map[string]any{"kind": map[string]any{"const": "shot_plan"}}})
		}
		schema["$schema"] = "https://json-schema.org/draft/2020-12/schema"
		// The RoleResult branch originated inside roles.schema.json.
		// Absolute local references retain that origin in the standalone task.
		rewriteRefs(schema, schemaBase+"roles.schema.json")
		id := schemaBase + taskType + ".result.json"
		schema["$id"] = id
		if err := compiler.AddResource(id, schema); err != nil {
			return err
		}
		compiled, err := compiler.Compile(id)
		if err != nil {
			return err
		}
		state.validators[taskType+":payload"] = compiled
		inlined, err := inlineSchema(schema, schemaBase+"roles.schema.json", map[string]bool{})
		if err != nil {
			return err
		}
		state.taskSchemas[taskType] = inlined.(map[string]any)
	}
	if err := registerProfessionalTasks(compiler, &roles, &tasks, &ops); err != nil {
		return err
	}
	if err := registerSpecialtyTasks(compiler, &tasks, &ops); err != nil {
		return err
	}
	if err := registerAgentMediaOperations(compiler, &ops); err != nil {
		return err
	}
	if err := registerWritingPlanOperation(compiler, &ops); err != nil {
		return err
	}
	if err := registerDirectorInputReadOperation(compiler, &ops); err != nil {
		return err
	}
	var routes []struct {
		Code       string `json:"code"`
		FromRoleID string `json:"fromRoleId"`
		ToTaskType string `json:"toTaskType"`
	}
	if err := readContract("rework.json", &routes); err != nil {
		return err
	}
	for _, route := range routes {
		key := route.FromRoleID + ":" + route.Code
		if old, ok := state.routes[key]; ok && old != route.ToTaskType {
			return fmt.Errorf("conflicting rework route %s", key)
		}
		state.routes[key] = route.ToTaskType
	}
	// Hash exact reviewed inputs, not map iteration order or a provider prompt.
	h := sha256.New()
	for _, name := range []string{"common.schema.json", "roles.schema.json", "roles.json", "tasks.json", "operations.json", "rework.json"} {
		raw, _ := contractFS.ReadFile("contracts/" + name)
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write(raw)
		h.Write([]byte{0})
	}
	for _, name := range []string{"professional_catalog.json", "professional.schema.json"} {
		raw, err := professionalFS.ReadFile(name)
		if err != nil {
			return err
		}
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write(raw)
		h.Write([]byte{0})
	}
	specialtyRaw, err := json.Marshal(SpecialtyTasks())
	if err != nil {
		return err
	}
	h.Write([]byte("specialty-tasks-v1\x00"))
	h.Write(specialtyRaw)
	h.Write([]byte{0})
	mediaRaw, err := json.Marshal(AgentMediaOperations())
	if err != nil {
		return err
	}
	h.Write([]byte("agent-media-operations-v1\x00"))
	h.Write(mediaRaw)
	h.Write([]byte{0})
	for _, op := range ops {
		if op.OperationID == WritingPlanReadOperation {
			raw, err := json.Marshal(op)
			if err != nil {
				return err
			}
			h.Write([]byte("writing-plan-read-v1\x00"))
			h.Write(raw)
			h.Write([]byte{0})
		}
		if op.OperationID == DirectorInputReadOperation {
			raw, err := json.Marshal(op)
			if err != nil {
				return err
			}
			h.Write([]byte("director-input-read-v1\x00"))
			h.Write(raw)
			h.Write([]byte{0})
		}
	}
	state.catalog = CatalogSnapshot{Profile: Profile, Revision: 1, Digest: hex.EncodeToString(h.Sum(nil)), Roles: roles, Tasks: tasks, Operations: ops}
	return nil
}
func readContract(name string, dst any) error {
	raw, err := contractFS.ReadFile("contracts/" + name)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}
func cloneMap(m map[string]any) map[string]any {
	raw, _ := json.Marshal(m)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

// Catalog includes unavailable definitions for discovery. Only explicitly
// Available operations may be handed to a provider or called by the executor.
func Catalog() CatalogSnapshot {
	if err := ready(); err != nil {
		panic("drama contract registry initialization failed: " + err.Error())
	}
	raw, _ := json.Marshal(state.catalog)
	var out CatalogSnapshot
	_ = json.Unmarshal(raw, &out)
	return out
}

// ExternalCatalog returns only Available=true roles/tasks/operations for public
// HTTP discovery (DR-01). Internal Catalog() still exposes the full contract,
// including first_batch_not_implemented rows for parity tests.
func ExternalCatalog() CatalogSnapshot {
	full := Catalog()
	out := CatalogSnapshot{Profile: full.Profile, Revision: full.Revision, Digest: full.Digest}
	for _, role := range full.Roles {
		if role.Available {
			out.Roles = append(out.Roles, role)
		}
	}
	for _, task := range full.Tasks {
		if task.Available {
			out.Tasks = append(out.Tasks, task)
		}
	}
	for _, op := range full.Operations {
		if op.Available {
			out.Operations = append(out.Operations, op)
		}
	}
	return out
}
func Task(taskType string) (TaskDefinition, error) {
	if err := ready(); err != nil {
		return TaskDefinition{}, err
	}
	task, ok := state.tasks[taskType]
	if !ok || !task.Available {
		return TaskDefinition{}, invalid("DRAMA_TASK_UNAVAILABLE", "task type %s is not executable in this batch", taskType)
	}
	task.OperationIDs = append([]string{}, task.OperationIDs...)
	task.ValidatorIDs = append([]string{}, task.ValidatorIDs...)
	task.TargetKinds = append([]string{}, task.TargetKinds...)
	task.RequiredInputs = append([]string{}, task.RequiredInputs...)
	return task, nil
}
func OperationsForTask(taskType string) ([]OperationDefinition, error) {
	task, err := Task(taskType)
	if err != nil {
		return nil, err
	}
	out := []OperationDefinition{}
	for _, id := range task.OperationIDs {
		op, ok := state.ops[id]
		if !ok || !op.Available {
			if task.ExecutionKind == ProfessionalTextExecution {
				return nil, invalid("DRAMA_TOOL_UNAVAILABLE", "required professional operation is not executable")
			}
			continue
		}
		if task.ExecutionKind == ProfessionalTextExecution && !AllowsOperation(taskType, id) {
			return nil, invalid("DRAMA_TOOL_UNAVAILABLE", "required professional operation does not allow this role")
		}
		op.InputSchema, err = SchemaForOperation(id, "input")
		if err != nil {
			return nil, err
		}
		op.OutputSchema, err = SchemaForOperation(id, "output")
		if err != nil {
			return nil, err
		}
		op.AllowedRoles = append([]string{}, op.AllowedRoles...)
		out = append(out, op)
	}
	return out, nil
}
func AllowsOperation(taskType, operationID string) bool {
	task, err := Task(taskType)
	if err != nil {
		return false
	}
	op, ok := state.ops[operationID]
	if !ok || !op.Available {
		return false
	}
	for _, id := range task.OperationIDs {
		if id == operationID {
			for _, role := range op.AllowedRoles {
				if role == task.RoleID {
					return true
				}
			}
		}
	}
	return false
}
func ReworkTarget(fromRoleID, code string) (string, bool) {
	if ready() != nil {
		return "", false
	}
	target, ok := state.routes[fromRoleID+":"+code]
	return target, ok
}
func SchemaForTask(taskType string) (map[string]any, error) {
	if _, err := Task(taskType); err != nil {
		return nil, err
	}
	return cloneMap(state.taskSchemas[taskType]), nil
}
func PayloadSchema(taskType string) (map[string]any, error) {
	s, err := SchemaForTask(taskType)
	if err != nil {
		return nil, err
	}
	return s["properties"].(map[string]any)["payload"].(map[string]any), nil
}
func ToolSchema(operationID string) (map[string]any, error) {
	return SchemaForOperation(operationID, "input")
}
func SchemaForOperation(operationID, direction string) (map[string]any, error) {
	if err := ready(); err != nil {
		return nil, err
	}
	op, ok := state.ops[operationID]
	if !ok || !op.Available {
		return nil, invalid("DRAMA_TOOL_UNAVAILABLE", "operation is not executable in this batch")
	}
	var schema map[string]any
	switch direction {
	case "input":
		schema = op.InputSchema
	case "output":
		schema = op.OutputSchema
	default:
		return nil, invalid("DRAMA_SCHEMA_INVALID", "unknown schema direction")
	}
	inlined, err := inlineSchema(schema, schemaBase+"operation.json", map[string]bool{})
	if err != nil {
		return nil, err
	}
	return inlined.(map[string]any), nil
}
func ValidatePayload(taskType string, raw []byte) error {
	if _, err := Task(taskType); err != nil {
		return err
	}
	var result RoleResult
	if err := StrictDecode(raw, &result); err != nil {
		return err
	}
	if result.TaskType != taskType {
		return invalid("DRAMA_TASK_OUTPUT_MISMATCH", "output task type does not match the admitted task")
	}
	return validate(state.validators[taskType+":payload"], raw, "DRAMA_OUTPUT_INVALID")
}
func ValidateArguments(operationID string, raw []byte) error {
	return validateOperation(operationID, "input", raw)
}
func ValidateResult(operationID string, raw []byte) error {
	return validateOperation(operationID, "output", raw)
}

// ValidateCommon validates a shared object against the exact embedded common
// schema. Reference existence/permissions and cross-field ranges remain domain
// checks, not claims made by JSON Schema.
func ValidateCommon(typeName string, raw []byte) error {
	if err := ready(); err != nil {
		return err
	}
	schema, ok := state.validators["common:"+typeName]
	if !ok {
		return invalid("DRAMA_SCHEMA_INVALID", "unknown common contract")
	}
	return validate(schema, raw, "DRAMA_COMMON_SCHEMA_INVALID")
}
func validateOperation(operationID, direction string, raw []byte) error {
	if err := ready(); err != nil {
		return err
	}
	op, ok := state.ops[operationID]
	if !ok || !op.Available {
		return invalid("DRAMA_TOOL_UNAVAILABLE", "operation is not executable in this batch")
	}
	return validate(state.validators[operationID+":"+direction], raw, "DRAMA_TOOL_SCHEMA_INVALID")
}
func validate(schema *jsonschema.Schema, raw []byte, code string) error {
	value, err := parseJSON(raw)
	if err != nil {
		return err
	}
	if err = schema.Validate(value); err != nil {
		return invalid(code, "value does not match the pinned JSON contract")
	}
	return nil
}
func modeForTask(taskType string) string {
	switch taskType {
	case "episode.draft":
		return "create"
	case "episode.revise":
		return "patch"
	}
	return ""
}

func rewriteRefs(v any, base string) {
	switch x := v.(type) {
	case map[string]any:
		for key, value := range x {
			if key == "$ref" {
				u, _ := url.Parse(base)
				r, _ := url.Parse(value.(string))
				x[key] = u.ResolveReference(r).String()
			} else {
				rewriteRefs(value, base)
			}
		}
	case []any:
		for _, value := range x {
			rewriteRefs(value, base)
		}
	}
}
func inlineSchema(v any, base string, stack map[string]bool) (any, error) {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		if reference, ok := x["$ref"].(string); ok {
			u, err := url.Parse(base)
			if err != nil {
				return nil, err
			}
			r, err := url.Parse(reference)
			if err != nil {
				return nil, err
			}
			absolute := u.ResolveReference(r)
			key := absolute.String()
			if stack[key] {
				return nil, fmt.Errorf("recursive schema cannot be inlined: %s", key)
			}
			fragment := absolute.Fragment
			absolute.Fragment = ""
			doc, ok := state.documents[absolute.String()]
			if !ok {
				return nil, fmt.Errorf("unknown schema %s", absolute.String())
			}
			target, err := pointer(doc, fragment)
			if err != nil {
				return nil, err
			}
			next := make(map[string]bool, len(stack)+1)
			for k, v := range stack {
				next[k] = v
			}
			next[key] = true
			resolved, err := inlineSchema(target, absolute.String(), next)
			if err != nil {
				return nil, err
			}
			switch z := resolved.(type) {
			case map[string]any:
				out = z
			case bool:
				out["allOf"] = []any{z}
			}
		}
		for key, value := range x {
			if key == "$ref" || key == "$id" || key == "$defs" || key == "$schema" {
				continue
			}
			resolved, err := inlineSchema(value, base, stack)
			if err != nil {
				return nil, err
			}
			if _, exists := out[key]; exists {
				out = map[string]any{"allOf": []any{out, map[string]any{key: resolved}}}
			} else {
				out[key] = resolved
			}
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, value := range x {
			resolved, err := inlineSchema(value, base, stack)
			if err != nil {
				return nil, err
			}
			out[i] = resolved
		}
		return out, nil
	default:
		return v, nil
	}
}
func pointer(doc any, fragment string) (any, error) {
	if fragment == "" {
		return doc, nil
	}
	if !strings.HasPrefix(fragment, "/") {
		return nil, fmt.Errorf("unsupported schema fragment")
	}
	value := doc
	for _, part := range strings.Split(strings.TrimPrefix(fragment, "/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		m, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid schema pointer")
		}
		value, ok = m[part]
		if !ok {
			return nil, fmt.Errorf("missing schema pointer %s", part)
		}
	}
	return value, nil
}
