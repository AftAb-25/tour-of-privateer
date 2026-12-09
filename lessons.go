package main

// Lesson represents one module in the interactive Tour of Privateer.
type Lesson struct {
	ID            string   `json:"id"`
	Track         string   `json:"track"` // "cli" or "sdk"
	Number        int      `json:"number"`
	Title         string   `json:"title"`
	Summary       string   `json:"summary"`
	Concepts      []string `json:"concepts"`
	BodyHTML      string   `json:"bodyHtml"`
	RunnerMode    string   `json:"runnerMode"` // "env", "config", "go_embed", "go_step"
	StarterCode   string   `json:"starterCode"`
	QuickCommands []string `json:"quickCommands,omitempty"`
	Hint          string   `json:"hint"`
	ExpectedOut   string   `json:"expectedOut"`
}

func getLessons() []Lesson {
	return []Lesson{
		{
			ID:         "welcome-env",
			Track:      "cli",
			Number:     1,
			Title:      "Architecture & Environment Check",
			Summary:    "Understand how pvtr orchestrates standalone plugins and inspect your local setup.",
			RunnerMode: "env",
			Concepts: []string{
				"pvtr host CLI vs standalone gRPC plugins",
				"Gemara Layer 2/3 catalogs",
				"~/.privateer/bin and plugins.json manifest",
			},
			BodyHTML: `
<p><strong>Privateer (<code>pvtr</code>)</strong> separates the core test runner from domain-specific compliance checks:</p>
<ul>
  <li><strong><code>pvtr</code> CLI:</strong> Manages plugin installation, signature verification, configuration loading, and concurrent execution.</li>
  <li><strong>Plugins:</strong> Standalone Go binaries built with <code>privateer-sdk</code> that communicate with <code>pvtr</code> over gRPC (<code>go-plugin</code>).</li>
  <li><strong>Catalogs:</strong> Machine-readable security controls in <a href="https://gemara.openssf.org" target="_blank" rel="noreferrer">Gemara</a> YAML format (such as the OSPS Baseline).</li>
</ul>
<p>Start by checking what binary, config file, and installed plugins <code>pvtr</code> sees in your environment:</p>
<pre><code>pvtr version --verbose
pvtr env</code></pre>
<p>Click <strong>Run</strong> to probe your local <code>pvtr</code> binary (or view simulated output if <code>pvtr</code> is not on <code>PATH</code> yet).</p>
`,
			StarterCode: "pvtr env",
			QuickCommands: []string{
				"pvtr env",
				"pvtr version",
				"pvtr version --verbose",
			},
			Hint:        "pvtr env reads ~/.privateer/bin/plugins.json (or --binaries-path) and checks ./config.yml then ~/.privateer/config.yml.",
			ExpectedOut: "Binary: pvtr | Config: none | Plugins Dir: ~/.privateer/bin | Plugins: none",
		},
		{
			ID:         "install-verify",
			Track:      "cli",
			Number:     2,
			Title:      "Installing & Verifying Plugins",
			Summary:    "Fetch signed plugins from grc.store or install local builds with pvtr install.",
			RunnerMode: "env",
			Concepts: []string{
				"grc.store coordinates (<namespace>/<plugin_id>)",
				"Sigstore keyless verification & TOFU identity pinning",
				"Local testing with pvtr install --local",
			},
			BodyHTML: `
<p>Published plugins live on <strong>grc.store</strong> and are addressed by <code>&lt;namespace&gt;/&lt;plugin_id&gt;</code>:</p>
<pre><code>pvtr list --installable
pvtr install openssf/github-repo
pvtr list --installed</code></pre>
<p>Before writing a plugin binary to disk, <code>pvtr install</code> verifies:</p>
<ol>
  <li><strong>Sigstore bundle:</strong> Fulcio certificate, embedded SCT, and Rekor inclusion proof.</li>
  <li><strong>Signer identity:</strong> Enforced against the hub or pinned locally in <code>plugins.json</code> (Trust On First Use).</li>
  <li><strong>Digest chain:</strong> Index &rarr; platform manifest &rarr; config &rarr; binary SHA-256 bytes.</li>
</ol>
<p>When building your own plugin locally, register it without publishing first:</p>
<pre><code>pvtr install --local ./my-plugin</code></pre>
<p><em>Tip:</em> On Windows, <code>pvtr install --local .\my-plugin.exe</code> registers the coordinate as <code>local/my-plugin.exe</code>.</p>
`,
			StarterCode: "pvtr list --installed",
			QuickCommands: []string{
				"pvtr list --installed",
				"pvtr list --installable",
				"pvtr list",
			},
			Hint:        "Check plugins.json inside your binaries directory to see the pinned signerIdentity and indexDigest fields.",
			ExpectedOut: "| Plugin | Version | Installed | In Current Config |",
		},
		{
			ID:         "first-run",
			Track:      "cli",
			Number:     3,
			Title:      "Writing config.yml & Running Evaluations",
			Summary:    "Configure targets, policies, and vars, then validate your config before running pvtr run.",
			RunnerMode: "config",
			Concepts: []string{
				"targets: map (replaces legacy services:)",
				"policy.catalogs & policy.applicability",
				"YAML, JSON, SARIF, and Gemara outputs + exit codes",
			},
			BodyHTML: `
<p><code>pvtr run</code> reads <code>./config.yml</code> (or <code>-c &lt;path&gt;</code>). Each entry under <code>targets:</code> binds a target name to a plugin, control catalog policy, and plugin-specific <code>vars:</code>.</p>
<p><strong>Exit code contract:</strong></p>
<ul>
  <li><code>0</code> — <code>TestPass</code> (every applicable check passed)</li>
  <li><code>1</code> — <code>TestFail</code> (one or more checks failed)</li>
  <li><code>4</code> — <code>BadUsage</code> (missing plugin, invalid target, or missing required var)</li>
  <li><code>5</code> — <code>NoTests</code> (no targets configured)</li>
</ul>
<p>Edit the <code>config.yml</code> on the right and click <strong>Run</strong> to validate its structure (try changing <code>targets:</code> to <code>services:</code> or removing <code>catalogs</code> to see the diagnostic feedback!).</p>
`,
			StarterCode: `loglevel: info
output: sarif
targets:
  my-repo:
    plugin: openssf/github-repo
    policy:
      catalogs:
        - osps-baseline
      applicability:
        - maturity-1
    vars:
      owner: privateerproj
      repo: pvtr`,
			Hint:        "Make sure top-level uses targets: (not legacy services:), and every target defines plugin, policy.catalogs, and policy.applicability.",
			ExpectedOut: "Config validation passed! 1 target(s) configured (my-repo -> openssf/github-repo).",
		},
		{
			ID:         "scaffold-plugin",
			Track:      "sdk",
			Number:     4,
			Title:      "Scaffolding a Plugin with generate-plugin",
			Summary:    "Generate a Go plugin module from a Gemara catalog and fix a real io/fs pitfall.",
			RunnerMode: "go_embed",
			Concepts: []string{
				"pvtr generate-plugin flags (-p, -n, -g, -o)",
				"EvaluationOrchestrator & AddReferenceCatalogs",
				"io/fs forward-slash paths across OSes",
			},
			BodyHTML: `
<p>To build your own plugin, start from any Gemara Layer 2 control catalog:</p>
<pre><code>pvtr generate-plugin \
  --source-path ./catalog.yaml \
  --service-name SampleSvc \
  --organization my-org \
  --output-dir ./my-sample-plugin</code></pre>
<p>This scaffolds a Go module containing <code>main.go</code>, <code>data/data_collection.go</code>, embedded <code>data/catalogs/*.yaml</code>, and stubbed requirements in <code>evaluation_plans/</code>.</p>
<p><strong>Hands-on Challenge:</strong> Go's <code>embed.FS</code> (<code>io/fs</code>) <em>always</em> requires forward slashes (<code>/</code>), even on Windows. The function <code>CatalogDir()</code> on the right currently returns <code>"data\\catalogs"</code> (what <code>filepath.Join</code> produces on Windows). Fix it to return <code>"data/catalogs"</code> and click <strong>Run</strong> to execute a real <code>go test</code>!</p>
`,
			StarterCode: `package lesson

import "strings"

// CatalogDir returns the path inside embed.FS where catalogs live.
// Fix the path separator so io/fs.ValidPath succeeds on every OS.
func CatalogDir() string {
	return strings.Join([]string{"data", "catalogs"}, "\\")
}`,
			Hint:        "Replace the backslash join with \"data/catalogs\" or path.Join(\"data\", \"catalogs\").",
			ExpectedOut: "PASS: TestCatalogDir",
		},
		{
			ID:         "write-test-step",
			Track:      "sdk",
			Number:     5,
			Title:      "Implementing & Testing an Evaluation Step",
			Summary:    "Write a real TypedStep with privateer-sdk semantics and verify it with go test.",
			RunnerMode: "go_step",
			Concepts: []string{
				"DataLoader & custom Payload structs",
				"TypedStep returning (Result, message, ConfidenceLevel)",
				"Testing steps locally & profiling with pvtr benchmark",
			},
			BodyHTML: `
<p>In <code>privateer-sdk</code>, a plugin separates <strong>data collection</strong> (<code>DataLoader</code>, timed once) from <strong>evaluation steps</strong> (<code>TypedStep</code>, timed per requirement):</p>
<pre><code>func CheckSecurityContacts(p data.Payload) (gemara.Result, string, gemara.ConfidenceLevel)</code></pre>
<p>Return <code>"Passed"</code>, <code>"Failed"</code>, or <code>"NotRun"</code> with a clear diagnostic message explaining <em>why</em> the control passed or failed.</p>
<p><strong>Hands-on Challenge:</strong> Implement <code>CheckSecurityContacts</code> on the right so it:</p>
<ol>
  <li>Returns <code>"Failed"</code> when <code>hasSecurityDoc</code> is <code>false</code>.</li>
  <li>Returns <code>"Passed"</code> when <code>docText</code> mentions an email (<code>@</code>) or <code>advisories</code> (case-insensitive).</li>
  <li>Returns <code>"Failed"</code> otherwise.</li>
</ol>
<p>Click <strong>Run</strong> to execute real <code>go test -v</code> against 4 test cases!</p>
`,
			StarterCode: `package lesson

import "strings"

// CheckSecurityContacts mirrors a privateer-sdk TypedStep evaluation.
// Return ("Passed"|"Failed", explanationMessage).
func CheckSecurityContacts(hasSecurityDoc bool, docText string) (string, string) {
	if !hasSecurityDoc {
		return "NotRun", "TODO: return Failed when SECURITY.md is missing"
	}
	_ = strings.ToLower(docText)
	return "NotRun", "TODO: inspect docText for '@' or 'advisories'"
}`,
			Hint:        "Return \"Failed\" when !hasSecurityDoc; otherwise lowercase docText and check strings.Contains(lower, \"@\") || strings.Contains(lower, \"advisories\").",
			ExpectedOut: "PASS: TestCheckSecurityContacts (all 4 cases)",
		},
	}
}
