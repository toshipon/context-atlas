package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/agenthttp"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// What a line of doctor vouches for and what it does not, by the kind of its check (ADR 0108):
// the part of its ID before a colon. The words of atlas, in English; checkScopesJa says them in
// Japanese.
var checkScopes = map[string][2]string{
	"runtime":        {"the version of Go this program was built with.", "that this program is the build you were given; --verify-build checks that."},
	"build":          {"the SHA-256 of this program is a line of the file given.", "that the file is the one its author wrote: receive it another way than the program."},
	"snapshot-build": {"the build a snapshot records is a line of the file given.", "that the snapshot was not edited after it was written."},
	"offline":        {"whether ATLAS_OFFLINE=1 forbids every connection and every model in this environment.", "what a program other than atlas sends."},
	"model":          {"where ask, serve and summarize would send a prompt in this environment.", "where a --provider given on a command line sends, or that a program of this machine sends nothing elsewhere: nothing is asked."},
	"config":         {".atlas/config.json is read and valid.", "that its sources are the ones the project needs."},
	"value-files":    {"which files of values no source reads.", "what those files set."},
	"source-root":    {"that the root of each source is in the project.", "anything of the sources: none is read."},
	"domains":        {"which domains read the sources.", "what each domain finds in them."},
	"features":       {"whether features are read, and from which sources.", "which features the documents name."},
	"source":         {"that the source can be listed and lists a document, or what a remote one needs from the environment.", "that every document of it can be read, or that a remote service answers: it is not asked."},
	"connectors":     {"which kinds of remote source no source of the configuration is, and how to add one.", "that such a source would answer: none is asked."},
	"fetched":        {"when a remote source was last read.", "what changed at the service since."},
	"git-ignore":     {"that Git ignores .atlas/ in this repository.", "that no copy of the index was committed before."},
	"index":          {"that the index loads and builds.", "that it is up to date with the sources; atlas status says that."},
	"fixtures":       {"how many entities come from directories that look like fixtures.", "whether those directories are fixtures."},
	"index-private":  {"the index file can be read by its owner only.", "who can read the sources, or the files atlas export writes."},
	"index-secrets":  {"no text of the index, of what the run remembers, of .atlas/explorer.html or of the explanations kept reads as a secret: a form the message names, or a word such as password and a value after it.", "that they hold no secret of another form, or what a file atlas export wrote holds; --scan reads such a file."},
	"secret-rules":   {"whether the index was written by the rules for secrets of this version of atlas.", "that the rules find every secret: index-secrets names what they do not look for."},
	"export-secrets": {"no text of the file or the directory --scan names reads as a secret, by the rules of index-secrets.", "that they hold no secret of another form, or that no other copy of them was written."},
}

