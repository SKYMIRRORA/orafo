// member-agent-fixture exports the real default DTO for isolated browser tests.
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
