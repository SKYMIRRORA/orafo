package domain

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf16"
)

var filmFixtureID = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)

func filmInvalid() error {
	return E("invalid_argument", "filmContinuity 连续性结构、引用或状态无效")
}
func filmObject(v any, required, optional []string) (Row, error) {
	raw, e := json.Marshal(v)
	if e != nil || len(raw) == 0 || raw[0] != '{' {
		return nil, filmInvalid()
	}
	var r Row
	if json.Unmarshal(raw, &r) != nil || r == nil {
		return nil, filmInvalid()
	}
	allowed := map[string]bool{}
	for _, k := range required {
		allowed[k] = true
		if r[k] == nil {
			return nil, filmInvalid()
		}
	}
	for _, k := range optional {
		allowed[k] = true
	}
	for k := range r {
		if !allowed[k] {
			return nil, filmInvalid()
		}
	}
	return r, nil
}
func filmText(v any, max int) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != "" && strings.TrimSpace(s) == s && len(utf16.Encode([]rune(s))) <= max
}
func filmStrings(v any, max, limit int) ([]string, error) {
	a, ok := v.([]any)
	if !ok || len(a) > max {
		return nil, filmInvalid()
	}
	result := []string{}
	seen := map[string]bool{}
	for _, v := range a {
		if !filmText(v, limit) {
			return nil, filmInvalid()
		}
		s := v.(string)
		if seen[s] {
			return nil, filmInvalid()
		}
		seen[s] = true
		result = append(result, s)
	}
	return result, nil
}
func filmList(v any, max int) ([]any, error) {
	a, ok := v.([]any)
	if !ok || len(a) > max {
		return nil, filmInvalid()
	}
	return a, nil
}
func filmFields(r Row, limits map[string]int) error {
	for k, max := range limits {
		if !filmText(r[k], max) {
			return filmInvalid()
		}
	}
	return nil
}
func filmFrame(v any) (Row, error) {
	r, e := filmObject(v, []string{"actors", "fixtures"}, nil)
	if e != nil {
		return nil, e
	}
	actors, e := filmList(r["actors"], 4)
	if e != nil {
		return nil, e
	}
	seen := map[string]bool{}
	for _, v := range actors {
		a, e := filmObject(v, []string{"actorId", "position", "pose", "facing"}, []string{"heldFixtureIds"})
		if e != nil {
			return nil, e
		}
		id := String(a, "actorId")
		if !ValidID(id) || seen[id] {
			return nil, filmInvalid()
		}
		seen[id] = true
		if e = filmFields(a, map[string]int{"position": 80, "pose": 100, "facing": 60}); e != nil {
			return nil, e
		}
		if held, ok := a["heldFixtureIds"]; ok {
			ids, e := filmStrings(held, 4, 40)
			if e != nil {
				return nil, e
			}
			for _, id := range ids {
				if !filmFixtureID.MatchString(id) {
					return nil, filmInvalid()
				}
			}
		}
	}
	fixtures, e := filmList(r["fixtures"], 6)
	if e != nil {
		return nil, e
	}
	seen = map[string]bool{}
	for _, v := range fixtures {
		f, e := filmObject(v, []string{"fixtureId", "state"}, nil)
		if e != nil {
			return nil, e
		}
		id := String(f, "fixtureId")
		if !filmFixtureID.MatchString(id) || seen[id] || !filmText(f["state"], 40) {
			return nil, filmInvalid()
		}
		seen[id] = true
	}
	return r, nil
}

