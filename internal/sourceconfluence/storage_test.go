package sourceconfluence

import (
	"strings"
	"testing"
)

func lines(text ...string) string { return strings.Join(text, "\n") + "\n" }

func TestStorageBecomesWhatAReaderSees(t *testing.T) {
	for name, check := range map[string]struct{ storage, want string }{
		"paragraphs and marks": {
			`<p>Backups are kept for <strong>35</strong> days,&nbsp;in <em>two</em> regions.</p><p>See the runbook.</p>`,
			lines("Backups are kept for 35 days, in two regions.", "", "See the runbook."),
		},
		"headings stand one level beneath the title": {
			`<h1>Context</h1><p>A review.</p><h2>Detail</h2><h6>Deep</h6><h3></h3>`,
			lines("## Context", "", "A review.", "", "### Detail", "", "###### Deep"),
		},
		"lists, nested": {
			`<ul><li>one</li><li><p>two</p><ul><li>inner</li></ul></li></ul><ol><li>first</li></ol>`,
			lines("- one", "- two", "  - inner", "", "- first"),
		},
		"a line break": {
			`<p>one<br />two</p>`,
			lines("one", "two"),
		},
		"a quote and a rule": {
			`<blockquote><p>Keep it.</p><p>Always.</p></blockquote><hr />`,
			lines("> Keep it.", ">", "> Always.", "", "---"),
		},
		"a table, and a row that is a name and a value": {
			`<table><tbody><tr><th>Name</th><th>Days</th></tr><tr><td><p>orders</p></td><td>35</td></tr></tbody></table>` +
				`<table><tbody><tr><th>Status</th><td>Accepted</td></tr><tr><th>Impact</th><td>High</td></tr></tbody></table>`,
			lines("Name | Days", "orders | 35", "", "Status: Accepted", "Impact: High"),
		},
		"white space is what a browser makes of it": {
			"<p>  a \n\t b  </p>\n\n<p>c</p>",
			lines("a b", "", "c"),
		},
		"a code block keeps its lines and cannot end its fence": {
			"<ac:structured-macro ac:name=\"code\"><ac:parameter ac:name=\"language\">hcl</ac:parameter><ac:plain-text-body><![CDATA[retention = 35\n```\n# not a heading]]></ac:plain-text-body></ac:structured-macro>",
			lines("````", "retention = 35", "```", "# not a heading", "````"),
		},
		"preformatted text": {
			"<pre>a\n  b</pre>",
			lines("```", "a", "  b", "```"),
		},
		"a macro with a body is read for its body, never run": {
			`<ac:structured-macro ac:name="info"><ac:parameter ac:name="title">Hidden</ac:parameter><ac:rich-text-body><p>Restore was tested.</p></ac:rich-text-body></ac:structured-macro>`,
			lines("Restore was tested."),
		},
		"a macro without a body is named and nothing else": {
			`<p>Before</p><ac:structured-macro ac:name="include"><ac:parameter ac:name=""><ac:link><ri:page ri:content-title="Secrets" /></ac:link></ac:parameter></ac:structured-macro><p>After <ac:structured-macro ac:name="TOC; rm -rf"/></p>`,
			lines("Before", "", "[macro: include]", "", "After [macro: toc-rm-rf]"),
		},
		"a status and an issue of the tracker": {
			`<p>Status: <ac:structured-macro ac:name="status"><ac:parameter ac:name="colour">Green</ac:parameter><ac:parameter ac:name="title">Accepted</ac:parameter></ac:structured-macro></p>` +
				`<p>Asked for in <ac:structured-macro ac:name="jira"><ac:parameter ac:name="server">Jira</ac:parameter><ac:parameter ac:name="key">ORD-42</ac:parameter></ac:structured-macro>.</p>` +
				`<p><ac:structured-macro ac:name="jira"><ac:parameter ac:name="jqlQuery">project = ORD</ac:parameter></ac:structured-macro></p>`,
			lines("Status: Accepted", "", "Asked for in ORD-42.", "", "[macro: jira]"),
		},
		"tasks": {
			`<ac:task-list><ac:task><ac:task-id>1</ac:task-id><ac:task-status>complete</ac:task-status><ac:task-body>Test the restore</ac:task-body></ac:task><ac:task><ac:task-status>incomplete</ac:task-status><ac:task-body><span>Write it down</span></ac:task-body></ac:task></ac:task-list>`,
			lines("- [x] Test the restore", "- [ ] Write it down"),
		},
		"layouts and unknown elements are read for what is in them": {
			`<ac:layout><ac:layout-section ac:type="two_equal"><ac:layout-cell><p>left</p></ac:layout-cell><ac:layout-cell><p>right</p><custom-thing>odd <b>one</b></custom-thing></ac:layout-cell></ac:layout-section></ac:layout>`,
			lines("left", "", "right", "", "odd one"),
		},
		"what is not for a reader is left out": {
			`<p>Shown<ac:placeholder>Type here</ac:placeholder></p><script>alert(1)</script><style>p{}</style><p><ac:inline-comment-marker ac:ref="x">marked</ac:inline-comment-marker> text</p>`,
			lines("Shown", "", "marked text"),
		},
		"a date, an emoji, an image, a mention": {
			`<p>Due <time datetime="2026-03-01" />. <ac:emoticon ac:name="tick" ac:emoji-fallback="✅" /> <ac:emoticon ac:name="warning" /></p>` +
				`<p><ac:image><ri:attachment ri:filename="restore.png" /></ac:image><img src="https://example.invalid/x.png" /> by <ac:link><ri:user ri:account-id="5b10ac8d82e05b22cc7d4ef5" /></ac:link></p>`,
			lines("Due 2026-03-01. ✅ (warning)", "", "[image: restore.png][image] by @user"),
		},
		"decisions written with the editor's own nodes": {
			`<ac:adf-extension><ac:adf-node type="decision-list"><ac:adf-attribute key="local-id">abc</ac:adf-attribute><ac:adf-node type="decision-item"><ac:adf-attribute key="state">DECIDED</ac:adf-attribute><ac:adf-content>Keep 35 days.</ac:adf-content></ac:adf-node></ac:adf-node><ac:adf-fallback><ul><li>Keep 35 days.</li></ul></ac:adf-fallback></ac:adf-extension>`,
			lines("Keep 35 days."),
		},
		"text that looks like markup is text": {
			`<p>&lt;script&gt;alert(1)&lt;/script&gt; &amp; a &quot;quote&quot;</p>`,
			lines(`<script>alert(1)</script> & a "quote"`),
		},
		"nothing":    {``, ""},
		"only space": {"  \n ", ""},
	} {
		got, missing := textOf(check.storage, converter{space: "ENG"})
		if got != check.want || missing != "" {
			t.Errorf("%s:\n got %q\nwant %q (missing %q)", name, got, check.want, missing)
		}
	}
}

