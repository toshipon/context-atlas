package cli

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/agenthttp"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// ---------------------------------------------------------------------------------------------
// What a dry run would send, as a sheet to approve (ADR 0072)
// ---------------------------------------------------------------------------------------------

// destinationOf says where a provider sends a prompt. Nothing of a key, a path of the machine or
// an address's path is in it.
func destinationOf(provider agent.Provider) string {
	if said, ok := provider.(interface{ Destination() string }); ok {
		return said.Destination()
	}
	if !provider.Capabilities().Network {
		return "nothing off this machine (" + provider.ProviderID() + ")"
	}
	return "the provider " + provider.ProviderID()
}

// plannedProvider stands for a provider of the network that a dry run names without the
// credentials it would send with (ADR 0085). It asks nothing.
type plannedProvider struct{ id, destination, kind string }

func (p plannedProvider) ProviderID() string { return p.id }

func (p plannedProvider) Capabilities() agent.Capabilities { return agent.Capabilities{Network: true} }

func (p plannedProvider) Generate(context.Context, agent.Request) (string, error) {
	return "", errors.New("a dry run sends nothing")
}

// Destination is the address a prompt would go to, or what would name it.
func (p plannedProvider) Destination() string {
	if p.destination != "" {
		return p.destination
	}
	if p.kind == providerAzure {
		return "Azure OpenAI, at the address " + agenthttp.AzureEndpointVariable + " names (not set)"
	}
	return "the provider " + p.id
}

// The words of a sheet, in the language of the run.
var sheetWords = map[string]map[string]string{
	"en": {
		"title":   "# What atlas would send to a model",
		"outside": "Forms no rule looks for may be in it (a value split over two lines, a short string with no label near it): look at the text before it is sent. A line marked ⟵ is such a string.",
		"mark":    "a short string alone on its line; look at it (the mark is not sent)",
		"command": "Command", "planned": "Planned at", "provider": "Provider",
		"destination": "Sent to", "question": "Question", "sources": "Sources whose text may be sent", "totals": "What would be sent",
		"files": "files", "ranges": "ranges of lines", "tokens": "tokens, about", "source": "Source", "file": "File", "lines": "Lines",
		"notSent":  "Not sent, because the source did not opt in",
		"body":     "## The text that would be sent\n\nAs it would be sent, after the judgment of secrets: a line it left out is empty. Of a source of this machine only.",
		"remote":   "Its text is not repeated here: the source is not of this machine.",
		"excerpts": "excerpts", "none": "Nothing would be sent.",
		"after": "Nothing was sent to make this sheet. Only the lines listed here, of the sources listed here, would be sent, and only by the same command given --allow-network. " +
			"What a run sends and what comes back is written to .atlas/summarize-log/.",
		"stop": "To stop it: do not give --allow-network; set ATLAS_OFFLINE=1 in the environment, which refuses every connection and every model; or remove \"agentExtraction\" from a source in .atlas/config.json.",
	},
	"ja": {
		"title":   "# モデルに送る内容（atlas の試行）",
		"outside": "規則の対象外の形（2 行に分かれた値、ラベルのない短い文字列など）が含まれうる。送る前に本文を目で確認を。⟵ の印の行がそうした文字列です。",
		"mark":    "孤立した短い英数字。目で確認を（印は送りません）",
		"command": "コマンド", "planned": "作成日時", "provider": "プロバイダ",
		"destination": "送信先", "question": "質問", "sources": "本文を送ってよいソース", "totals": "送る量",
		"files": "ファイル", "ranges": "行の範囲", "tokens": "トークン（概算）", "source": "ソース", "file": "ファイル", "lines": "行",
		"notSent":  "送らないもの（ソースが許可していない）",
		"body":     "## 送る本文\n\n秘密の判定を通したあとの、送るとおりの本文です。除いた行は空にしています。このマシンのソースだけを載せます。",
		"remote":   "本文はここに載せません。このマシンのソースではありません。",
		"excerpts": "件の抜粋", "none": "送るものはありません。",
		"after": "この資料を作るために何も送っていません。送るのは、ここに挙げたソースの、ここに挙げた行だけです。送るのは同じコマンドに --allow-network を付けたときだけです。" +
			"送った内容と返ってきた内容は .atlas/summarize-log/ に記録します。",
		"stop": "止めるには：--allow-network を付けない。環境変数 ATLAS_OFFLINE=1 を設定する（すべての接続とモデルへの送信を拒否します）。.atlas/config.json でソースの \"agentExtraction\" を外す。",
	},
}

