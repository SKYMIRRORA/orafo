package gateway

import "testing"

func TestMethodConfigurationPinsRoutingWithoutCredentials(t *testing.T) {
	g := Gateway{Text: Channel{Endpoint: "https://example.invalid/v1?api-version=1&api_key=secret-one", Model: "model-a", APIKey: "key-one"}}
	_, baseline, err := g.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	g.Text.APIKey = "key-two"
	g.Text.Endpoint = "https://example.invalid/v1?api_key=secret-two&api-version=1"
	_, rotated, err := g.MethodConfiguration("text.generate")
	if err != nil || baseline != rotated {
		t.Fatal("credential rotation changed adapter identity", err)
	}
	for name, mutate := range map[string]func(*Gateway){
		"path":       func(x *Gateway) { x.Text.Endpoint = "https://example.invalid/v2?api-version=1" },
		"model":      func(x *Gateway) { x.Text.Model = "model-b" },
		"protocol":   func(x *Gateway) { x.TextTokenParameter = "max_completion_tokens" },
		"query":      func(x *Gateway) { x.Text.Endpoint = "https://example.invalid/v1?api-version=2" },
		"deployment": func(x *Gateway) { x.Text.Endpoint = "https://example.invalid/v1?api-version=1&deployment=second" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := g
			mutate(&changed)
			_, id, e := changed.MethodConfiguration("text.generate")
			if e != nil || id == baseline {
				t.Fatal("route change not detected", e)
			}
		})
	}
	g.Text.Endpoint = "https://example.invalid/v1?unknown-config=value"
	if _, id, e := g.MethodConfiguration("text.generate"); e == nil || id != "" {
		t.Fatal("unclassified route was admitted")
	}
}