func TestLinksInStorage(t *testing.T) {
	site := converter{space: "ENG", host: "example.atlassian.net"}
	for name, check := range map[string]struct{ storage, want string }{
		"a page of this space, by its title": {
			`<p>See <ac:link><ri:page ri:content-title="Backup policy (2026)" /><ac:plain-text-link-body><![CDATA[the policy]]></ac:plain-text-link-body></ac:link>.</p>`,
			lines("See [the policy](doc:ENG?title=Backup+policy+%282026%29)."),
		},
		"a page of another space, without words of its own": {
			`<p><ac:link><ri:page ri:space-key="OPS" ri:content-title="Runbook" /></ac:link></p>`,
			lines("[Runbook](doc:OPS?title=Runbook)"),
		},
		"a page by its address": {
			`<p><a href="https://example.atlassian.net/wiki/spaces/ENG/pages/12001/Backup+policy" data-card-appearance="inline">https://example.atlassian.net/wiki/spaces/ENG/pages/12001/Backup+policy</a> and <a href="/wiki/spaces/OPS/pages/77">the runbook</a></p>`,
			lines("[ENG/12001](doc:ENG/12001) and [the runbook](doc:OPS/77)"),
		},
		"a page on another site is an address like any other": {
			`<p><a href="https://other.example.invalid/wiki/spaces/ENG/pages/12001">there</a></p>`,
			lines("[there](https://other.example.invalid/wiki/spaces/ENG/pages/12001)"),
		},
		"an issue of the tracker by its address": {
			`<p><a href="https://example.atlassian.net/browse/ORD-42">https://example.atlassian.net/browse/ORD-42</a>, <a href="https://example.atlassian.net/browse/ORD-57?focusedCommentId=1">the other</a></p>`,
			lines("[ORD-42](issue:ORD-42), [the other](issue:ORD-57)"),
		},
		"an address elsewhere": {
			`<p><a href="https://example.invalid/policy?x=1#top">policy</a> <a href="https://example.invalid/bare">https://example.invalid/bare</a></p>`,
			lines("[policy](https://example.invalid/policy?x=1#top) https://example.invalid/bare"),
		},
		"an address that is not one to follow is its words": {
			`<p><a href="javascript:alert(1)">click</a> <a href="mailto:someone@example.invalid">write</a> <a href="https://example.invalid/a b)c">odd</a> <a href="data:text/html,x">data</a></p>`,
			lines("click write odd data"),
		},
		"an attachment is its name": {
			`<p><ac:link><ri:attachment ri:filename="restore-test.pdf" /></ac:link></p>`,
			lines("restore-test.pdf"),
		},
		"words of a link cannot close it": {
			`<p><a href="https://example.invalid/x">a](doc:ENG/666) [b</a></p>`,
			lines("[a (doc:ENG/666) b](https://example.invalid/x)"),
		},
	} {
		got, missing := textOf(check.storage, site)
		if got != check.want || missing != "" {
			t.Errorf("%s:\n got %q\nwant %q (missing %q)", name, got, check.want, missing)
		}
	}
	// Without the host of the site, a page is known by the shape of its address.
	got, _ := textOf(`<p><a href="https://anything.example.invalid/wiki/spaces/ENG/pages/12001">x</a></p>`, converter{space: "ENG"})
	if got != lines("[x](doc:ENG/12001)") {
		t.Errorf("without a host: %q", got)
	}
}

