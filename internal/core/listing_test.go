package core

import (
	"reflect"
	"strings"
	"testing"
)

func TestAListingBroughtUpToDateKeepsWhatNothingReplaced(t *testing.T) {
	item := func(path, tag string) SourceItem {
		return SourceItem{Locator: Locator{SourceID: "src:a", Path: path}, Revision: "r", ContentTag: tag}
	}
	before := Listing{Mark: "m1", Items: []SourceItem{
		item("issues/1.md", "a"), item("issues/1/comments/5.md", "b"), item("issues/2.md", "c"),
		{Locator: Locator{SourceID: "src:a", Path: "issues/2/comments"}, Unlisted: "permission_denied"},
		item("issues/2/comments/9.md", "d"),
	}}
	fresh := []SourceItem{item("issues/2.md", "e"), item("issues/3.md", "f")}
	got := before.Merged(fresh, func(path string) bool { return strings.HasPrefix(path, "issues/2/") })
	var paths []string
	for _, found := range got {
		paths = append(paths, found.Locator.Path+"="+found.ContentTag+found.Unlisted)
	}
	want := []string{"issues/1.md=a", "issues/1/comments/5.md=b", "issues/2.md=e", "issues/3.md=f"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("got %v, want %v", paths, want)
	}
}
