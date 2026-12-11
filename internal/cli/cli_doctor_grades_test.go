package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// doctorIn runs doctor in a project with an environment of its own, and returns the exit status,
// the JSON document and the text it prints in a language.
func doctorIn(t *testing.T, p *testProject, env map[string]string, lang string, argv ...string) (int, jsonx.Object, string) {
	t.Helper()
	run := func(extra ...string) (int, string) {
		var stdout strings.Builder
		code := Main(append(append([]string{"doctor"}, argv...), extra...), IO{
			Cwd: p.directory, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {},
			Now: func() string { return p.now }, Catalog: notesCatalog, Build: func() string { return p.build },
			Getenv: func(name string) string { return env[name] }, Locale: lang,
		})
		return code, stdout.String()
	}
	code, printed := run("--json")
	parsed, err := jsonx.Parse(printed)
	if err != nil {
		t.Fatalf("doctor --json: %q", printed)
	}
	_, text := run()
	return code, parsed.(jsonx.Object), text
}

func checkNamed(output jsonx.Object, id string) jsonx.Object {
	list, _ := output.Get("checks")
	for _, entry := range list.([]any) {
		if at(entry, "id") == id {
			return entry.(jsonx.Object)
		}
	}
	return nil
}

// Not being offline is not "ok", and the line of the model says where a prompt of ask, serve and
// summarize goes in this environment (ADR 0108).
func TestDoctorGradesWhatMayLeaveThisMachine(t *testing.T) {
	p := indexed(t, "")
	_, output, text := doctorIn(t, p, nil, "en")
	expect(t, "not offline", at(checkNamed(output, "offline"), "status"), "warning")
	model := checkNamed(output, "model")
	expect(t, "a model off this machine", at(model, "status"), "warning")
	expect(t, "ask goes to a command", at(model, "sendsTo.ask.kind"), "command")
	expect(t, "ask goes to claude -p", at(model, "sendsTo.ask.to"), "claude -p")
	expect(t, "ask needs --allow-network", at(model, "sendsTo.ask.needsAllowNetwork"), true)
	expect(t, "serve goes to a command", at(model, "sendsTo.serve.kind"), "command")
	expect(t, "summarize goes nowhere until a provider is named", at(model, "sendsTo.summarize.kind"), "none")
	if !strings.Contains(text, "ask and serve send to: the program claude -p of this machine, which sends the prompt off it; summarize sends to: nothing until its command line names a provider. Without --allow-network nothing leaves this machine.") {
		t.Errorf("the model line:\n%s", text)
	}

	_, output, text = doctorIn(t, p, map[string]string{"ATLAS_OFFLINE": "1"}, "en")
	expect(t, "offline", at(checkNamed(output, "offline"), "status"), "ok")
	model = checkNamed(output, "model")
	expect(t, "nothing while offline", at(model, "status"), "ok")
	for _, command := range []string{"ask", "serve", "summarize"} {
		expect(t, command+" offline", at(model, "sendsTo."+command+".kind"), "none")
	}
	if !strings.Contains(text, "ask, serve and summarize send to: nothing (ATLAS_OFFLINE=1).") {
		t.Errorf("offline:\n%s", text)
	}

	_, output, text = doctorIn(t, p, map[string]string{envModelProvider: "anthropic"}, "en")
	model = checkNamed(output, "model")
	expect(t, "anthropic", at(model, "sendsTo.summarize.kind"), "external")
	expect(t, "anthropic address", at(model, "sendsTo.ask.to"), "https://api.anthropic.com")
	if !strings.Contains(text, "ask, serve and summarize send to: off this machine, https://api.anthropic.com. Without --allow-network nothing leaves this machine.") {
		t.Errorf("anthropic:\n%s", text)
	}

	local := map[string]string{envModelProvider: "command", envModelCommand: "ollama run secret-model", envModelLocal: "1"}
	_, output, text = doctorIn(t, p, local, "en")
	model = checkNamed(output, "model")
	expect(t, "a local program", at(model, "sendsTo.ask.kind"), "command")
	expect(t, "sent without --allow-network", at(model, "sendsTo.ask.needsAllowNetwork"), false)
	if strings.Contains(jsonx.Stringify(output, 0)+text, "secret-model") {
		t.Error("doctor shows what ATLAS_MODEL_COMMAND holds")
	}

	_, output, _ = doctorIn(t, p, map[string]string{envModelProvider: "fake"}, "en")
	expect(t, "the fake", at(checkNamed(output, "model"), "status"), "ok")

	code, output, _ := doctorIn(t, p, map[string]string{envModelProvider: "bogus"}, "en")
	expect(t, "a provider atlas does not have", at(checkNamed(output, "model"), "status"), "failed")
	expect(t, "exit", code, 1)

	// In Japanese: the grades, and the line of the model.
	_, _, text = doctorIn(t, p, nil, "ja")
	for _, want := range []string{
		"注意    offline  オフラインではありません",
		"ask と serve の送信先：このマシンのプログラム claude -p（プロンプトをこのマシンの外へ送る）。summarize の送信先：コマンドラインでプロバイダを指定するまでなし。--allow-network がなければ、何もこのマシンの外へ出ません。",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("in Japanese, %q is not in:\n%s", want, text)
		}
	}
	_, _, text = doctorIn(t, p, map[string]string{"ATLAS_OFFLINE": "1"}, "ja")
	if !strings.Contains(text, "ask・serve・summarize の送信先：なし（ATLAS_OFFLINE=1）。") {
		t.Errorf("offline in Japanese:\n%s", text)
	}
}

