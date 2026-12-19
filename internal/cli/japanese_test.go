package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/paritytest"
	"github.com/toshipon/context-atlas/internal/query"
)

func TestTheLanguageOfTheCommandLine(t *testing.T) {
	for name, c := range map[string]struct {
		argv   []string
		locale string
		want   string
	}{
		"nothing says":                {nil, "", "en"},
		"a Japanese locale":           {nil, "ja_JP.UTF-8", "ja"},
		"ja alone":                    {nil, "ja", "ja"},
		"C is English":                {nil, "C.UTF-8", "en"},
		"an unknown language is not":  {nil, "fr_FR.UTF-8", "en"},
		"--lang over the locale":      {[]string{"status", "--lang", "en"}, "ja_JP.UTF-8", "en"},
		"--lang=ja":                   {[]string{"status", "--lang=ja"}, "", "ja"},
		"after -- it is a positional": {[]string{"search", "--", "--lang", "ja"}, "", "en"},
	} {
		if got := languageOf(c.argv, c.locale); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
	// The locale of the process is the first of the three that is set.
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "ja_JP.UTF-8")
	t.Setenv("LANG", "en_US.UTF-8")
	if got := localeOfThisProcess(); got != "ja_JP.UTF-8" {
		t.Errorf("LC_MESSAGES over LANG: %q", got)
	}
	t.Setenv("LC_ALL", "C")
	if got := localeOfThisProcess(); got != "C" {
		t.Errorf("LC_ALL over the others: %q", got)
	}
	// ATLAS_LANG says the language of atlas alone, over the locale (ADR 0096).
	t.Setenv("ATLAS_LANG", "ja")
	if got := localeOfThisProcess(); got != "ja" {
		t.Errorf("ATLAS_LANG over the locale: %q", got)
	}
}

