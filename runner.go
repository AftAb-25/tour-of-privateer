package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	maxCodeBytes = 16 * 1024
	goTestWait   = 15 * time.Second
)

// RunRequest is the payload sent to /api/run.
type RunRequest struct {
	LessonID string `json:"lessonId"`
	Code     string `json:"code"`
}

// RunResponse is returned by /api/run.
type RunResponse struct {
	Passed   bool   `json:"passed"`
	Output   string `json:"output"`
	ModeUsed string `json:"modeUsed"`
}

func runLesson(ctx context.Context, lesson Lesson, code string) RunResponse {
	if len(code) > maxCodeBytes {
		return RunResponse{
			Passed:   false,
			Output:   fmt.Sprintf("input exceeds maximum size (%d bytes)", maxCodeBytes),
			ModeUsed: lesson.RunnerMode,
		}
	}

	switch lesson.RunnerMode {
	case "env":
		return runEnvLesson(ctx, code)
	case "config":
		return validateConfigLesson(code)
	case "go_embed":
		return runGoTestLesson(ctx, code, embedLessonTest)
	case "go_step":
		return runGoTestLesson(ctx, code, stepLessonTest)
	default:
		return RunResponse{
			Passed:   false,
			Output:   fmt.Sprintf("unknown runner mode %q", lesson.RunnerMode),
			ModeUsed: lesson.RunnerMode,
		}
	}
}

// runEnvLesson runs only allowlisted read-only pvtr subcommands when pvtr is available.
func runEnvLesson(ctx context.Context, code string) RunResponse {
	cmdLine := strings.TrimSpace(code)
	var args []string
	switch cmdLine {
	case "pvtr env":
		args = []string{"env"}
	case "pvtr version", "pvtr version --verbose":
		args = strings.Fields(cmdLine)[1:]
	case "pvtr list", "pvtr list --installed":
		args = strings.Fields(cmdLine)[1:]
	default:
		return RunResponse{
			Passed:   false,
			ModeUsed: "env",
			Output:   "Allowed read-only commands in this sandbox:\n  - pvtr env\n  - pvtr version\n  - pvtr version --verbose\n  - pvtr list\n  - pvtr list --installed",
		}
	}

	bin := resolvePvtrBinary()
	if bin == "" {
		return RunResponse{
			Passed:   true,
			ModeUsed: "env (simulated)",
			Output: fmt.Sprintf("Note: `pvtr` was not found on PATH (set PVTR_BIN=/path/to/pvtr to run live).\n\nSimulated output for `%s`:\n%s",
				cmdLine, simulatedEnvOutput(args)),
		}
	}

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return RunResponse{
			Passed:   false,
			ModeUsed: "env (live)",
			Output:   fmt.Sprintf("$ %s\n%s\nerror: %v", cmdLine, strings.TrimSpace(string(out)), err),
		}
	}
	return RunResponse{
		Passed:   true,
		ModeUsed: "env (live)",
		Output:   fmt.Sprintf("$ %s\n%s", cmdLine, strings.TrimSpace(string(out))),
	}
}

func resolvePvtrBinary() string {
	if p := strings.TrimSpace(os.Getenv("PVTR_BIN")); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("pvtr"); err == nil {
		return p
	}
	return ""
}

func simulatedEnvOutput(args []string) string {
	if len(args) > 0 && args[0] == "list" {
		return "| Plugin | Version | Installed | In Current Config |\n| openssf/github-repo | 0.33.2 | true | false |"
	}
	if len(args) > 0 && args[0] == "version" {
		return "v0.24.3"
	}
	return "Binary:      ~/.privateer/bin/pvtr\nConfig:      none\nPlugins Dir: ~/.privateer/bin\nPlugins:     none\nVersion:     v0.24.3"
}

var allowedOutputs = []string{"yaml", "json", "sarif", "gemara"}

