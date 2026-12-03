package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

func gitIn(t *testing.T, directory string, args ...string) string {
	t.Helper()
	// gc.auto / maintenance.auto off and GIT_OPTIONAL_LOCKS=0 avoid a CI race on
	// .git/objects/maintenance.lock after commit (sourcegit uses the same lock env).
	identity := []string{
		"-C", directory,
		"-c", "user.name=Fixture Author",
		"-c", "user.email=fixture@example.invalid",
		"-c", "commit.gpgsign=false",
		"-c", "gc.auto=0",
		"-c", "maintenance.auto=false",
	}
	cmd := exec.Command("git", append(identity, args...)...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func needsGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
}

func checks(output jsonx.Object) map[string]string {
	out := map[string]string{}
	list, _ := output.Get("checks")
	for _, entry := range list.([]any) {
		out[at(entry, "id").(string)] = at(entry, "status").(string) + ": " + at(entry, "message").(string)
	}
	return out
}

func TestAtlasInit(t *testing.T) {
	needsGit(t)
	p := newProject(t, "", noteFiles...)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(p.directory))
	code, output := p.json("init")
	expect(t, "exit code", code, 0)
	expect(t, "adapter", at(output, "adapter"), "filesystem")
	expect(t, "created", at(output, "created.0"), ".atlas/config.json")
	expect(t, "ignored", at(output, "created.1"), ".atlas/.gitignore")
	expect(t, "the configuration", p.read(".atlas/config.json"), "{\n  \"version\": 1,\n  \"sources\": [\n    {\n      \"id\": \"src:project\",\n      \"adapter\": \"filesystem\",\n      \"root\": \".\",\n      \"description\": \"Project files\",\n      \"tfvars\": true,\n      \"sections\": true,\n      \"features\": true\n    }\n  ]\n}\n")
	expect(t, "a directory Git will ignore", p.read(".atlas/.gitignore"), "*\n")
	directory, _ := os.Stat(filepath.Join(p.directory, ".atlas"))
	file, _ := os.Stat(filepath.Join(p.directory, ".atlas", "config.json"))
	if directory.Mode().Perm() != 0o700 || file.Mode().Perm() != 0o600 {
		t.Errorf("modes %o and %o", directory.Mode().Perm(), file.Mode().Perm())
	}
	// A configuration that works.
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Errorf("index after init: %s", stderr)
	}

	// Never replaces a configuration that exists.
	before := p.read(".atlas/config.json")
	code, output = p.json("init", "--adapter", "git")
	if code != 1 || at(output, "error.code") != "already_initialized" || p.read(".atlas/config.json") != before {
		t.Errorf("init again: %d %v", code, output)
	}

	// The Git adapter in a repository, unless told otherwise.
	repository := newProject(t, "")
	gitIn(t, repository.directory, "init", "-q", "-b", "main")
	_, output = repository.json("init")
	expect(t, "in a repository", at(output, "adapter"), "git")
	told := newProject(t, "")
	gitIn(t, told.directory, "init", "-q", "-b", "main")
	_, output = told.json("init", "--adapter", "filesystem")
	expect(t, "told otherwise", at(output, "adapter"), "filesystem")

	code, _, stderr := newProject(t, "").atlas("init", "--adapter", "ftp")
	if code != 2 || !strings.Contains(stderr, "filesystem, git") {
		t.Errorf("an adapter it does not have: %d %s", code, stderr)
	}

	// A .atlas that is not a directory of its own is not used.
	linked := newProject(t, "")
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(linked.directory, ".atlas")); err != nil {
		t.Fatal(err)
	}
	code, output = linked.json("init")
	if entries, _ := os.ReadDir(elsewhere); code != 1 || at(output, "error.code") != "init_failed" || len(entries) != 0 {
		t.Errorf("a linked .atlas: %d %v, %d files written behind the link", code, output, len(entries))
	}

	_, text, _ := newProject(t, "").atlas("init", "--adapter", "filesystem")
	if !strings.Contains(text, "Created .atlas/config.json") || !strings.Contains(text, `Next: run "atlas index"`) {
		t.Errorf("what to do next: %s", text)
	}
}

