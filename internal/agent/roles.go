package agent

import (
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// ---------------------------------------------------------------------------------------------
// What a part of a document is for (ADR 0029)
//
// The explanations of the whole (the project, the architecture) are planned by what a part of
// a document is for, not by the order of the records: a README at the top of a repository, a
// section that gives an overview, the scope and the users of a requirements document, a list of
// features, the overall structure in a design document. A role is read from the path of the
// file and from the headings, never from the text, and the parts are taken from many documents
// in turn, so that no one document fills a prompt.
// ---------------------------------------------------------------------------------------------

var (
	// A heading that gives the overview of what a document is about.
	overviewHeading = jstext.MustCompile(`概要|目的|はじめに|全体像|overview|purpose|introduction|about|summary|goals?\b`, "i")
	// The scope and the users of a system.
	scopeHeading = jstext.MustCompile(`対象|範囲|スコープ|利用者|ユーザ|業務|scope|users?(?:\s|$)|personas?|actors?|audience`, "i")
	// Words of how a repository of documents or code is built and kept, in a sentence or a
	// quote (ADR 0033).
	upkeepText = jstext.MustCompile(`pandoc|docx|sharepoint|markdown\s*から|から\s*markdown|自動生成|ビルド|\bmake\s+[a-z]+|npm run|pnpm |github actions|リポジトリの構成|文書の生成|書き出す|書き出し|render(ed|s)? (the )?(documents|docs)`, "i")
	// Words that say what a service is: a sentence that holds one says what the service is.
	serviceText = jstext.MustCompile(`サービス|アプリ|システム|プラットフォーム|\bservice\b|\bapp\b|\bapplication\b|\bplatform\b`, "i")
	// A sentence that says what a document is, not what the feature does (ADR 0034).
	documentSentence = jstext.MustCompile(`この文書|本文書|当文書|これらの文書|この文書群|本書は|この要件定義書|この設計書|要件定義書は|設計書は|文書群は|this document|these documents|the documents? (describes?|defines?|specif)`, "i")
	// What a system does not do: a summary says it, and among many users' sections it was lost.
	outOfScopeHeading = jstext.MustCompile(`対象外|範囲外|スコープ外|out of scope|non-goals?`, "i")
	// A list of what a system can do.
	featureHeading = jstext.MustCompile(`機能一覧|主要機能|機能概要|提供機能|機能|features?|capabilities|functions`, "i")
	// The use cases of a system: what a user does with it.
	useCaseHeading = jstext.MustCompile(`ユースケース|利用シーン|use cases?|scenarios?|user stories`, "i")
	// The main flows.
	flowHeading = jstext.MustCompile(`流れ|フロー|シナリオ|ユースケース|flows?\b|use cases?|scenarios?|journeys?`, "i")
	// The structure of the whole.
	structureHeading = jstext.MustCompile(`全体|システム構成|構成図|構成概要|アーキテクチャ|概要|コンポーネント|architecture|overview|structure|components?|topology`, "i")
	// Where requests enter and how the parts reach one another.
	edgeHeading = jstext.MustCompile(`ネットワーク|エッジ|入口|通信|接続|認証|ゲートウェイ|network|edge|ingress|gateway|connectivity|identity|authentication`, "i")
	// A requirements document.
	requirementsDocument = jstext.MustCompile(`要件|要求|requirements?|specification|spec\b|prd\b`, "i")
	// A design document.
	designDocument = jstext.MustCompile(`設計|構成|アーキテクチャ|design|architecture|structure`, "i")
	// A document of the whole system rather than of one feature.
	systemDocument = jstext.MustCompile(`システム|全体|基盤|インフラ|構成|アーキテクチャ|ネットワーク|認証|セキュリティ|監視|system|overall|platform|infrastructure|architecture|network|security|identity|monitoring|observability`, "i")
	// A decision record, and the part of it that says what was decided.
	decisionDocument = jstext.MustCompile(`(^|/)(adr|decisions?)(/|$)`, "i")
	decisionHeading  = jstext.MustCompile(`決定|decision`, "i")
	readmeFile       = jstext.MustCompile(`(^|/)readme(\.[a-z]+)?$`, "i")
	// How a repository itself is built, laid out and kept: how to render its documents, set it
	// up, contribute to it. A summary of what the service is has no use for it.
	upkeepHeading = jstext.MustCompile(`使い方|使用方法|ビルド|生成方法|変換方法|環境構築|セットアップ|インストール|開発環境|開発手順|開発方法|更新方法|更新手順|編集方法|書き方|執筆|公開方法|公開手順|フォルダ構成|ディレクトリ構成|ファイル構成|リポジトリ構成|貢献|ライセンス|usage|how to use|build|setup|set up|install|getting started|development|contributing|license|folder structure|directory structure|repository structure|repository layout|tooling|publishing`, "i")
)

// part is a section of a document, as the planner places it.
type part struct {
	entity   *core.Entity
	evidence string
	sourceID string
	path     string
	// The first and last line of the section.
	start, end int
	// Headings from the title down to this one: 1 for the title of a document.
	depth int
}

// heading is the heading of a part, and title the headings above it, with it.
func (s part) heading() string { return s.entity.Name }
func (s part) title() string   { return s.entity.Description }

// parts are the sections of the index, in the order of their files and lines.
func (p *planner) parts() []part {
	var out []part
	for _, entity := range p.sections {
		evidenceID := p.firstEvidence(entity.ID)
		resolved := p.graph.Evidence(evidenceID)
		if resolved == nil {
			continue
		}
		locator := resolved.Record.Locator
		start, end := 1, 1
		if locator.Lines != nil {
			start, end = locator.Lines.Start, locator.Lines.End
		}
		out = append(out, part{entity: entity, evidence: evidenceID, sourceID: locator.SourceID, path: locator.Path,
			start: start, end: end, depth: strings.Count(entity.Description, " › ") + 1})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].sourceID != out[j].sourceID {
			return jstext.Less(out[i].sourceID, out[j].sourceID)
		}
		if out[i].path != out[j].path {
			return jstext.Less(out[i].path, out[j].path)
		}
		return out[i].start < out[j].start
	})
	return out
}