func TestStorageIsBounded(t *testing.T) {
	t.Run("in what it writes", func(t *testing.T) {
		storage := strings.Repeat("<p>"+strings.Repeat("x", 99)+"</p>", 20_000)
		got, missing := textOf(storage, converter{space: "ENG"})
		if missing != tooLarge || len(got) > maxBodyBytes || !strings.HasSuffix(got, "\n") || len(got) < maxBodyBytes/2 {
			t.Errorf("%d bytes, missing %q", len(got), missing)
		}
	})
	t.Run("in how deep it reads", func(t *testing.T) {
		storage := strings.Repeat("<div>", 5000) + "<p>deep</p>" + strings.Repeat("</div>", 5000)
		got, missing := textOf("<p>top</p>"+storage, converter{space: "ENG"})
		if missing != tooLarge || got != lines("top") {
			t.Errorf("%q, missing %q", got, missing)
		}
	})
	t.Run("in how much it reads", func(t *testing.T) {
		storage := "<p>first</p>" + strings.Repeat("<b></b>", maxNodes+10) + "<p>last</p>"
		got, missing := textOf(storage, converter{space: "ENG"})
		if missing != tooLarge || got != lines("first") {
			t.Errorf("%q, missing %q", got, missing)
		}
	})
	t.Run("what is not well formed is read as far as it is", func(t *testing.T) {
		got, missing := textOf(`<p>fine</p><p>broken <ac:link <<< </p>`, converter{space: "ENG"})
		if missing != unsupported || !strings.HasPrefix(got, "fine\n") {
			t.Errorf("%q, missing %q", got, missing)
		}
	})
	t.Run("a declaration of entities is not one", func(t *testing.T) {
		got, _ := textOf(`<!DOCTYPE x [<!ENTITY a "aaaaaaaaaa"><!ENTITY b "&a;&a;&a;&a;&a;&a;&a;&a;">]><p>&b; ok</p>`, converter{space: "ENG"})
		if strings.Contains(got, "aaaa") {
			t.Errorf("an entity was expanded: %q", got)
		}
	})
	t.Run("characters that end a line or cannot be seen", func(t *testing.T) {
		got, missing := textOf("<p>a\u2028b\u0000c\u200bd\rE</p>", converter{space: "ENG"})
		if got != lines("a b c d E") || missing != "" {
			t.Errorf("%q", got)
		}
	})
}