// approvalSheet is the Markdown of what a dry run would send: when it was planned, by which
// provider and to where, and every file with the lines of it, merged.
//
// With local set, the sheet also holds the text of every excerpt of a source local says of, as it
// would be sent: the lines the judgment of secrets left out are empty (ADR 0099, decision 8). The
// text of any other source is not repeated in a file.
func approvalSheet(language, command, plannedAt string, provider agent.Provider, question string, sources []string, excerpts []agent.Excerpt, notOptedIn map[string]int, leftOut []leftOutLines, tokens int, local func(source string) bool) string {
	words := sheetWords[language]
	if words == nil {
		words = sheetWords["en"]
	}
	destination := destinationOf(provider)
	if language == "ja" {
		// Said as the command line says it (japanese.go).
		destination = strings.TrimPrefix(japaneseLine("Sent to: "+destination), "送信先：")
	}
	type place struct{ source, path string }
	var order []place
	ranges := map[place][][2]int{}
	for _, excerpt := range excerpts {
		at := place{excerpt.SourceID, excerpt.Path}
		if _, known := ranges[at]; !known {
			order = append(order, at)
		}
		ranges[at] = append(ranges[at], [2]int{excerpt.Start, excerpt.End})
	}
	lines := []string{
		words["title"], "",
		"> " + words["outside"], "",
		"- " + words["command"] + ": `" + command + "`",
		"- " + words["planned"] + ": " + plannedAt,
		"- " + words["provider"] + ": " + provider.ProviderID(),
		"- " + words["destination"] + ": " + destination,
	}
	if question != "" {
		lines = append(lines, "- "+words["question"]+": "+strings.ReplaceAll(question, "\n", " "))
	}
	lines = append(lines, "- "+words["sources"]+": "+strings.Join(sources, ", "))
	count := 0
	var rows []string
	for _, at := range order {
		merged := mergeRanges(ranges[at])
		count += len(merged)
		shown := make([]string, len(merged))
		for i, r := range merged {
			shown[i] = number(r[0]) + "-" + number(r[1])
		}
		rows = append(rows, "| "+at.source+" | "+strings.ReplaceAll(at.path, "|", "\\|")+" | "+strings.Join(shown, ", ")+" |")
	}
	lines = append(lines, "- "+words["totals"]+": "+number(len(order))+" "+words["files"]+", "+number(count)+" "+words["ranges"]+", "+number(tokens)+" "+words["tokens"], "")
	if len(rows) == 0 {
		lines = append(lines, words["none"])
	} else {
		lines = append(lines, "| "+words["source"]+" | "+words["file"]+" | "+words["lines"]+" |", "| --- | --- | --- |")
		lines = append(lines, rows...)
	}
	if local != nil && len(excerpts) > 0 {
		lines = append(lines, "", words["body"], "")
		for _, excerpt := range excerpts {
			lines = append(lines, "### "+excerpt.SourceID+" "+excerpt.Path+" "+words["lines"]+" "+number(excerpt.Start)+"-"+number(excerpt.End), "")
			if !local(excerpt.SourceID) {
				lines = append(lines, words["remote"], "")
				continue
			}
			lines = append(lines, "````text")
			for _, line := range excerpt.Lines {
				if lonelyString(line) {
					line += "  ⟵ " + words["mark"]
				}
				lines = append(lines, line)
			}
			lines = append(lines, "````", "")
		}
	}
	if len(notOptedIn) > 0 {
		lines = append(lines, "", words["notSent"]+":", "")
		for _, source := range sortedKeys(notOptedIn) {
			lines = append(lines, "- "+source+": "+number(notOptedIn[source])+" "+words["excerpts"])
		}
	}
	if len(leftOut) > 0 {
		said := leftOutSaid(language)
		lines = append(lines, "", said["title"], "", "| "+words["source"]+" | "+words["file"]+" | "+words["lines"]+" | "+said["why"]+" |", "| --- | --- | --- | --- |")
		for _, left := range leftOut {
			shownLines := left.lines(language)
			if left.start != 0 {
				shownLines = number(left.start) + "-" + number(left.end)
			}
			lines = append(lines, "| "+left.source+" | "+strings.ReplaceAll(left.path, "|", "\\|")+" | "+shownLines+" | "+left.why(language)+" |")
		}
	}
	lines = append(lines, "", words["after"], "", words["stop"], "")
	return strings.Join(lines, "\n")
}

