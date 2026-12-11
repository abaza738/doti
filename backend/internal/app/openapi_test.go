package app

import (
	"regexp"
	"strings"
	"testing"

	"workledger"
	"workledger/internal/config"
)

// TestOpenAPICoversRoutes keeps openapi.yaml in step with the handlers:
// every route must be documented with its method.
func TestOpenAPICoversRoutes(t *testing.T) {
	a := &App{cfg: &config.Config{Env: "test"}}
	a.Handler()
	if len(a.routes) < 50 {
		t.Fatalf("only %d routes registered", len(a.routes))
	}
	spec := string(workledger.OpenAPI)
	for _, r := range a.routes {
		method, path, _ := strings.Cut(r, " ")
		start := strings.Index(spec, "\n  "+path+":\n")
		if start < 0 {
			t.Errorf("openapi.yaml is missing path %s", path)
			continue
		}
		block := spec[start+1:]
		if next := regexp.MustCompile(`\n  /`).FindStringIndex(block[1:]); next != nil {
			block = block[:next[0]+1]
		}
		if !strings.Contains(block, "\n    "+strings.ToLower(method)+":") {
			t.Errorf("openapi.yaml is missing %s %s", method, path)
		}
	}
}
