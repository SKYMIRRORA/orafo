package main

import (
	"encoding/json"
	"log"
	"orafo/internal/httpapi"
	"os"
)

func main() {
	b, e := json.MarshalIndent(httpapi.OpenAPI(), "", "  ")
	if e != nil {
		log.Fatal(e)
	}
	if e = os.WriteFile("openapi.json", append(b, '\n'), 0644); e != nil {
		log.Fatal(e)
	}
}
