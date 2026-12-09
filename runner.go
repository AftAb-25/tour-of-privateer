package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	maxCodeBytes       = 16 * 1024
	goTestWait         = 15 * time.Second
	pvtrCommandWait    = 10 * time.Second
	maxConcurrentTests = 4
)

var goTestSem = make(chan struct{}, maxConcurrentTests)

// RunRequest is the payload sent to /api/run.
type RunRequest struct {
	LessonID string `json:"lessonId"`
	Code     string `json:"code"`
}

// RunResponse is returned by /api/run.
type RunResponse struct {
	Passed     bool   `json:"passed"`
	Output     string `json:"output"`
	ModeUsed   string `json:"modeUsed"`
	DurationMs int64  `json:"durationMs"`
}

// EnvironmentStatus describes runtime tool availability for the UI.
type EnvironmentStatus struct {
	Status      string `json:"status"`
	PvtrMode    string `json:"pvtrMode"` // "live" or "simulated"
	GoAvailable bool   `json:"goAvailable"`
	LessonCount int    `json:"lessonCount"`
}

func getEnvironmentStatus(lessonCount int) EnvironmentStatus {
	pvtrMode := "simulated"
	if resolvePvtrBinary() != "" {
		pvtrMode = "live"
	}
	_, goErr := exec.LookPath("go")
	return EnvironmentStatus{
		Status:      "ok",
		PvtrMode:    pvtrMode,
		GoAvailable: goErr == nil,
		LessonCount: lessonCount,
	}
}