// upkeep says whether a part, or a part it lies under, is about how the repository itself is
// built and kept. The title of a document is not read for it: a part is.
func (s part) upkeep() bool {
	headings := strings.Split(s.title(), " › ")
	for _, heading := range headings[1:] {
		if upkeepHeading.MatchString(heading) {
			return true
		}
	}
	return false
}

// opening is how many lines a document's title part has before its first part, or 0 when it
// has none: the title and the paragraph under it, without what the parts say.
func opening(parts []part, at int) int {
	for _, next := range parts[at+1:] {
		if next.sourceID != parts[at].sourceID || next.path != parts[at].path {
			break
		}
		if next.start > parts[at].start {
			return next.start - parts[at].start
		}
	}
	return 0
}

// directoryDepth is how many directories a file lies under.
func directoryDepth(path string) int { return strings.Count(path, "/") }

// baseName is the name of a file without its directories.
func baseName(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

// atTop says whether a file is a README at the root of a source or of a repository in it.
func atTop(path string) bool { return readmeFile.MatchString(path) && directoryDepth(path) <= 1 }

// picker takes parts and other evidence for one task: once each, never lines that another of
// its pieces shows already, at most a share of the task from one file.
type picker struct {
	p      *planner
	wanted []Wanted
	// The file and the lines each wanted piece shows.
	spans   []span
	perFile map[string]int
	most    int
	// Pieces the task takes, at most.
	capacity int
}

type span struct {
	file       string
	start, end int
}

func (p *planner) picker(perFile int) *picker {
	return &picker{p: p, perFile: map[string]int{}, most: perFile, capacity: p.options.MaxExcerpts}
}

func (k *picker) full() bool { return len(k.wanted) >= k.capacity }

// take adds a piece of evidence, showing lines of it from its first (0 for as many as an excerpt
// shows), unless the task is full, the file has its share (when capped) or the lines are shown
// already. A piece that shows the lines of pieces taken before takes the place of the first of
// them, and the others are let go. It says whether it was added.
func (k *picker) take(evidenceID, label string, lines int, capped bool) bool {
	resolved := k.p.graph.Evidence(evidenceID)
	if evidenceID == "" || resolved == nil {
		return false
	}
	locator := resolved.Record.Locator
	file := locator.SourceID + "\n" + locator.Path
	start, end := 1, MaxExcerptLines
	if locator.Lines != nil {
		start, end = locator.Lines.Start, locator.Lines.End
	}
	shown := MaxExcerptLines
	if lines > 0 {
		shown = min(shown, lines)
	}
	end = min(end, start+shown-1)
	var within []int
	for i, other := range k.spans {
		if k.wanted[i].EvidenceID == evidenceID || (other.file == file && other.start <= start && end <= other.end) {
			return false
		}
		if other.file == file && start <= other.start && other.end <= end {
			within = append(within, i)
		}
	}
	if len(within) == 0 && (k.full() || (capped && k.perFile[file] >= k.most)) {
		return false
	}
	piece, place := Wanted{EvidenceID: evidenceID, Label: label, Lines: lines}, span{file, start, end}
	if len(within) == 0 {
		k.wanted, k.spans = append(k.wanted, piece), append(k.spans, place)
		k.perFile[file]++
		return true
	}
	k.wanted[within[0]], k.spans[within[0]] = piece, place
	for n := len(within) - 1; n >= 1; n-- {
		i := within[n]
		k.wanted = append(k.wanted[:i], k.wanted[i+1:]...)
		k.spans = append(k.spans[:i], k.spans[i+1:]...)
		k.perFile[file]--
	}
	return true
}

// inTurn takes the parts that match, one from each file in turn, the files in the order given,
// showing lines of each as take does, until the task is full or it has taken as many as it may
// (0 for no limit of its own).
func (k *picker) inTurn(parts []part, rank func(path string) int, match func(part) bool, most, lines int) {
	byFile := map[string][]part{}
	var files []string
	for _, section := range parts {
		if !match(section) {
			continue
		}
		file := section.sourceID + "\n" + section.path
		if _, known := byFile[file]; !known {
			files = append(files, file)
		}
		byFile[file] = append(byFile[file], section)
	}
	sort.SliceStable(files, func(i, j int) bool { return rank(byFile[files[i]][0].path) < rank(byFile[files[j]][0].path) })
	taken := 0
	for round := 0; !k.full() && (most == 0 || taken < most); round++ {
		more := false
		for _, file := range files {
			if round >= len(byFile[file]) || (most > 0 && taken >= most) {
				continue
			}
			more = true
			if section := byFile[file][round]; k.take(section.evidence, section.title(), lines, true) {
				taken++
			}
		}
		if !more {
			break
		}
	}
}

// overviewDocument says whether a file, by its name, gives the overview of a system.
func overviewDocument(path string) bool { return overviewHeading.MatchString(baseName(path)) }

// aboutTheWhole says whether a file is about the whole system: a README at the top, an overview,
// requirements.
func aboutTheWhole(path string) bool {
	return atTop(path) || overviewDocument(path) || requirementsDocument.MatchString(path)
}

// projectRank puts the documents that say what a system is first: the READMEs at the top, then
// overviews, then requirements, then the design of the whole, then the rest, and among them the
// shallower first.
func projectRank(path string) int {
	switch {
	case atTop(path):
		return 0
	case overviewDocument(path):
		return 5 + directoryDepth(path)
	case requirementsDocument.MatchString(path):
		return 10 + directoryDepth(path)
	case designDocument.MatchString(path) && systemDocument.MatchString(baseName(path)):
		return 20 + directoryDepth(path)
	}
	return 30 + directoryDepth(path)
}

// architectureRank puts the design documents of the whole system first, then the other design
// documents, then the READMEs at the top, then the rest.
func architectureRank(path string) int {
	design, system := designDocument.MatchString(path), systemDocument.MatchString(baseName(path))
	switch {
	case design && system:
		return 0
	case system:
		return 10
	case design:
		return 20
	case atTop(path):
		return 30
	}
	return 40
}