// Every line of doctor says what it assures and what it does not, in text and in --json, and in
// Japanese when asked (ADR 0108).
func TestEveryCheckOfDoctorSaysWhatItAssures(t *testing.T) {
	p := indexed(t, "")
	_, output, text := doctorIn(t, p, nil, "en")
	list, _ := output.Get("checks")
	for _, entry := range list.([]any) {
		if at(entry, "assures") == nil || at(entry, "assures") == "" || at(entry, "doesNotAssure") == nil || at(entry, "doesNotAssure") == "" {
			t.Errorf("%v says nothing of what it assures", at(entry, "id"))
		}
	}
	secrets := checkNamed(output, "index-secrets")
	if !strings.Contains(at(secrets, "doesNotAssure").(string), "another form") {
		t.Errorf("index-secrets: %v", secrets)
	}
	if !strings.Contains(text, "        Shows: no text of the index, of what the run remembers, of .atlas/explorer.html or of the explanations kept reads as a secret: a form the message names, or a word such as password and a value after it. Does not show: that they hold no secret of another form, or what a file atlas export wrote holds; --scan reads such a file.") {
		t.Errorf("what index-secrets assures:\n%s", text)
	}
	_, _, text = doctorIn(t, p, nil, "ja")
	if !strings.Contains(text, "        保証すること：インデックス、実行の記憶、.atlas/explorer.html、保存した説明の文に、秘密らしいもの（メッセージに挙げた形か、password などの語と値）がないこと。保証しないこと：ほかの形の秘密情報がないことや、atlas export が書き出したファイルの中身（--scan で読めます）。") {
		t.Errorf("in Japanese:\n%s", text)
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "Shows:") || strings.Contains(line, "Does not show:") {
			t.Errorf("English left: %q", line)
		}
	}
}

// A build is checked against a SHA256SUMS received another way, and so is the build a snapshot
// records (ADR 0108).
func TestDoctorChecksABuildAgainstASHA256SUMS(t *testing.T) {
	p := indexed(t, "")
	digest := sha256.Sum256([]byte("the program"))
	hash := hex.EncodeToString(digest[:])
	p.build = "sha256:" + hash
	other := strings.Repeat("0", 64)
	sums := filepath.Join(t.TempDir(), "SHA256SUMS")
	if err := os.WriteFile(sums, []byte(other+"  sbom-go.cdx.json\n"+hash+"  atlas\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, output, text := doctorIn(t, p, nil, "en", "--verify-build", sums)
	expect(t, "exit", code, 0)
	build := checkNamed(output, "build")
	expect(t, "a listed build", at(build, "status"), "ok")
	if !strings.Contains(text, "This program is atlas of SHA256SUMS: sha256:"+hash) {
		t.Errorf("build:\n%s", text)
	}

	// A snapshot written by that build, and one written by another.
	p.atlas("export", "--format", "snapshot", "--out", "snapshot.json")
	snapshot := filepath.Join(p.directory, "snapshot.json")
	_, output, _ = doctorIn(t, p, nil, "en", "--verify-build", sums, "--snapshot", snapshot)
	expect(t, "the snapshot's build", at(checkNamed(output, "snapshot-build"), "status"), "ok")

	p.build = "sha256:" + other[:63] + "1"
	code, output, _ = doctorIn(t, p, nil, "en", "--verify-build", sums, "--snapshot", snapshot)
	expect(t, "an unlisted build", at(checkNamed(output, "build"), "status"), "failed")
	expect(t, "the snapshot is still listed", at(checkNamed(output, "snapshot-build"), "status"), "ok")
	expect(t, "exit", code, 1)

	p.write("snapshot.json", strings.Replace(p.read("snapshot.json"), hash, other[:63]+"1", 1))
	_, output, _ = doctorIn(t, p, nil, "en", "--verify-build", sums, "--snapshot", snapshot)
	expect(t, "an unlisted snapshot", at(checkNamed(output, "snapshot-build"), "status"), "failed")

	// --snapshot needs --verify-build; a file that is not there is a failure of its own.
	code, _, stderr := p.atlas("doctor", "--snapshot", snapshot)
	if code != 2 || !strings.Contains(stderr, "--snapshot is for --verify-build") {
		t.Errorf("--snapshot alone: %d %s", code, stderr)
	}
	_, output, _ = doctorIn(t, p, nil, "en", "--verify-build", filepath.Join(t.TempDir(), "none"))
	expect(t, "no such file", at(checkNamed(output, "build"), "status"), "failed")
}

// The state holds the name of a constant next to the line and the hash of it: that is no secret, and
// doctor does not take it for one. A value in the place of the hash is.
func TestDoctorDoesNotTakeAHashForASecret(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project"}]}`, "src/chat.ts", "export const KEY_HEADER = 'x-console';\nexport const PASSWORD_FIELD = 'field';\n")
	p.catalog = BuiltInDomains
	p.settle()
	p.index()
	state := p.read(".atlas/atlas-state.jsonl")
	if !strings.Contains(state, `KEY_HEADER\",1,\"sha256:`) || !strings.Contains(state, `PASSWORD_FIELD\",2,\"sha256:`) {
		t.Fatal("the state holds no constant: the test sees nothing")
	}
	_, output := p.json("doctor")
	if got := checkNamed(output, "index-secrets"); at(got, "status") != "ok" {
		t.Errorf("index-secrets: %v", got)
	}
	planted := regexp.MustCompile(`(KEY_HEADER\\",1,\\")sha256:[0-9a-f]{64}`).ReplaceAllString(state, "${1}Qz7"+"-mango-41")
	p.write(".atlas/atlas-state.jsonl", planted)
	_, output = p.json("doctor")
	if got := checkNamed(output, "index-secrets"); at(got, "status") != "failed" {
		t.Errorf("a value in the place of the hash: %v", got)
	}
}
