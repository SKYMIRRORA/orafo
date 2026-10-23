// Command cli-routes inspects assembled routers without executing handlers.
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
	"orafo/internal/harness"
	"orafo/internal/httpapi"
)

type route struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

func main() {
	routes := []route{}
	collect := func(prefix string) chi.WalkFunc {
		return func(method, path string, handler http.Handler, middlewares ...func(http.Handler) http.Handler) error {
			if strings.HasPrefix(path, "/api/v1/") && path != "/api/v1/runtime/*" || prefix != "" {
				routes = append(routes, route{method, prefix + path})
			}
			return nil
		}
	}
	if err := chi.Walk(httpapi.New(nil, nil).Router, collect("")); err != nil {
		panic(err)
	}
	runtime := (&harness.Service{}).Handler().(chi.Routes)
	if err := chi.Walk(runtime, collect("/api/v1/runtime")); err != nil {
		panic(err)
	}
	sort.Slice(routes, func(i, j int) bool {
		return routes[i].Method+routes[i].Path < routes[j].Method+routes[j].Path
	})
	if err := json.NewEncoder(os.Stdout).Encode(routes); err != nil {
		panic(err)
	}
}
