// Package orphans detects object-store keys that are not referenced by an
// index snapshot (DA-02). It never deletes objects.
package orphans

import "sort"

// Candidate is a store key present in the object listing but absent from the index.
type Candidate struct {
	Key string `json:"key"`
}

// Detect returns sorted orphan keys. indexKeys and storeKeys may be unsorted and
// may contain duplicates; empty strings are ignored.
func Detect(indexKeys, storeKeys []string) []Candidate {
	indexed := map[string]struct{}{}
	for _, k := range indexKeys {
		if k == "" {
			continue
		}
		indexed[k] = struct{}{}
	}
	seen := map[string]struct{}{}
	out := []Candidate{}
	for _, k := range storeKeys {
		if k == "" {
			continue
		}
		if _, ok := indexed[k]; ok {
			continue
		}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, Candidate{Key: k})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