// ValidateFilmContinuity is the strict persisted schema. Planner symbolic names
// must be resolved to actual same-branch UUIDs before reaching this boundary.
func ValidateFilmContinuity(entityKind string, value any) error {
	raw := DecodeRow(value)
	kind := String(raw, "kind")
	if map[string]string{"character": "character", "location": "scene", "shot": "shot"}[entityKind] != kind || kind == "" {
		return filmInvalid()
	}
	common := []string{"schemaVersion", "kind", "visualStyle"}
	required := append([]string{}, common...)
	optional := []string{}
	switch kind {
	case "character":
		required = append(required, "identity", "silhouette", "face", "palette", "clothing", "distinctiveFeatures")
	case "scene":
		required = append(required, "layout", "lighting", "landmarks", "fixtures")
	case "shot":
		required = append(required, "sceneId", "startState", "endState", "action", "camera", "screenDirection", "timeJump")
		optional = append(optional, "timeJumpReason")
	}
	r, e := filmObject(value, required, optional)
	if e != nil {
		return e
	}
	if Number(r, "schemaVersion") != 1 || !filmText(r["visualStyle"], 120) {
		return filmInvalid()
	}
	switch kind {
	case "character":
		if e = filmFields(r, map[string]int{"identity": 180, "silhouette": 100, "face": 100, "palette": 80, "clothing": 100}); e != nil {
			return e
		}
		_, e = filmStrings(r["distinctiveFeatures"], 4, 60)
		return e
	case "scene":
		if e = filmFields(r, map[string]int{"layout": 180, "lighting": 100}); e != nil {
			return e
		}
		if _, e = filmStrings(r["landmarks"], 4, 80); e != nil {
			return e
		}
		fixtures, e := filmList(r["fixtures"], 6)
		if e != nil {
			return e
		}
		seen := map[string]bool{}
		controls := map[string]string{}
		for _, v := range fixtures {
			f, e := filmObject(v, []string{"id", "description", "placement", "movable", "initialState", "allowedStates"}, []string{"controlsFixtureId"})
			if e != nil {
				return e
			}
			id := String(f, "id")
			if !filmFixtureID.MatchString(id) || seen[id] {
				return filmInvalid()
			}
			seen[id] = true
			if controlled, present := f["controlsFixtureId"]; present {
				target, ok := controlled.(string)
				if !ok || !filmFixtureID.MatchString(target) || target == id {
					return filmInvalid()
				}
				controls[id] = target
			}
			if _, ok := f["movable"].(bool); !ok {
				return filmInvalid()
			}
			if e = filmFields(f, map[string]int{"description": 100, "placement": 80, "initialState": 40}); e != nil {
				return e
			}
			states, e := filmStrings(f["allowedStates"], 8, 40)
			if e != nil {
				return e
			}
			found := false
			for _, state := range states {
				found = found || state == f["initialState"]
			}
			if !found {
				return filmInvalid()
			}
		}
		for controller, target := range controls {
			if !seen[target] {
				return filmInvalid()
			}
			path := map[string]bool{controller: true}
			for node := target; node != ""; node = controls[node] {
				if path[node] {
					return filmInvalid()
				}
				path[node] = true
			}
		}
	case "shot":
		if !ValidID(String(r, "sceneId")) {
			return filmInvalid()
		}
		start, e := filmFrame(r["startState"])
		if e != nil {
			return e
		}
		end, e := filmFrame(r["endState"])
		if e != nil {
			return e
		}
		actorSet := func(frame Row) map[string]bool {
			out := map[string]bool{}
			for _, v := range frame["actors"].([]any) {
				out[String(DecodeRow(v), "actorId")] = true
			}
			return out
		}
		if !reflect.DeepEqual(actorSet(start), actorSet(end)) {
			return filmInvalid()
		}
		a, e := filmObject(r["action"], []string{"verb", "hand", "phase"}, []string{"actorId", "target"})
		if e != nil {
			return e
		}
		if !filmText(a["verb"], 160) {
			return filmInvalid()
		}
		hand, phase := String(a, "hand"), String(a, "phase")
		if hand != "left" && hand != "right" && hand != "both" && hand != "none" {
			return filmInvalid()
		}
		if phase != "prepare" && phase != "perform" && phase != "complete" && phase != "hold" {
			return filmInvalid()
		}
		if id, ok := a["actorId"]; ok {
			if !ValidID(String(a, "actorId")) || !actorSet(start)[id.(string)] {
				return filmInvalid()
			}
		} else if hand != "none" {
			return filmInvalid()
		}
		if v, ok := a["target"]; ok {
			target, e := filmObject(v, []string{"kind", "id"}, nil)
			if e != nil {
				return e
			}
			switch String(target, "kind") {
			case "actor":
				if !ValidID(String(target, "id")) || !actorSet(start)[String(target, "id")] {
					return filmInvalid()
				}
			case "fixture":
				if !filmFixtureID.MatchString(String(target, "id")) {
					return filmInvalid()
				}
			default:
				return filmInvalid()
			}
		}
		camera, e := filmObject(r["camera"], []string{"framing", "movement"}, nil)
		if e != nil {
			return e
		}
		if e = filmFields(camera, map[string]int{"framing": 80, "movement": 160}); e != nil {
			return e
		}
		if !filmText(r["screenDirection"], 100) {
			return filmInvalid()
		}
		jump, ok := r["timeJump"].(bool)
		if !ok {
			return filmInvalid()
		}
		reason, present := r["timeJumpReason"]
		if jump && (!present || !filmText(reason, 120)) || !jump && present {
			return filmInvalid()
		}
		if phase == "hold" && !reflect.DeepEqual(start, end) {
			return filmInvalid()
		}
	}
	return nil
}