// validateConfigLesson performs structural checks matching privateer-sdk's NewConfig rules.
func validateConfigLesson(src string) RunResponse {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var (
		hasTargets   bool
		hasServices  bool
		hasPlugin    bool
		hasCatalogs  bool
		hasApp       bool
		outputFormat = "yaml"
		warnings     []string
		errors       []string
	)

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !strings.HasPrefix(raw, " ") && !strings.HasPrefix(raw, "\t") {
			switch {
			case strings.HasPrefix(trimmed, "targets:"):
				hasTargets = true
			case strings.HasPrefix(trimmed, "services:"):
				hasServices = true
			case strings.HasPrefix(trimmed, "output:"):
				val := strings.TrimSpace(strings.TrimPrefix(trimmed, "output:"))
				if val != "" {
					outputFormat = strings.ToLower(val)
				}
			}
		}
		if strings.HasPrefix(trimmed, "plugin:") {
			if strings.TrimSpace(strings.TrimPrefix(trimmed, "plugin:")) != "" {
				hasPlugin = true
			}
		}
		if strings.HasPrefix(trimmed, "catalogs:") {
			hasCatalogs = true
		}
		if strings.HasPrefix(trimmed, "applicability:") {
			hasApp = true
		}
	}

	if hasServices && !hasTargets {
		warnings = append(warnings, "uses legacy 'services:' key; prefer 'targets:' for new configs")
	}
	if !hasTargets && !hasServices {
		errors = append(errors, "missing top-level 'targets:' block (pvtr run will exit with code 5 NoTests)")
	}
	if !hasPlugin {
		errors = append(errors, "missing 'plugin:' field under target (pvtr run will exit with code 4 BadUsage)")
	}
	if !hasCatalogs || !hasApp {
		errors = append(errors, "policy must include both 'catalogs:' and 'applicability:'")
	}
	if !slices.Contains(allowedOutputs, outputFormat) {
		errors = append(errors, fmt.Sprintf("invalid output %q (allowed: yaml, json, sarif, gemara)", outputFormat))
	}

	var b strings.Builder
	if len(errors) > 0 {
		b.WriteString("Config validation failed:\n")
		for _, e := range errors {
			fmt.Fprintf(&b, "  [ERROR] %s\n", e)
		}
		for _, w := range warnings {
			fmt.Fprintf(&b, "  [WARN]  %s\n", w)
		}
		return RunResponse{Passed: false, ModeUsed: "config", Output: strings.TrimSpace(b.String())}
	}

	b.WriteString("Config validation passed!\n")
	for _, w := range warnings {
		fmt.Fprintf(&b, "  [WARN]  %s\n", w)
	}
	fmt.Fprintf(&b, "  Output format : %s\n", outputFormat)
	fmt.Fprintf(&b, "  Target policy : catalogs + applicability configured\n")
	b.WriteString("  Expected command: pvtr run -c config.yml -l info\n")
	b.WriteString("  Result artifact : evaluation_results/<target>/<target>." + outputExt(outputFormat))
	return RunResponse{Passed: true, ModeUsed: "config", Output: b.String()}
}

func outputExt(format string) string {
	if format == "gemara" {
		return "yaml"
	}
	return format
}

func runGoTestLesson(ctx context.Context, userCode, testSrc string) RunResponse {
	tmpDir, err := os.MkdirTemp("", "tour-pvtr-*")
	if err != nil {
		return RunResponse{Passed: false, ModeUsed: "go test", Output: fmt.Sprintf("creating temp workspace: %v", err)}
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	files := map[string]string{
		"go.mod":         "module tourlesson\n\ngo 1.25\n",
		"lesson.go":      userCode,
		"lesson_test.go": testSrc,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(tmpDir, name), []byte(content), 0o600); err != nil {
			return RunResponse{Passed: false, ModeUsed: "go test", Output: fmt.Sprintf("writing %s: %v", name, err)}
		}
	}

	runCtx, cancel := context.WithTimeout(ctx, goTestWait)
	defer cancel()

	cmd := exec.CommandContext(runCtx, "go", "test", "-v", ".")
	cmd.Dir = tmpDir
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	if err != nil {
		return RunResponse{
			Passed:   false,
			ModeUsed: "go test",
			Output:   trimmed,
		}
	}
	return RunResponse{
		Passed:   true,
		ModeUsed: "go test",
		Output:   trimmed,
	}
}

const embedLessonTest = `package lesson

import (
	"io/fs"
	"testing"
)

func TestCatalogDir(t *testing.T) {
	got := CatalogDir()
	if got != "data/catalogs" {
		t.Fatalf("CatalogDir() = %q, want %q (io/fs requires forward slashes on all platforms)", got, "data/catalogs")
	}
	if !fs.ValidPath(got) {
		t.Fatalf("fs.ValidPath(%q) = false", got)
	}
}
`

const stepLessonTest = `package lesson

import "testing"

func TestCheckSecurityContacts(t *testing.T) {
	tests := []struct {
		name   string
		hasDoc bool
		text   string
		want   string
	}{
		{"missing SECURITY.md", false, "", "Failed"},
		{"has security email", true, "Report bugs to security@example.com", "Passed"},
		{"has advisories link", true, "Use GitHub Security Advisories", "Passed"},
		{"doc lacks contact info", true, "Please be safe.", "Failed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, msg := CheckSecurityContacts(tc.hasDoc, tc.text)
			if got != tc.want {
				t.Fatalf("got result %q (%s), want %q", got, msg, tc.want)
			}
			if msg == "" {
				t.Fatal("expected non-empty diagnostic message")
			}
		})
	}
}
`
