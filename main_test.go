package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouter_ServesWebAndLessons(t *testing.T) {
	h, err := newRouter()
	if err != nil {
		t.Fatalf("newRouter failed: %v", err)
	}

	t.Run("GET / returns index.html", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "Tour of Privateer") {
			t.Errorf("expected HTML to contain 'Tour of Privateer'")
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

	postRun := func(lessonID, code string) (int, RunResponse) {
		body, _ := json.Marshal(RunRequest{LessonID: lessonID, Code: code})
		req := httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out RunResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	t.Run("unknown lesson returns 404", func(t *testing.T) {
		code, _ := postRun("does-not-exist", "")
		if code != http.StatusNotFound {
			t.Errorf("expected 404, got %d", code)
		}
	})

	t.Run("env lesson rejects non-allowlisted command", func(t *testing.T) {
		code, res := postRun("welcome-env", "rm -rf /")
		if code != http.StatusOK || res.Passed {
			t.Errorf("expected non-allowlisted command to be rejected, got code=%d passed=%v", code, res.Passed)
		}
	})

	t.Run("config lesson validates starter and catches errors", func(t *testing.T) {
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

		_, bad := postRun("first-run", "services:\n  app:\n    output: xml\n")
		if bad.Passed {
			t.Errorf("expected invalid config without plugin/catalogs to fail")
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
