package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouter_ServesWebAndMetadataEndpoints(t *testing.T) {
	h, err := newRouter()
	if err != nil {
		t.Fatalf("newRouter failed: %v", err)
	}

	t.Run("GET / returns index.html with security headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "Tour of Privateer") {
			t.Errorf("expected HTML to contain 'Tour of Privateer'")
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("expected X-Content-Type-Options=nosniff, got %q", got)
		}
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("expected X-Frame-Options=DENY, got %q", got)
		}
		if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'self'") {
			t.Errorf("expected CSP header, got %q", got)
		}
	})

	t.Run("GET /api/health returns ok", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("expected Cache-Control=no-store on API, got %q", got)
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if body["status"] != "ok" {
			t.Errorf("expected status=ok, got %q", body["status"])
		}
	})

	t.Run("GET /api/status reports environment metadata", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var status EnvironmentStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if status.Status != "ok" || status.LessonCount != 5 {
			t.Errorf("unexpected status: %+v", status)
		}
		if status.PvtrMode != "live" && status.PvtrMode != "simulated" {
			t.Errorf("unexpected pvtrMode: %q", status.PvtrMode)
		}
	})

	t.Run("GET /api/lessons returns 5 lessons", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/lessons", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var lessons []Lesson
		if err := json.Unmarshal(rec.Body.Bytes(), &lessons); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if len(lessons) != 5 {
			t.Fatalf("expected 5 lessons, got %d", len(lessons))
		}
	})
}

