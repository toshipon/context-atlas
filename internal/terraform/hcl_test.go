package terraform

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
)

// A string that interpolates a string that interpolates a string, as deep as a document's size
// allows, must not be able to exhaust the stack: a stack that runs out ends the process.
func TestDeeplyNestedInterpolationIsRefused(t *testing.T) {
	deep := "x = " + strings.Repeat(`"${`, maxStringDepth+10) + strings.Repeat(`}"`, maxStringDepth+10) + "\n"
	if nodes, ok := ParseHCL(deep); ok {
		t.Errorf("read %d nodes from a document nested beyond the limit", len(nodes))
	}
	// As deep as a document may be: four mebibytes of openings.
	hostile := "x = " + strings.Repeat(`"${`, 4*1024*1024/3)
	if _, ok := ParseHCL(hostile); ok {
		t.Error("a hostile document was read")
	}
	item := core.SourceItem{Locator: core.Locator{SourceID: "s", Path: "main.tf"}, Revision: "r"}
	if _, err := testExtractor().Extract(item, core.UntrustedText(`resource "a_b" "c" {`+"\n"+deep+"}\n")); err == nil {
		t.Error("the extractor reads a document it cannot read safely")
	}

	shallow := "x = " + strings.Repeat(`"${`, 50) + "var.y" + strings.Repeat(`}"`, 50) + "\n"
	nodes, ok := ParseHCL(shallow)
	if !ok || len(nodes) != 1 || !strings.Contains(nodes[0].Code, "var.y") {
		t.Errorf("ordinary nesting is not read: %v, %v", nodes, ok)
	}
}

// detail writes what the reader keeps beyond the structure: the entries of a value that is an
// object, and the comments that stand with a node.
func detail(nodes []Node, indent string) []string {
	var out []string
	for _, node := range nodes {
		name := node.Name
		if node.IsBlock {
			name = strings.Join(append([]string{node.Type}, node.Labels...), ".")
		}
		line := fmt.Sprintf("%s%s @%d-%d", indent, name, node.Line, node.EndLine)
		for _, comment := range node.Comments {
			line += fmt.Sprintf(" #%d-%d[%s]", comment.Line, comment.EndLine, comment.Text)
		}
		out = append(out, line)
		out = append(out, detail(node.Body, indent+"  ")...)
		out = append(out, detail(node.Entries, indent+"  . ")...)
	}
	return out
}

func TestTheEntriesOfAnObject(t *testing.T) {
	sameLines(t, "a value that is an object is also read entry by entry, however it is separated",
		detail(parse(t, `variable "apps" {
  default = {
    core_api = {
      cpu    = 0.5
      memory = "1Gi"
    }
    "batch-job" = { cpu = 1, tags = { a = var.x, b : "y" } }
    list = [
      { not = "an entry" },
    ]
  }
}
tags = { env = "prod" }
`), ""), []string{
			"variable.apps @1-12",
			"  default @2-11",
			"    . core_api @3-6",
			"    .   . cpu @4-4",
			"    .   . memory @5-5",
			"    . batch-job @7-7",
			"    .   . cpu @7-7",
			"    .   . tags @7-7",
			"    .   .   . a @7-7",
			"    .   .   . b @7-7",
			"    . list @8-10",
			"tags @13-13",
			"  . env @13-13",
		})
	nodes := parse(t, "x = { a = { b = var.y }, c = \"${local.z}-1\" }\n")
	entries := nodes[0].Entries
	if len(entries) != 2 || entries[0].Expression != "{ b = var.y }" || entries[0].Entries[0].Code != "var.y" || entries[1].Expression != `"${local.z}-1"` || entries[1].Code != "local.z" {
		t.Errorf("an entry has its expression and its code: %+v", entries)
	}

	// What is not a plain object is left as one value, and an object is followed only so deep.
	for whole, want := range map[string]int{
		"x = { for k, v in var.m : k => v }\n": 0, "x = [1, 2]\n": 0, "x = merge({ a = 1 }, var.m)\n": 0, "x = { (var.k) = 1 }\n": 0,
		"x = {\n": 0, "x = { a = }\n": 0, "x = { = 1 }\n": 0, "x = { a = 1, for }\n": 0, "x = {}\n": 0,
		"x = { a = { b = { c = 1 } } }\n":                                               3,
		"x = " + strings.Repeat("{ a = ", 200) + "1" + strings.Repeat(" }", 200) + "\n": maxObjectDepth,
	} {
		nodes := parse(t, whole)
		depth := 0
		for at := nodes; len(at) > 0 && len(at[0].Entries) > 0; at = at[0].Entries {
			depth++
		}
		if len(nodes) != 1 || depth != want {
			t.Errorf("%q is read as entries %d deep, want %d", whole[:min(len(whole), 40)], depth, want)
		}
	}
}

func TestCommentsStandWithWhatFollowsThem(t *testing.T) {
	sameLines(t, "the comment directly above, and the one at the end of the line",
		detail(parse(t, `# About the file.

# WI #12: the reason
# on two lines.
resource "a_b" "c" {
  // Above an attribute.
  x = 1 # at its end
  y = 2

  /* A block
     comment. */
  nested {
    z = { k = 1 } # after an object
  }
  w = {
    # inside an object
    k = 2 // and behind an entry
  }
}
# Above nothing.
`), ""), []string{
			"resource.a_b.c @5-19 #3-4[WI #12: the reason on two lines.]",
			"  x @7-7 #6-6[Above an attribute.] #7-7[at its end]",
			"  y @8-8",
			"  nested @12-14 #10-11[A block comment.]",
			"    z @13-13 #13-13[after an object]",
			"      . k @13-13",
			"  w @15-18",
			"    . k @17-17 #16-16[inside an object] #17-17[and behind an entry]",
		})
}

// A comment stands with one node: the first that starts on the line under it, and the one whose
// text ends right before it. A document made of comments and of entries on one line must not
// take time that grows with the square of its size.
func TestCommentsAreAttachedOnceAndInOnePass(t *testing.T) {
	sameLines(t, "the comment above a line is that of the first node on the line",
		detail(parse(t, "# about x\nx = { a = 1, b = 2 } /* behind x */ /* and more */\n"), ""),
		[]string{"x @2-2 #1-1[about x] #2-2[behind x]", "  . a @2-2", "  . b @2-2"})

	var hostile strings.Builder
	hostile.WriteString(strings.Repeat("#\n", 200_000))
	hostile.WriteString("x = {")
	for i := 0; i < 50_000; i++ {
		hostile.WriteString(" a = 1,")
	}
	hostile.WriteString(" }")
	hostile.WriteString(strings.Repeat(" /* c */", 50_000))
	hostile.WriteString("\n")
	started := time.Now()
	nodes := parse(t, hostile.String())
	if len(nodes) != 1 || len(nodes[0].Entries) != 50_000 {
		t.Fatalf("read %d nodes", len(nodes))
	}
	if taken := time.Since(started); taken > 5*time.Second {
		t.Errorf("reading took %s", taken)
	}
}
