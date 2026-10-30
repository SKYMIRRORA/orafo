// Command scan-orphan-objects is an ops dry-run scanner for unreferenced object
// keys (DA-02). It never deletes. Wire real listings via flags when available;
// default mode exercises detection against JSON key lists for CI/local checks.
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
	flag.Parse()
	if *indexPath == "" || *storePath == "" {
		fmt.Fprintln(os.Stderr, "usage: scan-orphan-objects -index-keys keys.json -store-keys store.json (dry-run; no deletes)")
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
	_ = enc.Encode(map[string]any{"dryRun": true, "orphanCount": len(cands), "orphans": cands})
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