func TestRouter_RunEndpoint(t *testing.T) {
	h, err := newRouter()
	if err != nil {
		t.Fatalf("newRouter failed: %v", err)
	}

	postRaw := func(raw string) (int, []byte) {
		req := httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(raw))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}

	postRun := func(lessonID, code string) (int, RunResponse) {
		body, _ := json.Marshal(RunRequest{LessonID: lessonID, Code: code})
		req := httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out RunResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	t.Run("malformed, empty, trailing, and oversized JSON return proper status codes", func(t *testing.T) {
		if code, _ := postRaw("{bad json"); code != http.StatusBadRequest {
			t.Errorf("expected 400 for bad JSON, got %d", code)
		}
		if code, _ := postRaw(`{"lessonId":"welcome-env","code":"pvtr env"}{"extra":1}`); code != http.StatusBadRequest {
			t.Errorf("expected 400 for trailing JSON, got %d", code)
		}
		if code, _ := postRun("   ", "pvtr env"); code != http.StatusBadRequest {
			t.Errorf("expected 400 for empty lessonId, got %d", code)
		}
		huge := strings.Repeat("a", maxCodeBytes+5000)
		if code, _ := postRun("first-run", huge); code != http.StatusRequestEntityTooLarge {
			t.Errorf("expected 413 for oversized payload, got %d", code)
		}
	})

	t.Run("unknown lesson returns 404", func(t *testing.T) {
		code, _ := postRun("does-not-exist", "")
		if code != http.StatusNotFound {
			t.Errorf("expected 404, got %d", code)
		}
	})

	t.Run("env lesson allowlist and injection defenses", func(t *testing.T) {
		for _, bad := range []string{
			"",
			"rm -rf /",
			"pvtr env; whoami",
			"pvtr env && ls",
			"pvtr env\nwhoami",
			"pvtr install openssf/github-repo",
		} {
			code, res := postRun("welcome-env", bad)
			if code != http.StatusOK || res.Passed {
				t.Errorf("expected %q to be rejected, got code=%d passed=%v", bad, code, res.Passed)
			}
		}

		// Normalized whitespace and newly allowlisted read-only commands
		t.Setenv("PVTR_BIN", "")
		for _, okCmd := range []string{
			"  pvtr   env  ",
			"pvtr version --verbose",
			"pvtr list --installable",
		} {
			code, res := postRun("welcome-env", okCmd)
			if code != http.StatusOK || !res.Passed {
				t.Errorf("expected %q to succeed, got code=%d passed=%v out=%s", okCmd, code, res.Passed, res.Output)
			}
		}
	})

	t.Run("config lesson validates starter, per-target rules, comments, and warnings", func(t *testing.T) {
		lessons := getLessons()
		var starter string
		for _, l := range lessons {
			if l.ID == "first-run" {
				starter = l.StarterCode
			}
		}
		code, res := postRun("first-run", starter)
		if code != http.StatusOK || !res.Passed {
			t.Fatalf("expected starter config to pass, got code=%d out=%s", code, res.Output)
		}
		if !strings.Contains(res.Output, "my-repo -> openssf/github-repo") ||
			!strings.Contains(res.Output, "evaluation_results/my-repo/my-repo.sarif") {
			t.Errorf("expected parsed target name and artifact path in output, got:\n%s", res.Output)
		}

		// Multi-target: second target missing plugin must fail
		multiMissingPlugin := `output: "json" # inline comment
targets:
  repo-a:
    plugin: openssf/github-repo
    policy:
      catalogs: [osps-baseline]
      applicability: [maturity-1]
  repo-b:
    policy:
      catalogs: [osps-baseline]
      applicability: [maturity-1]
`
		_, multiRes := postRun("first-run", multiMissingPlugin)
		if multiRes.Passed || !strings.Contains(multiRes.Output, `target "repo-b": missing 'plugin:'`) {
			t.Errorf("expected missing plugin on repo-b to fail, got passed=%v out:\n%s", multiRes.Passed, multiRes.Output)
		}

		// Empty catalogs list must fail
		emptyCatalogs := `targets:
  my-repo:
    plugin: openssf/github-repo
    policy:
      catalogs: []
      applicability:
        - maturity-1
`
		_, emptyCatRes := postRun("first-run", emptyCatalogs)
		if emptyCatRes.Passed || !strings.Contains(emptyCatRes.Output, "'catalogs'") {
			t.Errorf("expected empty catalogs to fail, got passed=%v out:\n%s", emptyCatRes.Passed, emptyCatRes.Output)
		}

		// Legacy services + nested output warning + invalid structure
		_, bad := postRun("first-run", "services:\n  app:\n    output: xml\n")
		if bad.Passed {
			t.Errorf("expected invalid config without plugin/catalogs to fail")
		}
		if !strings.Contains(bad.Output, "legacy 'services:'") || !strings.Contains(bad.Output, "top-level setting") {
			t.Errorf("expected legacy services and misplaced output warnings, got:\n%s", bad.Output)
		}

		// Inline list + quotes + comments should pass
		inlineValid := `loglevel: debug
output: "gemara" # exported as yaml
targets:
  demo:
    plugin: "openssf/github-repo"
    policy:
      catalogs: ["osps-baseline"]
      applicability: ["maturity-1"]
`
		_, inlineRes := postRun("first-run", inlineValid)
		if !inlineRes.Passed || !strings.Contains(inlineRes.Output, "evaluation_results/demo/demo.yaml") {
			t.Errorf("expected inline valid config to pass with .yaml ext, got passed=%v out:\n%s", inlineRes.Passed, inlineRes.Output)
		}
	})

	t.Run("scaffold-plugin go_embed fails starter and passes fixed code", func(t *testing.T) {
		lessons := getLessons()
		var starter string
		for _, l := range lessons {
			if l.ID == "scaffold-plugin" {
				starter = l.StarterCode
			}
		}
		_, failRes := postRun("scaffold-plugin", starter)
		if failRes.Passed {
			t.Errorf("expected starter backslash path to fail TestCatalogDir")
		}

		fixed := "package lesson\nfunc CatalogDir() string { return \"data/catalogs\" }\n"
		_, passRes := postRun("scaffold-plugin", fixed)
		if !passRes.Passed {
			t.Errorf("expected fixed CatalogDir to pass, got:\n%s", passRes.Output)
		}
	})

	t.Run("write-test-step go_step fails starter and passes solution", func(t *testing.T) {
		lessons := getLessons()
		var starter string
		for _, l := range lessons {
			if l.ID == "write-test-step" {
				starter = l.StarterCode
			}
		}
		_, failRes := postRun("write-test-step", starter)
		if failRes.Passed {
			t.Errorf("expected TODO starter step to fail TestCheckSecurityContacts")
		}

		solution := `package lesson

import "strings"

func CheckSecurityContacts(hasSecurityDoc bool, docText string) (string, string) {
	if !hasSecurityDoc {
		return "Failed", "No SECURITY.md found"
	}
	lower := strings.ToLower(docText)
	if strings.Contains(lower, "@") || strings.Contains(lower, "advisories") {
		return "Passed", "Found security contact info"
	}
	return "Failed", "No contact info found"
}
`
		_, passRes := postRun("write-test-step", solution)
		if !passRes.Passed {
			t.Errorf("expected solution to pass, got:\n%s", passRes.Output)
		}
	})
}

func TestFormatListenURL(t *testing.T) {
	cases := map[string]string{
		":8080":          "http://localhost:8080",
		"0.0.0.0:9000":   "http://localhost:9000",
		"127.0.0.1:8080": "http://127.0.0.1:8080",
		"[::]:8080":      "http://localhost:8080",
		"[::1]:8080":     "http://[::1]:8080",
	}
	for addr, want := range cases {
		if got := formatListenURL(addr); got != want {
			t.Errorf("formatListenURL(%q) = %q, want %q", addr, got, want)
		}
	}
}