// checkScopesJa is checkScopes in Japanese, sentence by sentence.
var checkScopesJa = map[string]string{
	"the version of Go this program was built with.":                                                                                 "このプログラムをビルドした Go のバージョン。",
	"that this program is the build you were given; --verify-build checks that.":                                                     "このプログラムが受け取ったビルドそのものであること（--verify-build で確かめられます）。",
	"the SHA-256 of this program is a line of the file given.":                                                                       "このプログラムの SHA-256 が、指定したファイルの行にあること。",
	"that the file is the one its author wrote: receive it another way than the program.":                                            "そのファイル自体が作った人の書いたものであること（プログラムとは別の経路で受け取ってください）。",
	"the build a snapshot records is a line of the file given.":                                                                      "snapshot が記録したビルドが、指定したファイルの行にあること。",
	"that the snapshot was not edited after it was written.":                                                                         "snapshot が書かれたあとに書き換えられていないこと。",
	"whether ATLAS_OFFLINE=1 forbids every connection and every model in this environment.":                                          "この環境で ATLAS_OFFLINE=1 がすべての接続とモデルへの送信を禁じているかどうか。",
	"what a program other than atlas sends.":                                                                                         "atlas 以外のプログラムが送るもの。",
	"where ask, serve and summarize would send a prompt in this environment.":                                                        "この環境で ask・serve・summarize がプロンプトを送る先。",
	"where a --provider given on a command line sends, or that a program of this machine sends nothing elsewhere: nothing is asked.": "コマンドラインの --provider が指定する送信先や、このマシンのプログラムがほかへ送らないこと（何も問い合わせていません）。",
	".atlas/config.json is read and valid.":                                                                                          ".atlas/config.json を読めて、形式が正しいこと。",
	"that its sources are the ones the project needs.":                                                                               "設定したソースがプロジェクトに必要なものであること。",
	"which files of values no source reads.":                                                                                         "どのソースも読まない値のファイル。",
	"what those files set.":                                                                                                          "それらのファイルが設定する値。",
	"that the root of each source is in the project.":                                                                                "各ソースのルートがプロジェクトの中にあること。",
	"anything of the sources: none is read.":                                                                                         "ソースの中身（何も読んでいません）。",
	"which domains read the sources.":                                                                                                "ソースを読むドメイン。",
	"what each domain finds in them.":                                                                                                "各ドメインがソースから何を見つけるか。",
	"whether features are read, and from which sources.":                                                                             "機能を読むかどうかと、どのソースから読むか。",
	"which features the documents name.":                                                                                             "文書がどの機能を挙げているか。",
	"that the source can be listed and lists a document, or what a remote one needs from the environment.":                           "ソースを一覧でき文書があること、またはリモートのソースが環境変数に必要とするもの。",
	"that every document of it can be read, or that a remote service answers: it is not asked.":                                      "すべての文書を読めること、リモートのサービスが応答すること（問い合わせていません）。",
	"which kinds of remote source no source of the configuration is, and how to add one.":                                            "設定のどのソースにもなっていないリモートのソースの種類と、足し方。",
	"that such a source would answer: none is asked.":                                                                                "そのソースが応答すること（問い合わせていません）。",
	"when a remote source was last read.":                                                                                            "リモートのソースを最後に読んだ時刻。",
	"what changed at the service since.":                                                                                             "そのあとサービスで変わったこと。",
	"that Git ignores .atlas/ in this repository.":                                                                                   "このリポジトリで Git が .atlas/ を無視すること。",
	"that no copy of the index was committed before.":                                                                                "以前にインデックスがコミットされていないこと。",
	"that the index loads and builds.":                                                                                               "インデックスを読み込めて、組み立てられること。",
	"that it is up to date with the sources; atlas status says that.":                                                                "ソースに対して最新であること（atlas status で確かめます）。",
	"how many entities come from directories that look like fixtures.":                                                               "fixture らしいディレクトリから来たエンティティの数。",
	"whether those directories are fixtures.":                                                                                        "そのディレクトリが本当に fixture かどうか。",
	"the index file can be read by its owner only.":                                                                                  "インデックスのファイルを所有者だけが読めること。",
	"who can read the sources, or the files atlas export writes.":                                                                    "ソースや atlas export が書いたファイルを誰が読めるか。",
	"no text of the index, of what the run remembers, of .atlas/explorer.html or of the explanations kept reads as a secret: a form the message names, or a word such as password and a value after it.": "インデックス、実行の記憶、.atlas/explorer.html、保存した説明の文に、秘密らしいもの（メッセージに挙げた形か、password などの語と値）がないこと。",
	"that they hold no secret of another form, or what a file atlas export wrote holds; --scan reads such a file.":                                                                                       "ほかの形の秘密情報がないことや、atlas export が書き出したファイルの中身（--scan で読めます）。",
	"whether the index was written by the rules for secrets of this version of atlas.":                                                                                                                   "インデックスを、この版の atlas の秘密の規則で書いたかどうか。",
	"that the rules find every secret: index-secrets names what they do not look for.":                                                                                                                   "規則がすべての秘密を見つけること（規則の対象外の形は index-secrets が挙げます）。",
	"no text of the file or the directory --scan names reads as a secret, by the rules of index-secrets.":                                                                                                "--scan で指定したファイルかディレクトリの文に、index-secrets と同じ規則で秘密らしいものがないこと。",
	"that they hold no secret of another form, or that no other copy of them was written.":                                                                                                               "ほかの形の秘密情報がないことや、ほかに写しが書き出されていないこと。",
}

// scopeOf is what a check assures and what it does not.
func scopeOf(id string) [2]string {
	kind, _, _ := strings.Cut(id, ":")
	return checkScopes[kind]
}

// The words of a grade in Japanese (ADR 0108).
var gradesJa = map[string]string{"ok": "ok", "warning": "注意", "failed": "要対応"}

// A line of doctor that says what a check assures, and its Japanese.
var scopeLine = regexp.MustCompile(`^(\s+)Shows: (.+?) Does not show: (.+)$`)

func scopeLineJa(found []string) string {
	return found[1] + "保証すること：" + scopeJa(found[2]) + "保証しないこと：" + scopeJa(found[3])
}

// scopeJa is what a check assures, or does not, in Japanese.
func scopeJa(sentence string) string {
	if ja, ok := checkScopesJa[sentence]; ok {
		return ja
	}
	return sentence
}

// A destination of the prompts of one command.
type sentTo struct {
	// none, command or external.
	kind string
	// The program or the address, when atlas may name it; empty otherwise.
	to                string
	needsAllowNetwork bool
}

func (s sentTo) json() jsonx.Object {
	var to any
	if s.to != "" {
		to = s.to
	}
	return jsonx.Object{{Key: "kind", Value: s.kind}, {Key: "to", Value: to}, {Key: "needsAllowNetwork", Value: s.needsAllowNetwork}}
}

const nothingLeavesWithout = " Without --allow-network nothing leaves this machine."