func TestLinesInJapanese(t *testing.T) {
	for given, want := range map[string]string{
		"Indexed 7 of 9 documents":  "9 件の文書のうち 7 件をインデックスしました",
		"No entity matches.":        "一致するエンティティはありません。",
		"3 of 12 matching entities": "一致した 12 件のうち 3 件",
		"error: No .atlas/config.json in the project directory. Run \"atlas init\".":                                                      "エラー: プロジェクトのディレクトリに .atlas/config.json がありません。\"atlas init\" を実行してください。",
		"Run \"atlas --help\" for usage.":                                                                                                 "使い方は \"atlas --help\" で表示できます。",
		"Wrote .atlas/explorer.html":                                                                                                      ".atlas/explorer.html を書き出しました",
		"Entities (4):":                                                                                                                   "エンティティ（4）：",
		"error: --adapter must be one of: filesystem, git":                                                                                "エラー: --adapter には次のどれかを指定してください：filesystem, git",
		"error: --level must be one of recognition, impact":                                                                               "エラー: --level には次のどれかを指定してください：recognition, impact",
		"Since the index was built: 1 document changed, 2 added, 0 removed":                                                               "インデックスを作ってからの変更：変更 1 件、追加 2 件、削除 0 件",
		"error: The index holds a detected secret, at entity e:1 (description). Run \"atlas index\" again.":                               "エラー: インデックスに秘密情報が見つかりました（場所：entity e:1 (description)）。\"atlas index\" をもう一度実行してください。",
		"error: The index holds a detected secret, at claim c:1 (statement) and 2 more. Run \"atlas index\" again.":                       "エラー: インデックスに秘密情報が見つかりました（場所：claim c:1 (statement) ほか 2 件）。\"atlas index\" をもう一度実行してください。",
		"warning: The index was written by other rules for secrets. Run \"atlas index --full\" to write it by these.":                     "警告：インデックスは別の秘密の規則で書かれています。atlas index --full で再 index してください。",
		"error: src:a could not be read to the end (not_found): its root is not there. Check `root` of the source in .atlas/config.json.": "エラー: src:a を最後まで読めませんでした（not_found）：ルートがありません。.atlas/config.json でソースの `root` を確かめてください。",
		// The status of a claim in the words of the table; its statement as the command wrote it (ADR 0106).
		"  claim:x/status [confirmed_fact] Recorded status: accepted.":                        "  claim:x/status [確定した事実] Recorded status: accepted.",
		"  config:a  a  [inference]":                                                          "  config:a  a  [推測]",
		"What depends on decision:adr-0003 (ADR 0003: Backups):":                              "decision:adr-0003（ADR 0003: Backups）に依存しているもの：",
		"  atlas init [--adapter filesystem|git]  Create .atlas/config.json for this project": "  atlas init [--adapter filesystem|git]  このプロジェクトの .atlas/config.json を作る",
		// The kinds of gap and the relationships of an impact in the words of the table (ADR 0096).
		"Gaps: 0 unknown, 2 conflict, 0 insufficient_evidence, 0 stale_evidence, 0 inaccessible_evidence":                  "ギャップ：不明 0 件、矛盾 2 件、確かめられない根拠 0 件、変更された根拠 0 件、読めなくなった根拠 0 件",
		"  2  file:docs/runbook.md  via contradicts (conflict)":                                                            "  2  file:docs/runbook.md  経由：矛盾の関係（矛盾）",
		"  1  resource:a  via part of (confirmed fact); references (inference)":                                            "  1  resource:a  経由：一部の関係（確定した事実）、参照の関係（推測）",
		"error: The name of a project must be 1-64 lower-case letters, digits, - and _, starting with a letter or a digit": "エラー: 案件の名前は、英小文字・数字・-・_ でできた 1〜64 文字にして、英小文字か数字で始めてください",
		"error: --confirmed-only is for --format html, drawio, wiki, snapshot or audit-pack":                               "エラー: --confirmed-only は --format が html・drawio・wiki・snapshot・audit-pack のときだけ使えます",
		"  unknown claim:component:b/2":        "  不明 claim:component:b/2",
		"  conflict claim:config:a/b/conflict": "  矛盾 claim:config:a/b/conflict",
		"something nobody wrote a rule for":    "something nobody wrote a rule for",
	} {
		if got := japaneseLine(given); got != want {
			t.Errorf("%q\n got %q\nwant %q", given, got, want)
		}
	}
}

// What a source wrote is never translated, even when a line of it has the shape of a line
// the command line writes: the lines of a data block pass as they are.
func TestADataBlockIsNotTranslated(t *testing.T) {
	text := strings.Join([]string{"No entity matches.", query.DataOpen, "No entity matches.", "{\"a\":\"Wrote x\"}", query.DataClose, "No entity matches."}, "\n")
	got := strings.Split(newJapanese().say(text), "\n")
	if got[0] != "一致するエンティティはありません。" || got[2] != "No entity matches." || got[3] != "{\"a\":\"Wrote x\"}" || got[5] != "一致するエンティティはありません。" {
		t.Errorf("%q", got)
	}
	// A block that spans two writes is still a block.
	japanese := newJapanese()
	japanese.say(query.DataOpen + "\n")
	if got := japanese.say("No entity matches.\n"); got != "No entity matches.\n" {
		t.Errorf("a block that spans writes: %q", got)
	}
}

