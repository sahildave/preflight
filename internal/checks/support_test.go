package checks

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func supportServer(t *testing.T, pages map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body, ok := pages[r.URL.Path]; ok {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(body))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSupportPageDeployed(t *testing.T) {
	t.Run("site serves /support", func(t *testing.T) {
		srv := supportServer(t, map[string]string{"/support": "<h1>Support</h1>"})
		res, err := SupportPageCheck{}.Run(legalHTTPContext(t, t.TempDir(), srv.URL, srv.Client()))
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if !res.Passed || !strings.Contains(res.Message, "/support (via HTTP)") {
			t.Fatalf("expected pass via /support, got passed=%v %q", res.Passed, res.Message)
		}
	})

	t.Run("site has no support page", func(t *testing.T) {
		srv := supportServer(t, map[string]string{"/": "<h1>Home</h1>"})
		res, _ := SupportPageCheck{}.Run(legalHTTPContext(t, t.TempDir(), srv.URL, srv.Client()))
		if res.Passed || res.Inconclusive || res.Severity != SeverityWarn {
			t.Fatalf("expected a warn miss, got passed=%v inconclusive=%v sev=%s %q", res.Passed, res.Inconclusive, res.Severity, res.Message)
		}
	})

	t.Run("homepage links a help desk elsewhere", func(t *testing.T) {
		srv := supportServer(t, map[string]string{"/": "<h1>Home</h1>"})
		ctx := legalHTTPContext(t, t.TempDir(), srv.URL, srv.Client())
		ctx.PageHTMLProduction = `<footer><a href="mailto:hi@example.com">Email</a><a href="https://desk.example.com/">Contact us</a></footer>`
		res, _ := SupportPageCheck{}.Run(ctx)
		if !res.Passed || !strings.Contains(res.Message, "desk.example.com") {
			t.Fatalf("expected pass via homepage link, got %q", res.Message)
		}
	})

	t.Run("blocked host falls back to source", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
		defer srv.Close()
		root := writeFiles(t, map[string]string{"app/support/page.tsx": "export default function S() { return null }"})
		res, _ := SupportPageCheck{}.Run(legalHTTPContext(t, root, srv.URL, srv.Client()))
		if !res.Passed || !strings.Contains(res.Message, "app/support/page.tsx") {
			t.Fatalf("expected pass from source, got %q", res.Message)
		}
		res, _ = SupportPageCheck{}.Run(legalHTTPContext(t, t.TempDir(), srv.URL, srv.Client()))
		if res.Passed || !res.Inconclusive {
			t.Fatalf("expected inconclusive, got passed=%v inconclusive=%v %q", res.Passed, res.Inconclusive, res.Message)
		}
	})
}
