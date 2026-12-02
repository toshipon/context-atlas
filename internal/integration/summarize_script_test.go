package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The one command that writes the explanations of a project with a local agent program and
// writes its explorer again (integrations/summarize/run.sh), run with a program that stands in
// for a model: it answers with no sentence, and says what it was given.
func TestTheSummarizeScriptAsksTheProgramAndWritesTheExplorer(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	directory := copyFixture(t, multicloudFixture, multicloudConfig)
	tools := t.TempDir()
	atlas := filepath.Join(tools, "atlas")
	build := exec.Command("go", "build", "-o", atlas, "./cmd/atlas")
	build.Dir = filepath.Join("..", "..")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	asked := filepath.Join(tools, "asked")
	model := filepath.Join(tools, "model.sh")
	if err := os.WriteFile(model, []byte("#!/bin/sh\ncat >> "+asked+"\necho '{\"sentences\":[]}'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	script := exec.Command("sh", filepath.Join("..", "..", "integrations", "summarize", "run.sh"), directory, "en", model)
	script.Env = append(os.Environ(), "ATLAS_SEND=yes", "ATLAS_BIN="+atlas, "XDG_CONFIG_HOME="+t.TempDir())
	output, err := script.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	for _, want := range []string{"Files that will be sent", "Dry run: nothing was sent.", "What was sent and what came back", "Wrote .atlas/explorer.html"} {
		if !strings.Contains(string(output), want) {
			t.Errorf("the output lacks %q:\n%s", want, output)
		}
	}
	prompts, _ := os.ReadFile(asked)
	if !strings.Contains(string(prompts), "# Context Atlas: explain part of a project") {
		t.Errorf("the program was not given a prompt: %q", prompts)
	}
	if _, err := os.Stat(filepath.Join(directory, ".atlas", "atlas-explanations.json")); err != nil {
		t.Error(err)
	}

	// Without a yes, nothing is sent.
	again := filepath.Join(tools, "asked-again")
	os.WriteFile(model, []byte("#!/bin/sh\ncat >> "+again+"\necho '{\"sentences\":[]}'\n"), 0o700)
	refused := exec.Command("sh", filepath.Join("..", "..", "integrations", "summarize", "run.sh"), directory, "ja", model)
	refused.Env = append(os.Environ(), "ATLAS_BIN="+atlas, "XDG_CONFIG_HOME="+t.TempDir())
	refused.Stdin = strings.NewReader("n\n")
	output, err = refused.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "Nothing was sent.") {
		t.Errorf("%v\n%s", err, output)
	}
	if _, err := os.Stat(again); err == nil {
		t.Error("the program was asked without a yes")
	}
}

// The check of the big picture with a real model (integrations/summarize/check-big-picture.sh),
// run with a program that stands in for a model: it copies the fixture, asks the program, and
// scores what was kept against the rubric (ADR 0029).
func TestTheBigPictureCheckAsksTheProgramAndScoresWhatWasKept(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	tools := t.TempDir()
	atlas := filepath.Join(tools, "atlas")
	build := exec.Command("go", "build", "-o", atlas, "./cmd/atlas")
	build.Dir = filepath.Join("..", "..")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	model := filepath.Join(tools, "model.sh")
	if err := os.WriteFile(model, []byte("#!/bin/sh\ncat > /dev/null\necho 'Here is the JSON: {\"sentences\":[]}'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "check")
	script := exec.Command("sh", filepath.Join("..", "..", "integrations", "summarize", "check-big-picture.sh"), "ja", model)
	script.Env = append(os.Environ(), "ATLAS_SEND=yes", "ATLAS_BIN="+atlas, "ATLAS_CHECK_OUT="+out, "ATLAS_CHECK_BROWSER=no", "XDG_CONFIG_HOME="+t.TempDir())
	output, err := script.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	report := readText(t, filepath.Join(out, "big-picture.json"))
	for _, want := range []string{`"kind": "project"`, `"kind": "architecture"`, `"facts": 14`, `"held": 0`} {
		if !strings.Contains(report, want) {
			t.Errorf("the report lacks %q:\n%s", want, report)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "project", ".atlas", "explorer.html")); err != nil {
		t.Error(err)
	}
}
