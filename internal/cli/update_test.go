package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/FelipeSrutkoske/PortHavn/internal/updater"
)

func TestUpdateFallbackOnlyForMissingOfficialRelease(t *testing.T) {
	t.Setenv("PORTHAVN_REPO", "")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOMODCACHE", t.TempDir())
	for _, tc := range []struct {
		name     string
		status   int
		flags    []string
		fallback bool
	}{
		{"official", 404, nil, true},
		{"fork", 404, []string{"--repo", "example/fork"}, false},
		{"pinned", 404, []string{"--version", "v0.1.0"}, false},
		{"server error", 503, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tc.status) }))
			defer srv.Close()
			cmd := updateCommand(func(repo string) *updater.Client {
				c := updater.NewClient(repo)
				c.APIBase = srv.URL
				return c
			})
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			cmd.SetArgs(append([]string{"--check"}, tc.flags...))
			err := cmd.Execute()
			if err == nil || strings.Contains(out.String(), "módulo Go oficial") != tc.fallback {
				t.Fatalf("fallback: %v %q", err, out.String())
			}
		})
	}
}
