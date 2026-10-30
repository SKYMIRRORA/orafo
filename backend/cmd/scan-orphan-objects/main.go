// Command scan-orphan-objects is an ops dry-run scanner for unreferenced object
// keys (DA-02). It never deletes. Wire real listings via flags when available;
// default mode exercises detection against JSON key lists for CI/local checks.
//
// Exit codes:
//   0 — ran successfully and found no orphans
//   1 — I/O or JSON parse failure
//   2 — usage / invalid flags
//   3 — dry-run completed and reported one or more orphans (unless -fail-on-orphan=false)
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"orafo/internal/objectstore/orphans"
)

func main() {
	indexPath := flag.String("index-keys", "", "JSON array of index object keys")
	storePath := flag.String("store-keys", "", "JSON array of store object keys")
	dryRun := flag.Bool("dry-run", true, "dry-run only; deletes are not implemented and must stay true")
	failOnOrphan := flag.Bool("fail-on-orphan", true, "exit 3 when orphans are found (CI-friendly)")
	flag.Parse()
	if !*dryRun {
		fmt.Fprintln(os.Stderr, "scan-orphan-objects refuses -dry-run=false: deletes are not implemented (DA-02)")
		os.Exit(2)
	}
	if *indexPath == "" || *storePath == "" {
		fmt.Fprintln(os.Stderr, "usage: scan-orphan-objects -index-keys keys.json -store-keys store.json [-fail-on-orphan=true] (dry-run; no deletes)")
		os.Exit(2)
	}
	indexKeys, err := readKeys(*indexPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	storeKeys, err := readKeys(*storePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cands := orphans.Detect(indexKeys, storeKeys)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]any{
		"dryRun":      true,
		"orphanCount": len(cands),
		"orphans":     cands,
	})
	if len(cands) > 0 && *failOnOrphan {
		os.Exit(3)
	}
}

func readKeys(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var keys []string
	if err := json.Unmarshal(b, &keys); err != nil {
		return nil, err
	}
	return keys, nil
}
