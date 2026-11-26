package container

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/docker/docker/client"
)

func TestEnsureReleaseImage(t *testing.T) {
	for _, tc := range []struct {
		name                string
		inspect             int
		stream              string
		wantPull, wantError bool
	}{
		{"already cached", 200, "", false, false},
		{"cold pull completes", 404, "{\"status\":\"Pull complete\"}", true, false},
		{"registry fails midstream", 404, "{\"status\":\"Pulling\"}\n{\"error\":\"denied\"}", true, true},
		{"daemon unavailable", 500, "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pulled := make(chan struct{}, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/json"):
					w.WriteHeader(tc.inspect)
					fmt.Fprint(w, `{"message":"inspect"}`)
				case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/images/create"):
					pulled <- struct{}{}
					fmt.Fprint(w, tc.stream)
				default:
					t.Errorf("unexpected Docker request: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			cli, err := client.NewClientWithOpts(client.WithHost(server.URL), client.WithVersion("1.48"), client.WithHTTPClient(server.Client()))
			if err != nil {
				t.Fatal(err)
			}
			defer cli.Close()
			err = EnsureImage(context.Background(), cli, "ghcr.io/example/website@sha256:"+strings.Repeat("1", 64))
			if (err != nil) != tc.wantError || (len(pulled) > 0) != tc.wantPull {
				t.Fatalf("pulls=%d error=%v", len(pulled), err)
			}
		})
	}
}