// Every invocation the reference was recorded with, replayed in a Japanese locale
// (ja_JP.UTF-8): what is not text for a person is the same bytes as in English. The exit
// code, the index and every file written are the same; what `--json` and `atlas mcp` print is
// the same; text has the same lines, and the lines of a data block are the same. How many of
// the other lines are said in Japanese is counted and pinned.
func TestJapaneseChangesOnlyTheTextForAPerson(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	files, err := filepath.Glob(filepath.Join(paritytest.Root(), "testdata", "parity", "cli", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	invocations, asJSON, lines, said := 0, 0, 0, 0
	unsaid := map[string]int{}
	english := leftInEnglish{}
	for _, file := range files {
		if strings.HasSuffix(file, ".atlas-index.json") {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var steps []step
		if err := json.Unmarshal(data, &steps); err != nil {
			t.Fatal(err)
		}
		project, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		home := t.TempDir()
		for position, s := range steps {
			if s.Kind != "atlas" {
				applyStep(t, project, s)
				continue
			}
			invocations++
			var stdout, stderr strings.Builder
			exitCode := Main(s.Argv, parityIO(project, home, s, &stdout, &stderr, "ja_JP.UTF-8"))
			where := filepath.Base(file) + " step " + strconv.Itoa(position) + " " + strings.Join(s.Argv, " ")
			if exitCode != s.ExitCode {
				t.Errorf("%s: exit %d, want %d", where, exitCode, s.ExitCode)
			}
			if s.IndexSha256 != "" {
				index, err := os.ReadFile(filepath.Join(project, ".atlas", "atlas-index.json"))
				if err != nil || hashOf(string(index)) != s.IndexSha256 {
					t.Errorf("%s: the index written differs", where)
				}
			}
			if s.Written != nil {
				written, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(s.Written.Path)))
				if err != nil || hashOf(string(written)) != s.Written.Sha256 {
					t.Errorf("%s: %s differs", where, s.Written.Path)
				}
			}
			if speaksJSON(s.Argv) {
				asJSON++
				if s.Stdout != nil && s.Argv[0] == "doctor" {
					// What doctor says to a person is in the language of the run; the rest of
					// what it prints is the same (ADR 0141).
					if withoutProse(t, stdout.String()) != withoutProse(t, withThisRuntime(*s.Stdout)) {
						t.Errorf("%s: what it prints as JSON differs in Japanese beyond its prose", where)
					}
					continue
				}
				if (s.Stdout != nil && stdout.String() != withThisRuntime(*s.Stdout)) || (s.Stdout == nil && hashOf(stdout.String()) != s.StdoutSha256) {
					t.Errorf("%s: what it prints as JSON differs in Japanese", where)
				}
				continue
			}
			pairs := [][2]string{{withThisRuntime(s.Stderr), stderr.String()}}
			if s.Stdout != nil {
				pairs = append(pairs, [2]string{withThisRuntime(*s.Stdout), stdout.String()})
			}
			english.scan(t, where, stderr.String()+"\n"+stdout.String())
			for _, pair := range pairs {
				english, japanese := strings.Split(pair[0], "\n"), strings.Split(pair[1], "\n")
				if len(english) != len(japanese) {
					t.Errorf("%s: %d lines in English, %d in Japanese", where, len(english), len(japanese))
					continue
				}
				inBlock := false
				for i, line := range english {
					switch {
					case line == query.DataOpen || line == query.DataClose || inBlock:
						if japanese[i] != line {
							t.Errorf("%s: a line of a data block changed: %q", where, japanese[i])
						}
						if line == query.DataOpen || line == query.DataClose {
							inBlock = line == query.DataOpen
						}
					case strings.TrimSpace(line) != "":
						lines++
						if japanese[i] != line {
							said++
						} else {
							unsaid[regexp.MustCompile(`\d+`).ReplaceAllString(line, "N")]++
						}
					}
				}
			}
		}
	}
	type count struct {
		shape string
		times int
	}
	var left []count
	for shape, times := range unsaid {
		left = append(left, count{shape, times})
	}
	sort.Slice(left, func(i, j int) bool {
		return left[i].times > left[j].times || left[i].times == left[j].times && left[i].shape < left[j].shape
	})
	for _, c := range left[:min(15, len(left))] {
		t.Logf("not said in Japanese, %d times: %.120s", c.times, c.shape)
	}
	t.Logf("%d invocations, %d of them JSON; %d of %d lines of text said in Japanese", invocations, asJSON, said, lines)
	if invocations < 1500 || asJSON < 100 {
		t.Errorf("only %d invocations, %d of them JSON, were replayed", invocations, asJSON)
	}
	// Nothing the command line says in its own voice is left in English (ADR 0070).
	english.report(t)
	same := struct{ Lines, Said int }{lines, said}
	// 4144 lines before ADR 0023: a search finds more entities through what their parts say, and
	// prints a line for each. 4162 before ADR 0048: the help lists ask and serve, in four runs.
	// 4170 and 1609 before ADR 0057: the AWS fixture's records of decisions, issues and conflicts
	// are listed by inspect, search and context, as records, not in the voice of the command line.
	// 4972 before ADR 0059: the AWS fixture's table of risks is listed as records too.
	// 1605 before ADR 0070: the errors of the parser, of a broken configuration or index and of
	// a source that could not be read, and the walk impact cut, are said in Japanese.
	// 5144 and 1615 before ADR 0073: the help lists hooks, in four runs. 5148 before ADR 0074: a
	// search leaves out the hits far below the best, and lists fewer records. 5096 and 1619
	// before ADR 0075: a context holds half the budget, so lists fewer records, and begins with
	// what it comes to, in lines of its own voice.
	// 4678 and 1900 before ADR 0062: init, status and doctor say how to list the features, 79
	// lines, each said in Japanese.
	// 4757 and 1979 before ADR 0063: impact says its counts, a heading for each kind, whether a
	// test is recorded and how to resolve each reason, and lists what a resource implements and
	// the package of a file.
	// 4939 before ADR 0065: what the README of a directory of the research fixture says it is
	// for is listed as a record.
	// 4949 and 2088 before ADR 0071: doctor says whether the run is offline and what model the
	// environment names, in two lines of every run of it.
	// 5107 and 2246 before ADR 0078: the help lists sync, in four runs.
	// 5111 before ADR 0081: what the files of TypeScript of the code fixture declare is listed
	// as records.
	// 5124 and 2250 before ADR 0084: impact says what bears on the change and folds the settings
	// of a resource, and its lines of dependents name their relationships in Japanese.
	// 5138 and 2429 before ADR 0085: a context of a fixture, whose sources cost less to read
	// whole, lists them instead of its records; status counts what was not analysed apart; and
	// the labels of the quiz are said in Japanese.
	// 3723 and 2854 before ADR 0083: the help lists projects and --project, in four runs.
	// 3731 and 2862 before ADR 0095: the sections of documents are recorded by default, so
	// search, context and status list them, and a context of the research fixture finds them
	// where it found nothing; a heading is what a source says and is not translated.
	// 3857 and 2962 before ADR 0098: a context of 300 tokens holds its first seed, a record of
	// the source, in two runs, and a search says which words it found through the vocabulary,
	// in two runs.
	// 2964 before ADR 0096: the 136 gaps a context and an impact list say their kinds in Japanese.
	// 3861 and 3100 before ADR 0102: search and context read the words of the texts behind the
	// evidence, and H1, which the protocol of the research fixture names in its text, is found.
	// 3917 and 3139 before ADR 0108: each line of doctor is followed by what it assures, said in
	// Japanese, and its grade is said in Japanese.
	// 4474 and 3717 before ADR 0109: the help lists atlas diff, in four runs.
	// 4478 and 3721 before ADR 0095, decision 6: atlas init turns features on, so status no
	// longer says how to, in twelve runs. ADR 0099, decision 5: explore says in a line of its own
	// how many quotes were withheld for what their lines may hold, in one run.
	// 4467 and 3710 before ADR 0107: impact names what it lists by its path, number and title or
	// name, starts from what a file declares and says the imports that were not analysed in one line.
	// 4373 and 3623 before ADR 0105: a question that asks why says the value and the reason on two
	// lines.
	// 3625 before ADR 0106: the status of a claim, an entity, a relationship and a connection is
	// said in the words of the table, and the status of the provenance of an entity.
	// 4375 and 3824 before ADR 0112: status says the unit of what is open, a line in 28 runs.
	// 4403 and 3852 before ADR 0151: a context the budget cut names the records it could not hold
	// on a line of its own, in four runs.
	// 4407 before ADR 0152: search ranks a part of a document below a decision, a setting and a
	// document, so the headings of an ADR fall far below the best and are left out, and a
	// heading that was the best no longer leaves out the documents next to it, in nine runs.
	// 4400 before comparing the weak-hit share on printed millesimal scores: a hit that sat on
	// the 0.1 boundary (Math.log vs jsmath.Log by 1 ULP) is kept again, four more lines in
	// search listings, still not translated.
	// 4404 and 3856 before ADR 0171: inspect of a configuration says its reason, or that none is
	// recorded, in a line of its own in 24 runs.
	// 4428 and 3880 before ADR 0141: a hit of search is said with its status in the words of the table,
	// and a sentence an extractor wrote in context and impact is said by its pattern.
	// 4428 and 4052 before ADR 0142: impact says what is proposed besides what was decided.
	// 4438 and 4062 before ADR 0143: doctor says which kinds of remote source are not connected,
	// and the help lists --version.
	// 4544 and 4168 before status counted the decisions and the proposals, in 28 runs.
	// 4572 and 4196 before ADR 0176: a context says what answers and each conflict in a line of
	// its own instead of their IDs, 118 more lines, every one said in Japanese.
	// 4690 and 4314 before ADR 0182: a context whose sources cost less to read whole lists its
	// records as at any other budget, then the documents, and a disagreement among its gaps is
	// said by its sentence; 2076 more lines, 14 of them records not translated.
	// 6766 and 6376 before ADR 0099, decision 8: doctor says which rules for secrets wrote the index
	// (secret-rules) in 28 runs, and index says where it redacted in a line of its own, both said in
	// Japanese; the line of how many were redacted no longer keeps "(see --json for where)" in English.
	// 6795 and 6406 before the ninth interviews: impact names the nearest tests to look at first,
	// each with why, two more lines, both said in Japanese.
	// 6797 and 6408 before ADR 0187: the help lists atlas decisions, in four runs, said in Japanese.
	// 6801 and 6412 before ADR 0189: status --verify says how much evidence no hash can verify, and
	// inspect says it of one it lists, both said in Japanese: one line more, and one that was not.
	// 6802 and 6414 before ADR 0191: the help lists atlas rules, in four runs, said in Japanese.
	if want := (struct{ Lines, Said int }{6806, 6418}); same != want {
		t.Errorf("lines of text, and those said in Japanese: %+v, want %+v", same, want)
	}
}

func TestWhatSpeaksJSON(t *testing.T) {
	for argv, want := range map[string]bool{
		"search x --json":        true,
		"--json status":          true,
		"mcp":                    true,
		"status":                 false,
		"search mcp":             false,
		"search -- --json":       false,
		"context why --seed a":   false,
		"quiz answer q a --json": true,
	} {
		if got := speaksJSON(strings.Fields(argv)); got != want {
			t.Errorf("%q: %v, want %v", argv, got, want)
		}
	}
}

// Every command has its summary in Japanese: a command added or reworded without one fails here.
func TestEveryCommandIsSummarizedInJapanese(t *testing.T) {
	for _, command := range commands {
		if _, ok := japaneseSummaries[command.summary]; !ok {
			t.Errorf("atlas %s: no Japanese for %q", command.name, command.summary)
		}
	}
	if len(japaneseSummaries) != len(commands) {
		t.Errorf("%d summaries in Japanese for %d commands", len(japaneseSummaries), len(commands))
	}
}

// withoutProse is what doctor --json prints, without the sentences of its checks.
func withoutProse(t *testing.T, printed string) string {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(printed), &document); err != nil {
		t.Fatalf("doctor --json: %q", printed)
	}
	checks, _ := document["checks"].([]any)
	for _, check := range checks {
		for _, key := range []string{"message", "assures", "doesNotAssure"} {
			delete(check.(map[string]any), key)
		}
	}
	shown, _ := json.Marshal(document)
	return string(shown)
}