// whereAPromptGoes is the line of doctor that says where ask, serve and summarize send a prompt in
// this environment (ADR 0108): its grade, its sentence and the same per command. No value of the
// environment but an address and the name of a provider is said.
func whereAPromptGoes(getenv func(string) string, isOffline bool) (string, string, jsonx.Object) {
	each := func(ask, serve, summarize sentTo) jsonx.Object {
		return jsonx.Object{{Key: "ask", Value: ask.json()}, {Key: "serve", Value: serve.json()}, {Key: "summarize", Value: summarize.json()}}
	}
	all := func(to sentTo) jsonx.Object { return each(to, to, to) }
	claude := sentTo{kind: "command", to: "claude -p", needsAllowNetwork: true}
	const three = "ask, serve and summarize send to: "
	named := getenv(envModelProvider)
	switch {
	case isOffline:
		return "ok", three + "nothing (" + envOffline + "=1).", all(sentTo{kind: "none"})
	case named == "":
		return "warning", "ask and serve send to: the program claude -p of this machine, which sends the prompt off it; summarize sends to: nothing until its command line names a provider." + nothingLeavesWithout,
			each(claude, claude, sentTo{kind: "none"})
	case named == providerFake:
		return "ok", three + "nothing: the fake provider answers on this machine.", all(sentTo{kind: "none"})
	case named == providerCommand && getenv(envModelCommand) == "":
		return "warning", three + "the program claude -p of this machine, which sends the prompt off it." + nothingLeavesWithout, all(claude)
	case named == providerCommand && getenv(envModelLocal) == "1":
		return "warning", three + "the program " + envModelCommand + " names, of this machine, which " + envModelLocal + "=1 says sends nothing off it (not checked). They send to it without --allow-network.",
			all(sentTo{kind: "command"})
	case named == providerCommand:
		return "warning", three + "the program " + envModelCommand + " names, of this machine, counted as sending off it." + nothingLeavesWithout,
			all(sentTo{kind: "command", needsAllowNetwork: true})
	case slices.Contains(modelProviders, named):
		id, address := agenthttp.Planned(named, getenv)
		where := address
		switch {
		case address == "" && named == providerAzure:
			where = "Azure OpenAI at the address " + agenthttp.AzureEndpointVariable + " names (not set)"
		case address == "":
			where = "the provider " + id
		}
		return "warning", three + "off this machine, " + where + "." + nothingLeavesWithout, all(sentTo{kind: "external", to: address, needsAllowNetwork: true})
	}
	return "failed", envModelProvider + " names a provider atlas does not have. Use one of " + strings.Join(modelProviders, ", ") + ".", nil
}

// A line of a SHA256SUMS: a hash and the name of a file.
var sumLine = regexp.MustCompile(`^([0-9a-f]{64}) [ *](.+)$`)

// listedBuild is the name a SHA256SUMS gives a build ("sha256:<hex>"), or empty.
func listedBuild(sums, build string) string {
	hash, ok := strings.CutPrefix(build, "sha256:")
	if !ok {
		return ""
	}
	for _, line := range strings.Split(sums, "\n") {
		if found := sumLine.FindStringSubmatch(strings.TrimRight(line, "\r")); found != nil && found[1] == hash {
			return found[2]
		}
	}
	return ""
}

// buildChecks are the lines of `doctor --verify-build` (ADR 0108): whether this program, and the
// build a snapshot records, are lines of a SHA256SUMS received another way. Files are named by
// their last part.
func buildChecks(cwd, sumsFile, snapshotFile, build string) []check {
	shown := filepath.Base(sumsFile)
	read, err := os.ReadFile(resolve(cwd, sumsFile))
	if err != nil {
		return []check{{id: "build", status: "failed", message: shown + " could not be read."}}
	}
	sums := string(read)
	var out []check
	switch name := listedBuild(sums, build); {
	case build == "":
		out = append(out, check{id: "build", status: "failed", message: "The SHA-256 of this program could not be worked out."})
	case name != "":
		out = append(out, check{id: "build", status: "ok", message: "This program is " + name + " of " + shown + ": " + build})
	default:
		out = append(out, check{id: "build", status: "failed", message: "This program, " + build + ", is not a line of " + shown + "."})
	}
	if snapshotFile == "" {
		return out
	}
	snapshotShown := filepath.Base(snapshotFile)
	recorded := ""
	if text, err := os.ReadFile(resolve(cwd, snapshotFile)); err == nil {
		if parsed, err := jsonx.Parse(string(text)); err == nil {
			if object, ok := parsed.(jsonx.Object); ok {
				if tool, ok := object.Get("tool"); ok {
					if tool, ok := tool.(jsonx.Object); ok {
						if value, ok := tool.Get("build"); ok {
							recorded, _ = value.(string)
						}
					}
				}
			}
		}
	}
	switch name := listedBuild(sums, recorded); {
	case recorded == "":
		out = append(out, check{id: "snapshot-build", status: "failed", message: snapshotShown + " could not be read as a snapshot that records its build."})
	case name != "":
		out = append(out, check{id: "snapshot-build", status: "ok", message: "The snapshot " + snapshotShown + " was written by " + name + " of " + shown + ": " + recorded})
	default:
		out = append(out, check{id: "snapshot-build", status: "failed", message: "The snapshot " + snapshotShown + " records the build " + recorded + ", which is not a line of " + shown + "."})
	}
	return out
}
