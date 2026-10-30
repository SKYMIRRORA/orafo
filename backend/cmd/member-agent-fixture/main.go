// member-agent-fixture exports the real default DTO for isolated browser tests.
// Command member-agent-fixture is NON-PRODUCTION / fixture-only (CMD-02). See docs/ops/cmd-fixture-non-production.md.
package main

import (
	"encoding/json"
	"os"

	"orafo/internal/creativeteam"
)

func main() {
	if err := json.NewEncoder(os.Stdout).Encode(creativeteam.Catalog()); err != nil {
		panic(err)
	}
}
