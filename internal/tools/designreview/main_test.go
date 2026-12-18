package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/toshipon/context-atlas/internal/designreview"
)

func TestTheToolWritesTheSamePageThePackageRenders(t *testing.T) {
	modelPath := filepath.Join("..", "..", "designreview", "cases", "pr20-adr0189.json")
	data, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatal(err)
	}
	model, err := designreview.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	want, err := model.Render()
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "view.html")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-model", modelPath, "-o", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d\n%s", code, stderr.String())
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatal("the file differs from Render")
	}
	if stdout.String() != out+"\n" {
		t.Fatalf("stdout %q", stdout.String())
	}
}

func TestTheToolRefusesAMissingFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 2 {
		t.Fatalf("exit %d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout %q", stdout.String())
	}
}
