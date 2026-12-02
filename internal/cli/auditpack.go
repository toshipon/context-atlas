package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/storage"
)

// writeAuditPack writes one directory for an audit (ADR 0109): the page, the wiki, the drawing, the
// snapshot, what doctor says, a reference to the latest log of what was sent, and SHA256SUMS of
// them. The directory must be empty or not there, so that a pack never mixes two runs.
func writeAuditPack(in input, directory, shown string, confirmedOnly bool) (*output, *core.Failure) {
	if in.arguments.flags["evidence-text"] {
		return nil, fail(usage, "--evidence-text is for --format html")
	}
	if entries, err := os.ReadDir(directory); err == nil && len(entries) > 0 {
		return nil, fail(usage, shown+" is not empty: an audit pack is written into an empty directory")
	} else if info, err := os.Lstat(directory); err == nil && !info.IsDir() {
		return nil, fail("write_failed", "Could not write "+shown+": the target must be a directory")
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fail("write_failed", "Could not write "+shown+": the target must be a directory")
	}
	in.positionals = nil
	steps := []func() (*output, *core.Failure){
		func() (*output, *core.Failure) {
			return writeExplorer(in, explorerTarget{file: filepath.Join(directory, "explorer.html"), shown: shown + "/explorer.html", confirmedOnly: confirmedOnly})
		},
		func() (*output, *core.Failure) {
			return writeWikiMarkdown(in, filepath.Join(directory, "wiki"), shown+"/wiki", confirmedOnly)
		},
		func() (*output, *core.Failure) {
			return writeDrawio(in, explorerTarget{file: filepath.Join(directory, "structure.drawio"), shown: shown + "/structure.drawio", confirmedOnly: confirmedOnly})
		},
		func() (*output, *core.Failure) {
			return writeSnapshot(in, filepath.Join(directory, "snapshot.json"), shown+"/snapshot.json", confirmedOnly)
		},
	}
	for _, step := range steps {
		if _, failure := step(); failure != nil {
			return nil, failure
		}
	}
	afterPackWritten(directory)
	// What was written is read back by the judgment the index is written with (ADR 0099, decision
	// 6), before anything else is written: a pack that holds text that reads as a secret is not
	// left behind, and what doctor.json says of it was looked at.
	written, failure := filesOf(directory, shown)
	if failure != nil {
		return nil, failure
	}
	force := in.arguments.flags["force"]
	found := packSecretPlaces(directory, written)
	if len(found) > 0 && !force {
		clearPack(directory)
		return nil, fail("secret_detected", "The audit pack would hold text that reads as a secret, in "+strings.Join(found, "; ")+". Nothing was written. To write it all the same, run again with --force.")
	}
	packSecrets := jsonx.Object{
		{Key: "status", Value: "ok"},
		{Key: "message", Value: "No text of the files of the pack reads as a secret. " + rulesLookedFor()},
		{Key: "checked", Value: anyStrings(written)},
	}
	if len(found) > 0 {
		packSecrets = jsonx.Object{
			{Key: "status", Value: "failed"},
			{Key: "message", Value: "Text that reads as a secret, in " + strings.Join(found, "; ") + ". Written all the same, as --force asked. " + rulesLookedFor()},
			{Key: "checked", Value: anyStrings(written)},
		}
	}
	// What doctor says, as `doctor --json` prints it.
	values := map[string]string{}
	if lang, given := in.arguments.value("lang"); given {
		values["lang"] = lang
	}
	doctor, failure := doctorCommand.run(input{directory: in.directory, io: in.io, project: in.project, arguments: &parsed{flags: map[string]bool{}, values: values, lists: map[string][]string{}}})
	if failure != nil {
		return nil, failure
	}
	said := append(jsonx.Object{{Key: "ok", Value: !doctor.failed}}, doctor.data...)
	said = append(said, jsonx.Member{Key: "packSecrets", Value: packSecrets})
	if err := writeWhole(filepath.Join(directory, "doctor.json"), jsonx.Stringify(said, 2)+"\n"); err != nil {
		return nil, fail("write_failed", "Could not write "+shown+"/doctor.json")
	}
	if err := writeWhole(filepath.Join(directory, "send-log.json"), jsonx.Stringify(latestSendLog(in.project.atlasDirectory, languageOfRun(in)), 2)+"\n"); err != nil {
		return nil, fail("write_failed", "Could not write "+shown+"/send-log.json")
	}

	files, failure := filesOf(directory, shown)
	if failure != nil {
		return nil, failure
	}
	if places := packSecretPlaces(directory, []string{"doctor.json", "send-log.json"}); len(places) > 0 && !force {
		clearPack(directory)
		return nil, fail("secret_detected", "The audit pack would hold text that reads as a secret, in "+strings.Join(places, "; ")+". Nothing was written.")
	}
	var sums []string
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(directory, filepath.FromSlash(file)))
		if err != nil {
			return nil, fail("write_failed", "Could not read back "+shown)
		}
		digest := sha256.Sum256(data)
		sums = append(sums, hex.EncodeToString(digest[:])+"  "+file)
	}
	if err := writeWhole(filepath.Join(directory, "SHA256SUMS"), strings.Join(sums, "\n")+"\n"); err != nil {
		return nil, fail("write_failed", "Could not write "+shown+"/SHA256SUMS")
	}
	text := []string{"Wrote the audit pack " + shown + ": " + number(len(files)) + " files and SHA256SUMS"}
	for _, file := range files {
		text = append(text, "    "+file)
	}
	text = append(text, `Check it with: cd `+shown+` && shasum -a 256 -c SHA256SUMS`)
	return &output{
		data: jsonx.Object{
			{Key: "directory", Value: shown}, {Key: "format", Value: "audit-pack"}, {Key: "confirmedOnly", Value: confirmedOnly},
			{Key: "files", Value: anyStrings(files)}, {Key: "doctorOk", Value: !doctor.failed},
		},
		text: text,
	}, nil
}

