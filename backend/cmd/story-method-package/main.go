// story-method-package checks declarative resources; it never installs or runs them.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"orafo/skills"
	"os"
)

func main() {
	directory := flag.String("dir", "", "optional package directory to verify against the compiled trust anchor")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected argument")
		os.Exit(2)
	}
	var value skills.ValidatedPackage
	var e error
	if *directory == "" {
		// Default to the product current pointer (D-X5), not the legacy 0.1.0 anchor.
		value, e = skills.CurrentStoryShort()
	} else {
		value, e = skills.ValidateStoryShort(os.DirFS(*directory))
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	if e = json.NewEncoder(os.Stdout).Encode(value); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