// FilmContinuityEntityReferences lists only actual entity identities. Fixture
// slugs and prose are deliberately excluded from branch/archive ID remapping.
func FilmContinuityEntityReferences(value any) map[string]string {
	r := DecodeRow(value)
	out := map[string]string{}
	if r["kind"] != "shot" {
		return out
	}
	out[String(r, "sceneId")] = "location"
	for _, name := range []string{"startState", "endState"} {
		f := DecodeRow(r[name])
		if actors, ok := f["actors"].([]any); ok {
			for _, v := range actors {
				out[String(DecodeRow(v), "actorId")] = "character"
			}
		}
	}
	a := DecodeRow(r["action"])
	if id := String(a, "actorId"); id != "" {
		out[id] = "character"
	}
	t := DecodeRow(a["target"])
	if t["kind"] == "actor" {
		out[String(t, "id")] = "character"
	}
	return out
}

// ValidateFilmContinuityScene checks deterministic production-state invariants;
// it is never a claim that generated pixels or acting match the design.
func ValidateFilmContinuityScene(shotValue, sceneValue any) error {
	if e := ValidateFilmContinuity("shot", shotValue); e != nil {
		return e
	}
	if e := ValidateFilmContinuity("location", sceneValue); e != nil {
		return e
	}
	shot, scene := DecodeRow(shotValue), DecodeRow(sceneValue)
	if shot["visualStyle"] != scene["visualStyle"] {
		return filmInvalid()
	}
	fixtures := map[string]Row{}
	for _, v := range scene["fixtures"].([]any) {
		f := DecodeRow(v)
		fixtures[String(f, "id")] = f
	}
	states := []map[string]string{}
	for _, name := range []string{"startState", "endState"} {
		frame := DecodeRow(shot[name])
		actual := map[string]string{}
		for _, v := range frame["fixtures"].([]any) {
			f := DecodeRow(v)
			id, state := String(f, "fixtureId"), String(f, "state")
			definition, ok := fixtures[id]
			if !ok {
				return filmInvalid()
			}
			allowed := false
			for _, v := range definition["allowedStates"].([]any) {
				allowed = allowed || v == state
			}
			if !allowed {
				return filmInvalid()
			}
			actual[id] = state
		}
		if len(actual) != len(fixtures) {
			return filmInvalid()
		}
		states = append(states, actual)
		for _, v := range frame["actors"].([]any) {
			a := DecodeRow(v)
			if held, ok := a["heldFixtureIds"].([]any); ok {
				for _, v := range held {
					if fixtures[v.(string)]["movable"] != true {
						return filmInvalid()
					}
				}
			}
		}
	}
	action := DecodeRow(shot["action"])
	target := DecodeRow(action["target"])
	if target["kind"] == "fixture" {
		if fixtures[String(target, "id")] == nil {
			return filmInvalid()
		}
	}
	if !reflect.DeepEqual(states[0], states[1]) {
		if String(action, "actorId") == "" || target["kind"] == nil || (action["phase"] != "perform" && action["phase"] != "complete") {
			return filmInvalid()
		}
		if shot["timeJump"] != true {
			for changed, from := range states[0] {
				if states[1][changed] == from {
					continue
				}
				hasController, targetMatches := false, false
				for controller, fixture := range fixtures {
					if String(fixture, "controlsFixtureId") == changed {
						hasController = true
						targetMatches = targetMatches || target["kind"] == "fixture" && String(target, "id") == controller
					}
				}
				if hasController && !targetMatches {
					return filmInvalid()
				}
			}
		}
	}
	return nil
}

func RemapFilmContinuity(value any, ids map[string]string) Row {
	raw, _ := json.Marshal(value)
	var r Row
	_ = json.Unmarshal(raw, &r)
	if r["kind"] != "shot" {
		return r
	}
	remap := func(row Row, key string) {
		if id := ids[String(row, key)]; id != "" {
			row[key] = id
		}
	}
	remap(r, "sceneId")
	for _, name := range []string{"startState", "endState"} {
		frame := filmMutableRow(r[name])
		if actors, ok := frame["actors"].([]any); ok {
			for _, v := range actors {
				remap(filmMutableRow(v), "actorId")
			}
		}
	}
	action := filmMutableRow(r["action"])
	remap(action, "actorId")
	target := filmMutableRow(action["target"])
	if target["kind"] == "actor" {
		remap(target, "id")
	}
	return r
}

func filmMutableRow(v any) Row {
	switch r := v.(type) {
	case Row:
		return r
	case map[string]any:
		return Row(r)
	}
	return Row{}
}