// afterPackWritten is called when the files of a pack are written and before they are read back.
// Tests plant a file there, which no export could write.
var afterPackWritten = func(string) {}

// latestSendLog refers to the latest log of what `atlas summarize` sent and what came back: its
// path, size and hash, never its text, which holds the prompts.
func latestSendLog(directory, lang string) jsonx.Object {
	about := "The latest log of what atlas summarize sent to a model and what came back. It is referred to by its hash, not copied: it holds the prompts. atlas ask keeps no log."
	if lang == "ja" {
		about = "atlas summarize がモデルに送ったものと返ってきたものの、いちばん新しいログです。プロンプトを含むため写さず、ハッシュで指しています。atlas ask はログを残しません。"
	}
	logs := filepath.Join(directory, storage.SummarizeLogDirectory)
	entries, _ := os.ReadDir(logs)
	latest := ""
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".jsonl") && entry.Name() > latest {
			latest = entry.Name()
		}
	}
	if latest == "" {
		return jsonx.Object{{Key: "about", Value: about}, {Key: "latest", Value: nil}}
	}
	data, err := os.ReadFile(filepath.Join(logs, latest))
	if err != nil {
		return jsonx.Object{{Key: "about", Value: about}, {Key: "latest", Value: nil}}
	}
	digest := sha256.Sum256(data)
	return jsonx.Object{{Key: "about", Value: about}, {Key: "latest", Value: jsonx.Object{
		{Key: "path", Value: atlasDirectory + "/" + storage.SummarizeLogDirectory + "/" + latest},
		{Key: "bytes", Value: len(data)}, {Key: "sha256", Value: "sha256:" + hex.EncodeToString(digest[:])},
	}}}
}

// filesOf lists the files under a directory, by their paths below it with `/`, in order.
func filesOf(directory, shown string) ([]string, *core.Failure) {
	var files []string
	err := filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			relative, _ := filepath.Rel(directory, path)
			files = append(files, filepath.ToSlash(relative))
		}
		return err
	})
	if err != nil {
		return nil, fail("write_failed", "Could not read back "+shown)
	}
	sort.Strings(files)
	return files, nil
}

// packSecretPlaces says where the files of an audit pack hold text that reads as a secret: the
// data of a page, the strings of a JSON document, and the lines of any other file.
func packSecretPlaces(directory string, files []string) []string {
	var places []string
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(directory, filepath.FromSlash(file)))
		if err != nil {
			places = append(places, file+": not read")
			continue
		}
		if found := fileSecretPlaces(file, string(data)); len(found) > 0 {
			places = append(places, file+": "+namedPlaces(found))
		}
	}
	return places
}

// clearPack takes out what was written into the directory of a pack, which was empty before.
func clearPack(directory string) {
	entries, _ := os.ReadDir(directory)
	for _, entry := range entries {
		os.RemoveAll(filepath.Join(directory, entry.Name()))
	}
}

var xmlAttribute = regexp.MustCompile(`([\w:-]+)="([^"]*)"`)

// drawingSecretPlaces says which lines of a drawing read as a secret: what a label, a value or a
// tooltip says, and a known form anywhere. The other attributes name records and boxes.
func drawingSecretPlaces(text string) []string {
	var places []string
	for i, line := range strings.Split(text, "\n") {
		for _, found := range xmlAttribute.FindAllStringSubmatch(line, -1) {
			value := html.UnescapeString(found[2])
			said := found[1] == "label" || found[1] == "value" || found[1] == "tooltip"
			if said && pipeline.ReadsAsSecret(value) || !said && holdsKnownSecret(value) {
				places = append(places, "line "+number(i+1))
				break
			}
		}
	}
	return places
}

func holdsKnownSecret(text string) bool {
	redacted, _ := pipeline.RedactText(text)
	return redacted != text
}