// lonelyString says whether a line is a string alone that no rule takes for a secret and that may
// be one: fewer than 24 letters and digits and nothing else, with a digit or a capital after the
// first letter (`Xk9pQ2Lm`, not `Overview`). A sheet marks it to be looked at (ADR 0099, decision 9).
func lonelyString(line string) bool {
	word := strings.TrimSpace(line)
	if word == "" || len(word) >= 24 {
		return false
	}
	mixed := false
	for i, r := range word {
		switch {
		case r >= '0' && r <= '9':
			mixed = true
		case r >= 'A' && r <= 'Z':
			mixed = mixed || i > 0
		case r >= 'a' && r <= 'z':
		default:
			return false
		}
	}
	return mixed
}

// mergeRanges sorts ranges of lines and joins those that overlap or touch.
func mergeRanges(ranges [][2]int) [][2]int {
	sorted := slices.Clone(ranges)
	slices.SortFunc(sorted, func(x, y [2]int) int { return x[0] - y[0] })
	var out [][2]int
	for _, r := range sorted {
		if last := len(out) - 1; last >= 0 && r[0] <= out[last][1]+1 {
			out[last][1] = max(out[last][1], r[1])
			continue
		}
		out = append(out, r)
	}
	return out
}

// writeReport writes a sheet where --report says, and returns how to name the file: as the
// caller gave it when it is under where they are, by its last part otherwise.
func writeReport(in input, sheet string) (string, *core.Failure) {
	given, _ := in.arguments.value("report")
	file := resolve(in.io.Cwd, given)
	shown := given
	if inside, err := filepath.Rel(in.io.Cwd, file); filepath.IsAbs(given) || err != nil || strings.HasPrefix(inside, "..") {
		shown = filepath.Base(file)
	}
	if err := writeWhole(file, sheet); err != nil {
		return "", fail("write_failed", "Could not write "+shown+": the target must be a file")
	}
	return shown, nil
}

// reportOption checks --report: it is for a dry run only, since a sheet is read before anything
// is sent.
func reportOption(in input, dryRun bool) (bool, *core.Failure) {
	_, given := in.arguments.value("report")
	if given && !dryRun {
		return false, fail(usage, "--report is for --dry-run: the sheet is read before anything is sent")
	}
	return given, nil
}

// Why lines of evidence were left out of what a dry run would send (ADR 0109).
const (
	leftOutWithheld   = "withheld"
	leftOutNotOptedIn = "not_opted_in"
	// A text that holds a word that suggests a secret (ADR 0099, decision 5), or a line that
	// reads as an instruction to a model (ADR 0109, decision 6).
	leftOutSecretWord  = "secret_like_word"
	leftOutInstruction = "instruction_like"
	// A line that no rule takes for a secret but that is near a word of one, or next to a line left
	// out for one: to be looked at, and not sent (ADR 0099, decision 8).
	leftOutReview = "needs_review"
	// A line that quotes what a person said, naming them (the ninth interviews).
	leftOutRemark = "a_persons_words"
)

// leftOutLines are lines of a document left out of what would be sent, and why. Never their text.
type leftOutLines struct {
	source, path, reason string
	// The lines, or 0 for the whole document.
	start, end int
	// For lines withheld, the lines of the claims that withhold them.
	withheldAt [][2]int
	// For lines left out for a secret or to look at, the word or the rule they were left out for:
	// never their text (ADR 0099, decision 9).
	word string
}

// lines is the lines left out, as a reader is shown them.
func (l leftOutLines) lines(language string) string {
	if l.start == 0 {
		return leftOutSaid(language)["whole"]
	}
	return "lines " + number(l.start) + "-" + number(l.end)
}

// why is the reason, with the lines that withhold.
func (l leftOutLines) why(language string) string {
	said := leftOutSaid(language)
	if l.word != "" && language == "ja" {
		return said[l.reason] + "：" + l.word
	}
	if l.word != "" {
		return said[l.reason] + " (" + l.word + ")"
	}
	if l.reason != leftOutWithheld || len(l.withheldAt) == 0 {
		return said[l.reason]
	}
	return strings.ReplaceAll(said["withheldAt"], "{lines}", rangesText(l.withheldAt))
}

func rangesText(ranges [][2]int) string {
	shown := make([]string, len(ranges))
	for i, r := range ranges {
		shown[i] = number(r[0]) + "-" + number(r[1])
	}
	return strings.Join(shown, ", ")
}