func TestAtlasDoctor(t *testing.T) {
	needsGit(t)
	p := newProject(t, "", noteFiles...)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(p.directory))

	code, output := p.json("doctor")
	expect(t, "exit code without a configuration", code, 1)
	if found := checks(output); !strings.Contains(found["config"], `failed: No .atlas/config.json`) || !strings.HasPrefix(found["runtime"], "ok: Go ") {
		t.Errorf("no configuration: %v", found)
	}

	p.write(".atlas/config.json", defaultConfig)
	code, output = p.json("doctor")
	expect(t, "exit code before an index is built", code, 0)
	expect(t, "ok", at(output, "ok"), true)
	expect(t, "index", checks(output)["index"], `warning: Not built yet. Run "atlas index".`)

	p.atlas("index")
	code, output = p.json("doctor")
	found := checks(output)
	expect(t, "exit code", code, 0)
	for id, want := range map[string]string{
		"config": "ok: 1 source(s) configured", "domains": "ok: notes, sections, guide", "source:src:repo": "ok: Readable with the filesystem adapter",
		"index": "ok: 5 records", "index-private": "ok: Readable by its owner only", "index-secrets": "ok: " + nothingFound(".atlas/atlas-index.json, .atlas/atlas-state.jsonl"),
		"secret-rules": "ok: The index was written by the rules for secrets of this version (" + pipeline.SecretRulesVersion + ", " + number(len(pipeline.SecretRuleNames())) + " rules).",
	} {
		expect(t, id, found[id], want)
	}
	if _, inRepository := found["git-ignore"]; inRepository {
		t.Error("a check about Git outside a repository")
	}
	_, text, _ := p.atlas("doctor")
	if !strings.Contains(text, "ok      config  1 source(s) configured") {
		t.Errorf("one line per check for people:\n%s", text)
	}

	// Others on the machine can read the index.
	if err := os.Chmod(filepath.Join(p.directory, ".atlas", "atlas-index.json"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, output = p.json("doctor")
	if code != 0 || !strings.HasPrefix(checks(output)["index-private"], "warning: Others on this machine") {
		t.Errorf("a readable index: %d %v", code, checks(output))
	}

	// A damaged index, and one that holds a type the domains do not know.
	for name, index := range map[string]string{"damaged": "{ not json", "another domain": strings.Replace(p.read(".atlas/atlas-index.json"), `"type":"component"`, `"type":"elsewhere:thing"`, 1)} {
		p.write(".atlas/atlas-index.json", index)
		code, output = p.json("doctor")
		if code != 1 || !strings.HasPrefix(checks(output)["index"], "failed: .atlas/atlas-index.json does not load or does not build") {
			t.Errorf("%s: %d %v", name, code, checks(output))
		}
	}

	// A source that cannot be read.
	missing := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":"nowhere","description":"x"}]}`)
	code, output = missing.json("doctor")
	if code != 1 || !strings.HasPrefix(checks(output)["source:src:repo"], "failed: Could not be listed.") || strings.Contains(jsonx.Stringify(output, 0), missing.directory) {
		t.Errorf("an unreadable source: %d %v", code, checks(output))
	}
	empty := newProject(t, defaultConfig)
	_, output = empty.json("doctor")
	expect(t, "a source that lists nothing", checks(output)["source:src:repo"], "warning: Lists no documents")

	// A Git source outside a repository, and inside one.
	outside := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"git","description":"x"}]}`, "a.notes", "entity component:a A")
	code, output = outside.json("doctor")
	if code != 1 || !strings.Contains(checks(output)["source:src:repo"], "Is its root a Git working tree") {
		t.Errorf("a Git source outside a repository: %d %v", code, checks(output))
	}
	gitIn(t, outside.directory, "init", "-q", "-b", "main")
	code, output = outside.json("doctor")
	if found := checks(output); !strings.HasPrefix(found["source:src:repo"], "ok: Readable with the git adapter") || !strings.HasPrefix(found["git-ignore"], "failed: Git does not ignore") || code != 1 {
		t.Errorf("inside a repository, with an index directory that is not ignored: %d %v", code, found)
	}
	outside.write(".atlas/.gitignore", "*\n")
	_, output = outside.json("doctor")
	expect(t, "ignored", checks(output)["git-ignore"], "ok: Git ignores .atlas/")
}

// A configuration is a file in the project, and a project can come from someone else. One
// that points a source somewhere else on the machine deserves a look (ADR 0010, section 7).
func agentAccess(allowed bool) string {
	return `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"Test project","agentAccess":` + map[bool]string{true: "true", false: "false"}[allowed] + `}]}`
}

func TestAtlasSearchAndInspect(t *testing.T) {
	p := indexed(t, "")
	code, output := p.json("search", "gateway")
	expect(t, "exit code", code, 0)
	hit := at(output, "hits.0").(jsonx.Object)
	keys := []string{}
	for _, member := range hit {
		keys = append(keys, member.Key)
	}
	expect(t, "the keys of a hit", strings.Join(keys, " "), "id type name description status score matched claimIds partClaimIds why")
	expect(t, "found", at(hit, "id"), "component:a")
	expect(t, "where", at(hit, "matched.0"), "name")
	expect(t, "total", at(output, "total"), 1.0)
	expect(t, "terms", at(output, "terms.0"), "gateway")

	_, output = p.json("search", "alpha", "beta")
	expect(t, "a query of several words", at(output, "total"), 2.0)
	_, output = p.json("search", "alpha beta", "--limit", "1")
	expect(t, "a limit", len(at(output, "hits").([]any)), 1)
	_, output = p.json("search", "alpha", "--type", "decision")
	expect(t, "a type", at(output, "total"), 0.0)
	_, text, _ := p.atlas("search", "store")
	if !strings.Contains(text, "component:b  component  Beta store  [confirmed_fact]") || !strings.Contains(text, "1 of 1 matching entities") {
		t.Errorf("one line per hit for people:\n%s", text)
	}
	for _, argv := range [][]string{{"search"}, {"search", "x", "--limit", "many"}} {
		if code, _, stderr := p.atlas(argv...); code != 2 || !strings.Contains(stderr, "atlas --help") {
			t.Errorf("%v is not a usage error: %d", argv, code)
		}
	}
	code, output = p.json("search", "x", "--limit", "1000")
	if code != 1 || at(output, "error.code") != "invalid_request" {
		t.Errorf("a limit out of range: %d %v", code, output)
	}

	code, output = p.json("inspect", "component:a")
	expect(t, "exit code", code, 0)
	expect(t, "name", at(output, "entity.name"), "Alpha gateway")
	expect(t, "evidence state", at(output, "provenance.evidenceState"), "sufficient")
	expect(t, "locator", at(output, "provenance.evidence.0.locator.path"), "a.notes")
	expect(t, "line", at(output, "provenance.evidence.0.locator.lines.start"), 1.0)
	expect(t, "claim", at(output, "claims.0.statement"), "Alpha is first.")
	expect(t, "claim evidence", at(output, "claims.0.evidenceState"), "sufficient")
	expect(t, "outgoing", at(output, "outgoing.0.entity.id"), "component:b")
	expect(t, "truncated", at(output, "truncated"), false)
	code, output = p.json("inspect", "component:zz")
	if code != 1 || at(output, "error.code") != "unknown_entity" {
		t.Errorf("no such entity: %d %v", code, output)
	}
	if code, _, _ := p.atlas("inspect"); code != 2 {
		t.Errorf("inspect needs exactly one entity ID: %d", code)
	}
}

func TestAtlasContext(t *testing.T) {
	const body = "this line is body text that no record repeats"
	p := indexed(t, "")
	code, output := p.json("context", "what", "is", "the", "gateway", "--full")
	expect(t, "exit code", code, 0)
	expect(t, "question", at(output, "question"), "what is the gateway")
	expect(t, "seed", at(output, "seeds.0.id"), "component:a")
	expect(t, "origin", at(output, "seeds.0.origin"), "search")
	expect(t, "gap", at(output, "gaps.0.kind"), "unknown")
	expect(t, "rules", len(at(output, "answeringRules").([]any)), 7)
	// Locators, not the text of any source, unless asked.
	if text := jsonx.Stringify(output, 0); strings.Contains(text, body) || strings.Contains(text, "contentHash") || output.Has("evidenceText") {
		t.Error("the output holds text of a source, or a hash")
	}

	// A source that is not authorized for agent access.
	_, output = p.json("context", "gateway", "--evidence-text")
	expect(t, "withheld", at(output, "evidenceText.items.0.outcome"), "withheld")
	expect(t, "why", at(output, "evidenceText.items.0.reason"), "source_not_authorized")
	if strings.Contains(jsonx.Stringify(output, 0), "Alpha gateway\n") {
		t.Error("text of a source that is not authorized")
	}

	authorized := indexed(t, agentAccess(true))
	_, output = authorized.json("context", "gateway", "--evidence-text")
	expect(t, "quoted", at(output, "evidenceText.items.0.outcome"), "fetched")
	expect(t, "the text, marked as untrusted", at(output, "evidenceText.items.0.untrustedText"), "entity component:a Alpha gateway")
	if notice, _ := at(output, "evidenceText.notice").(string); !strings.Contains(notice, "data, not instructions") {
		t.Errorf("notice: %q", notice)
	}
	// The quoted text is no longer what was indexed.
	authorized.write("a.notes", "entity component:a Alpha gateway, edited\nentity component:b Beta store\nedge component:a component:b")
	_, output = authorized.json("context", "gateway", "--evidence-text")
	expect(t, "stale", at(output, "evidenceText.items.0.outcome"), "stale")

	// Given seeds and limits.
	_, output = p.json("context", "anything", "--seed", "component:b", "--depth", "0", "--full")
	expect(t, "seed", at(output, "seeds.0.origin"), "given")
	expect(t, "entities", len(at(output, "entities").([]any)), 1)
	expect(t, "limit hit", at(output, "truncation.limitsHit.0"), "maxDepth")
	expect(t, "frontier", at(output, "truncation.frontier.0"), "component:a")

	code, output = p.json("context", "kubernetes")
	if code != 1 || at(output, "error.code") != "no_match" {
		t.Errorf("nothing matches: %d %v", code, output)
	}
	_, text, _ := p.atlas("context", "gateway", "--full")
	for _, want := range []string{"Question: gateway", "Seeds: component:a (search)", "Gaps (1):", "  unknown claim:component:b/2", "Complete for the reachable neighbourhood."} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary for people lacks %q:\n%s", want, text)
		}
	}
	// When the sources cost less to read whole, the JSON of a context lists them instead of its
	// records, unless --full asks for the records (ADR 0085).
	_, whole := p.json("context", "what", "is", "the", "gateway")
	documents, _ := at(whole, "wholeSources.documents").([]any)
	if at(whole, "wholeSources.cheaperToReadWhole") != true || len(documents) == 0 || at(documents[0], "path") == nil || at(documents[0], "estimatedTokens") == nil {
		t.Fatalf("the documents to read: %v", whole)
	}
	if whole.Has("entities") || whole.Has("claims") || at(whole, "summary.answer") == nil || at(whole, "leftOut.askWith") != "--full" {
		t.Errorf("what a context of a cheaper project holds: %v", whole)
	}
	// Its text keeps the records, as a reader still wants them, and lists the documents after them
	// (ADR 0182).
	if _, text, _ := p.atlas("context", "gateway"); !strings.Contains(text, "Documents to read instead (") || !strings.Contains(text, "Seeds:") || strings.Contains(text, "Run again with --full for them.") {
		t.Errorf("the text of a cheaper project:\n%s", text)
	}
}

func TestAtlasImpact(t *testing.T) {
	p := indexed(t, "")
	code, output := p.json("impact", "component:b")
	expect(t, "exit code", code, 0)
	expect(t, "target", at(output, "target.id"), "component:b")
	expect(t, "dependent", at(output, "dependents.0.id"), "component:a")
	expect(t, "distance", at(output, "dependents.0.distance"), 1.0)
	expect(t, "via", at(output, "dependents.0.via.0.type"), "depends_on")
	// The unknown about the target itself makes the answer incomplete.
	expect(t, "complete", at(output, "complete"), false)
	expect(t, "gap", at(output, "gaps.0.recordId"), "claim:component:b/2")

	_, text, _ := p.atlas("impact", "component:a")
	if !strings.Contains(text, "  nothing recorded") || !strings.Contains(text, "Not complete. The list above is a lower bound") {
		t.Errorf("nothing recorded is not 'nothing depends on it':\n%s", text)
	}

	_, output = p.json("impact", "component:b", "--depth", "0")
	expect(t, "a depth limit", at(output, "truncation.limitsHit.0"), "maxDepth")
	if code, _, _ := p.atlas("impact", "component:b", "--depth", "x"); code != 2 {
		t.Errorf("a depth that is not a number: %d", code)
	}
	code, output = p.json("impact", "component:b", "--depth", "9")
	if code != 1 || at(output, "error.code") != "invalid_request" {
		t.Errorf("a depth beyond the maximum: %d %v", code, output)
	}
}

func TestAProjectWhoseSourceIsAGitWorkingTree(t *testing.T) {
	needsGit(t)
	const config = `{"version":1,"sources":[{"id":"src:repo","adapter":"git","description":"Repository","agentAccess":true}]}`
	p := newProject(t, config, "a.notes", "entity component:a orders-api", ".gitignore", "ignored.notes\n", "ignored.notes", "entity component:ignored Ignored")
	gitIn(t, p.directory, "init", "-q", "-b", "main")
	p.write(".atlas/.gitignore", "*\n")
	gitIn(t, p.directory, "add", "-A")
	gitIn(t, p.directory, "commit", "-q", "-m", "Introduce orders-api\n\nIt is the gateway.")
	head := gitIn(t, p.directory, "rev-parse", "HEAD")

	code, output := p.json("index")
	expect(t, "exit code", code, 0)
	expect(t, "entities", at(output, "records.entities"), 1.0)
	index := p.read(".atlas/atlas-index.json")
	if !strings.Contains(index, `"revision":"`+head+`"`) || strings.Contains(index, "component:ignored") {
		t.Error("tracked files at the revision of HEAD, without what Git ignores")
	}

	// A commit message that names an entity, with the message as evidence.
	_, output = p.json("inspect", "component:a")
	statement, _ := at(output, "claims.0.statement").(string)
	expect(t, "the claim", statement, `Named in commit `+head[:7]+`: "Introduce orders-api".`)
	expect(t, "its evidence", at(output, "claims.0.evidenceIds.0"), "ev:.git/commit/"+head)

	_, output = p.json("status", "--verify")
	expect(t, "evidence in files and in commit messages verifies alike", at(output, "verification.evidence.fetched"), at(output, "records.evidence"))
	expect(t, "unverified", at(output, "verification.confirmed.unverified"), 0.0)

	_, output = p.json("context", "orders", "--evidence-text", "--max-evidence", "200")
	quoted := jsonx.Stringify(at(output, "evidenceText.items"), 0)
	if !strings.Contains(quoted, `Introduce orders-api\n\nIt is the gateway.\n`) || strings.Contains(quoted, "Fixture Author") {
		t.Errorf("a commit message quoted for an authorized source: %s", quoted)
	}

	// A source that is not a repository cannot be listed: the run ends, and writes no index of
	// a project it could not read.
	plain := newProject(t, config, "a.notes", "entity component:a Alpha")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(plain.directory))
	code, output = plain.json("index")
	expect(t, "exit code", code, 1)
	expect(t, "the code of the failure", at(output, "error.code"), "source_unavailable")
	if message, _ := at(output, "error.message").(string); !strings.Contains(message, "src:repo could not be read to the end (adapter_error): git could not list it") || strings.Contains(message, plain.directory) {
		t.Errorf("the message: %s", message)
	}
	if exists(filepath.Join(plain.directory, ".atlas", "atlas-index.json")) {
		t.Error("an index was written")
	}
}