func runLesson(ctx context.Context, lesson Lesson, code string) RunResponse {
	start := time.Now()
	if len(code) > maxCodeBytes {
		return RunResponse{
			Passed:     false,
			Output:     fmt.Sprintf("input exceeds maximum size (%d bytes)", maxCodeBytes),
			ModeUsed:   lesson.RunnerMode,
			DurationMs: time.Since(start).Milliseconds(),
		}
	}

	var res RunResponse
	switch lesson.RunnerMode {
	case "env":
		res = runEnvLesson(ctx, code)
	case "config":
		res = validateConfigLesson(code)
	case "go_embed":
		res = runGoTestLesson(ctx, code, embedLessonTest)
	case "go_step":
		res = runGoTestLesson(ctx, code, stepLessonTest)
	default:
		res = RunResponse{
			Passed:   false,
			Output:   fmt.Sprintf("unknown runner mode %q", lesson.RunnerMode),
			ModeUsed: lesson.RunnerMode,
		}
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

// runEnvLesson runs only allowlisted read-only pvtr subcommands when pvtr is available.
func runEnvLesson(ctx context.Context, code string) RunResponse {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" || strings.ContainsAny(trimmed, ";|&`$\n\r<>") {
		return rejectedEnvResponse()
	}

	normalized := strings.Join(strings.Fields(trimmed), " ")
	var args []string
	switch normalized {
	case "pvtr env":
		args = []string{"env"}
	case "pvtr version":
		args = []string{"version"}
	case "pvtr version --verbose":
		args = []string{"version", "--verbose"}
	case "pvtr list":
		args = []string{"list"}
	case "pvtr list --installed":
		args = []string{"list", "--installed"}
	case "pvtr list --installable":
		args = []string{"list", "--installable"}
	default:
		return rejectedEnvResponse()
	}

	bin := resolvePvtrBinary()
	if bin == "" {
		return RunResponse{
			Passed:   true,
			ModeUsed: "env (simulated)",
			Output: fmt.Sprintf("Note: `pvtr` was not found on PATH (set PVTR_BIN=/path/to/pvtr to run live).\n\nSimulated output for `%s`:\n%s",
				normalized, simulatedEnvOutput(args)),
		}
	}

	runCtx, cancel := context.WithTimeout(ctx, pvtrCommandWait)
	defer cancel()

	cmd := exec.CommandContext(runCtx, bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return RunResponse{
				Passed:   false,
				ModeUsed: "env (live)",
				Output:   fmt.Sprintf("$ %s\nerror: command timed out after %s", normalized, pvtrCommandWait),
			}
		}
		return RunResponse{
			Passed:   false,
			ModeUsed: "env (live)",
			Output:   fmt.Sprintf("$ %s\n%s\nerror: %v", normalized, strings.TrimSpace(string(out)), err),
		}
	}
	return RunResponse{
		Passed:   true,
		ModeUsed: "env (live)",
		Output:   fmt.Sprintf("$ %s\n%s", normalized, strings.TrimSpace(string(out))),
	}
}

func rejectedEnvResponse() RunResponse {
	return RunResponse{
		Passed:   false,
		ModeUsed: "env",
		Output: "Allowed read-only commands in this sandbox:\n" +
			"  - pvtr env\n" +
			"  - pvtr version\n" +
			"  - pvtr version --verbose\n" +
			"  - pvtr list\n" +
			"  - pvtr list --installed\n" +
			"  - pvtr list --installable",
	}
}

func resolvePvtrBinary() string {
	if p := strings.TrimSpace(os.Getenv("PVTR_BIN")); p != "" {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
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
		if len(args) > 1 && args[1] == "--installable" {
			return "| Plugin | Latest Version | Registry |\n" +
				"| openssf/github-repo | 0.33.2 | grc.store |\n" +
				"| openssf/github-org | 0.14.0 | grc.store |"
		}
		return "| Plugin | Version | Installed | In Current Config |\n| openssf/github-repo | 0.33.2 | true | false |"
	}
	if len(args) > 0 && args[0] == "version" {
		if len(args) > 1 && args[1] == "--verbose" {
			return "pvtr version v0.24.3\n  commit:     a1b2c3d\n  built-with: go1.25\n  platform:   simulated/local"
		}
		return "v0.24.3"
	}
	return "Binary:      ~/.privateer/bin/pvtr\nConfig:      none\nPlugins Dir: ~/.privateer/bin\nPlugins:     none\nVersion:     v0.24.3"
}

var (
	allowedOutputs   = []string{"yaml", "json", "sarif", "gemara"}
	allowedLogLevels = []string{"trace", "debug", "info", "warn", "warning", "error", "fatal", "off"}
)

type parsedTarget struct {
	name          string
	plugin        string
	hasPolicy     bool
	catalogs      []string
	applicability []string
	varCount      int
}

// validateConfigLesson performs structural per-target checks matching privateer-sdk's NewConfig rules.
func validateConfigLesson(src string) RunResponse {
	if strings.TrimSpace(src) == "" {
		return RunResponse{
			Passed:   false,
			ModeUsed: "config",
			Output:   "Config validation failed:\n  [ERROR] config.yml is empty; define a top-level 'targets:' block",
		}
	}

	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var (
		hasTargets   bool
		hasServices  bool
		outputFormat = "yaml"
		logLevel     = "info"
		warnings     []string
		errs         []string
		targets      []*parsedTarget
		hasTabs      bool

		inTargetsSection bool
		targetsIndent    = -1
		curTarget        *parsedTarget
		targetIndent     = -1
		curSubSection    string // "policy", "vars", ""
		subIndent        = -1
		curListField     string // "catalogs", "applicability", ""
		listIndent       = -1
	)

	for lineNum, raw := range lines {
		if strings.Contains(raw, "\t") {
			hasTabs = true
		}
		cleaned := stripYAMLComment(raw)
		trimmed := strings.TrimSpace(cleaned)
		if trimmed == "" {
			continue
		}

		indent := countLeadingSpaces(cleaned)

		// Top-level keys (indent == 0)
		if indent == 0 {
			inTargetsSection = false
			curTarget = nil
			curSubSection = ""
			curListField = ""

			key, val, ok := splitYAMLKeyValue(trimmed)
			if !ok {
				errs = append(errs, fmt.Sprintf("line %d: expected 'key: value' syntax, got %q", lineNum+1, trimmed))
				continue
			}

			switch key {
			case "targets":
				hasTargets = true
				inTargetsSection = true
				targetsIndent = 0
			case "services":
				hasServices = true
				inTargetsSection = true
				targetsIndent = 0
			case "output":
				v := unquoteYAML(val)
				if v != "" {
					outputFormat = strings.ToLower(v)
				}
			case "loglevel":
				v := strings.ToLower(unquoteYAML(val))
				if v != "" {
					logLevel = v
					if !slices.Contains(allowedLogLevels, v) {
						warnings = append(warnings, fmt.Sprintf("unrecognized loglevel %q (common values: trace, debug, info, warn, error)", v))
					}
				}
			}
			continue
		}

		if !inTargetsSection || indent <= targetsIndent {
			continue
		}

		// Close deeper sections when indentation backs out
		if curListField != "" && indent <= listIndent && !strings.HasPrefix(trimmed, "-") {
			curListField = ""
		}
		if curSubSection != "" && indent <= subIndent {
			curSubSection = ""
			curListField = ""
		}

		// New target entry directly inside targets:/services:
		if curTarget == nil || indent <= targetIndent {
			key, _, ok := splitYAMLKeyValue(trimmed)
			if !ok {
				errs = append(errs, fmt.Sprintf("line %d: expected target name followed by ':'", lineNum+1))
				continue
			}
			curTarget = &parsedTarget{name: key}
			targets = append(targets, curTarget)
			targetIndent = indent
			curSubSection = ""
			curListField = ""
			continue
		}

		// Handle YAML sequence items ("- value") under policy.catalogs / policy.applicability
		if strings.HasPrefix(trimmed, "-") {
			item := unquoteYAML(strings.TrimSpace(strings.TrimPrefix(trimmed, "-")))
			if item != "" && curTarget != nil {
				switch curListField {
				case "catalogs":
					curTarget.catalogs = append(curTarget.catalogs, item)
				case "applicability":
					curTarget.applicability = append(curTarget.applicability, item)
				}
			}
			continue
		}

		key, val, ok := splitYAMLKeyValue(trimmed)
		if !ok {
			continue
		}

		// Keys inside policy:
		if curSubSection == "policy" && indent > subIndent {
			switch key {
			case "catalogs":
				curListField = "catalogs"
				listIndent = indent
				if inline := parseInlineYAMLList(val); len(inline) > 0 {
					curTarget.catalogs = append(curTarget.catalogs, inline...)
					curListField = ""
				}
			case "applicability":
				curListField = "applicability"
				listIndent = indent
				if inline := parseInlineYAMLList(val); len(inline) > 0 {
					curTarget.applicability = append(curTarget.applicability, inline...)
					curListField = ""
				}
			}
			continue
		}

		// Keys inside vars:
		if curSubSection == "vars" && indent > subIndent {
			curTarget.varCount++
			continue
		}

		// Direct properties of a target
		switch key {
		case "plugin":
			curTarget.plugin = unquoteYAML(val)
		case "policy":
			curTarget.hasPolicy = true
			curSubSection = "policy"
			subIndent = indent
			curListField = ""
		case "vars":
			curSubSection = "vars"
			subIndent = indent
			curListField = ""
		case "output":
			warnings = append(warnings, fmt.Sprintf("target %q: 'output:' is a top-level setting, not per-target", curTarget.name))
		}
	}

	if hasTabs {
		warnings = append(warnings, "YAML forbids tab characters for indentation; use spaces instead")
	}
	if hasServices && !hasTargets {
		warnings = append(warnings, "uses legacy 'services:' key; prefer 'targets:' for new configs")
	}
	if !hasTargets && !hasServices {
		errs = append(errs, "missing top-level 'targets:' block (pvtr run will exit with code 5 NoTests)")
	} else if len(targets) == 0 {
		errs = append(errs, "no targets defined under 'targets:' (pvtr run will exit with code 5 NoTests)")
	}

	for _, t := range targets {
		if t.plugin == "" {
			errs = append(errs, fmt.Sprintf("target %q: missing 'plugin:' field (pvtr run will exit with code 4 BadUsage)", t.name))
		}
		if len(t.catalogs) == 0 || len(t.applicability) == 0 {
			var missing []string
			if len(t.catalogs) == 0 {
				missing = append(missing, "'catalogs'")
			}
			if len(t.applicability) == 0 {
				missing = append(missing, "'applicability'")
			}
			errs = append(errs, fmt.Sprintf("target %q: policy must include non-empty %s", t.name, strings.Join(missing, " and ")))
		}
	}

	if !slices.Contains(allowedOutputs, outputFormat) {
		errs = append(errs, fmt.Sprintf("invalid output %q (allowed: yaml, json, sarif, gemara)", outputFormat))
	}

	var b strings.Builder
	if len(errs) > 0 {
		b.WriteString("Config validation failed:\n")
		for _, e := range errs {
			fmt.Fprintf(&b, "  [ERROR] %s\n", e)
		}
		for _, w := range warnings {
			fmt.Fprintf(&b, "  [WARN]  %s\n", w)
		}
		return RunResponse{Passed: false, ModeUsed: "config", Output: strings.TrimSpace(b.String())}
	}

	var targetSummaries []string
	for _, t := range targets {
		targetSummaries = append(targetSummaries, fmt.Sprintf("%s -> %s", t.name, t.plugin))
	}

	fmt.Fprintf(&b, "Config validation passed! %d target(s) configured (%s).\n", len(targets), strings.Join(targetSummaries, ", "))
	for _, w := range warnings {
		fmt.Fprintf(&b, "  [WARN]  %s\n", w)
	}
	fmt.Fprintf(&b, "  Output format   : %s\n", outputFormat)
	fmt.Fprintf(&b, "  Log level       : %s\n", logLevel)
	for _, t := range targets {
		fmt.Fprintf(&b, "  Target %-9s: catalogs=[%s], applicability=[%s]\n",
			t.name, strings.Join(t.catalogs, ", "), strings.Join(t.applicability, ", "))
	}
	fmt.Fprintf(&b, "  Expected command: pvtr run -c config.yml -l %s\n", logLevel)
	ext := outputExt(outputFormat)
	for i, t := range targets {
		prefix := "  Result artifact : "
		if i > 0 {
			prefix = "                    "
		}
		fmt.Fprintf(&b, "%sevaluation_results/%s/%s.%s\n", prefix, t.name, t.name, ext)
	}
	return RunResponse{Passed: true, ModeUsed: "config", Output: strings.TrimSpace(b.String())}
}

func stripYAMLComment(line string) string {
	var inSingle, inDouble bool
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble {
				if i == 0 || line[i-1] == ' ' || line[i-1] == '\t' {
					return line[:i]
				}
			}
		}
	}
	return line
}

func countLeadingSpaces(s string) int {
	n := 0
	for _, r := range s {
		if r == ' ' {
			n++
		} else if r == '\t' {
			n += 2
		} else {
			break
		}
	}
	return n
}

func splitYAMLKeyValue(trimmed string) (string, string, bool) {
	idx := strings.IndexByte(trimmed, ':')
	if idx <= 0 {
		return "", "", false
	}
	// Ensure colon is end of line or followed by whitespace (not part of a URL etc.)
	if idx+1 < len(trimmed) && trimmed[idx+1] != ' ' && trimmed[idx+1] != '\t' {
		return "", "", false
	}
	key := strings.TrimSpace(trimmed[:idx])
	val := strings.TrimSpace(trimmed[idx+1:])
	return key, val, key != ""
}

func unquoteYAML(val string) string {
	val = strings.TrimSpace(val)
	if len(val) >= 2 {
		if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
			return strings.TrimSpace(val[1 : len(val)-1])
		}
	}
	return val
}

func parseInlineYAMLList(val string) []string {
	val = strings.TrimSpace(val)
	if !strings.HasPrefix(val, "[") || !strings.HasSuffix(val, "]") {
		return nil
	}
	inner := strings.TrimSpace(val[1 : len(val)-1])
	if inner == "" {
		return nil
	}
	parts := strings.Split(inner, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		item := unquoteYAML(p)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func outputExt(format string) string {
	if format == "gemara" {
		return "yaml"
	}
	return format
}

func runGoTestLesson(ctx context.Context, userCode, testSrc string) RunResponse {
	if strings.TrimSpace(userCode) == "" {
		return RunResponse{Passed: false, ModeUsed: "go test", Output: "error: code editor is empty"}
	}
	if _, err := exec.LookPath("go"); err != nil {
		return RunResponse{Passed: false, ModeUsed: "go test", Output: "error: Go toolchain ('go') was not found on PATH"}
	}

	// Acquire bounded test execution slot while respecting request cancellation.
	select {
	case goTestSem <- struct{}{}:
		defer func() { <-goTestSem }()
	case <-ctx.Done():
		return RunResponse{Passed: false, ModeUsed: "go test", Output: "request cancelled while waiting for test runner"}
	}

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

	cmd := exec.CommandContext(runCtx, "go", "test", "-v", "-count=1", ".")
	cmd.Dir = tmpDir
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GONOSUMDB=*", "GO111MODULE=on")
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	if err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			msg := fmt.Sprintf("go test timed out after %s (check for infinite loops)", goTestWait)
			if trimmed != "" {
				msg = trimmed + "\n\n" + msg
			}
			return RunResponse{Passed: false, ModeUsed: "go test", Output: msg}
		}
		if trimmed == "" {
			trimmed = fmt.Sprintf("go test failed: %v", err)
		}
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