func leftOutSaid(language string) map[string]string {
	if said := leftOutWords[language]; said != nil {
		return said
	}
	return leftOutWords["en"]
}

func leftOutOf(locator core.Locator, reason string) leftOutLines {
	left := leftOutLines{source: locator.SourceID, path: locator.Path, reason: reason}
	if locator.Lines != nil {
		left.start, left.end = locator.Lines.Start, locator.Lines.End
	}
	return left
}

// mergedLeftOut is what was left out, by reason, source and file, the lines merged: a whole
// document left out is said once.
func mergedLeftOut(left []leftOutLines) []leftOutLines {
	type place struct{ source, path, reason, word string }
	var order []place
	ranges := map[place][][2]int{}
	at := map[place][][2]int{}
	whole := map[place]bool{}
	for _, l := range left {
		p := place{l.source, l.path, l.reason, l.word}
		if _, known := ranges[p]; !known {
			order = append(order, p)
			ranges[p] = nil
		}
		if l.start == 0 {
			whole[p] = true
		} else {
			ranges[p] = append(ranges[p], [2]int{l.start, l.end})
		}
		at[p] = append(at[p], l.withheldAt...)
	}
	slices.SortStableFunc(order, func(x, y place) int {
		return strings.Compare(x.reason+"\x00"+x.source+"\x00"+x.path+"\x00"+x.word, y.reason+"\x00"+y.source+"\x00"+y.path+"\x00"+y.word)
	})
	var out []leftOutLines
	for _, p := range order {
		withheldAt := mergeRanges(at[p])
		if whole[p] {
			out = append(out, leftOutLines{source: p.source, path: p.path, reason: p.reason, withheldAt: withheldAt, word: p.word})
			continue
		}
		for _, r := range mergeRanges(ranges[p]) {
			out = append(out, leftOutLines{source: p.source, path: p.path, reason: p.reason, start: r[0], end: r[1], withheldAt: withheldAt, word: p.word})
		}
	}
	return out
}

func leftOutJSON(left []leftOutLines) []any {
	out := []any{}
	for _, l := range left {
		var start, end any
		if l.start != 0 {
			start, end = l.start, l.end
		}
		entry := jsonx.Object{{Key: "sourceId", Value: l.source}, {Key: "path", Value: l.path}, {Key: "start", Value: start}, {Key: "end", Value: end}, {Key: "reason", Value: l.reason}}
		if l.word != "" {
			entry = append(entry, jsonx.Member{Key: "word", Value: l.word})
		}
		if len(l.withheldAt) > 0 {
			lines := []any{}
			for _, r := range l.withheldAt {
				lines = append(lines, jsonx.Object{{Key: "start", Value: r[0]}, {Key: "end", Value: r[1]}})
			}
			entry = append(entry, jsonx.Member{Key: "withheldAt", Value: lines})
		}
		out = append(out, entry)
	}
	return out
}

// The words of the part of a sheet that names what was left out.
var leftOutWords = map[string]map[string]string{
	"en": {
		"title": "Lines left out, with the reason; their text is not shown:", "why": "Why", "whole": "whole file",
		leftOutWithheld: "value withheld (sensitive)", "withheldAt": "value withheld on lines {lines} (sensitive)",
		leftOutNotOptedIn: "source without agentExtraction",
		leftOutSecretWord: "holds a word or a form that suggests a secret", leftOutInstruction: "reads as an instruction to a model",
		leftOutReview: "near a word of a secret; needs a look, not sent",
		leftOutRemark: "quotes what a person said; not evidence",
	},
	"ja": {
		"title": "除いた行（理由つき。本文は表示しません）：", "why": "理由", "whole": "ファイル全体",
		leftOutWithheld: "値を伏せている（sensitive）", "withheldAt": "{lines} 行で値を伏せている（sensitive）",
		leftOutNotOptedIn: "agentExtraction のないソース",
		leftOutSecretWord: "secret らしい語か形を含む", leftOutInstruction: "モデルへの指示らしい文を含む",
		leftOutReview: "秘密の語に近いため要確認（送りません）",
		leftOutRemark: "人の発言の引用（根拠にしません）",
	},
}

// notToSend is why a text read behind evidence is not sent to a model, or empty: it holds a word
// that suggests a secret, or a line that reads as an instruction to a model.
func notToSend(text string) string {
	switch {
	case heldText(text):
		return leftOutSecretWord
	case agent.ReadsAsInstruction(text):
		return leftOutInstruction
	}
	return ""
}
