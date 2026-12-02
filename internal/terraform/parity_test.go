package terraform

import (
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/paritytest"
)

func nodesJSON(nodes []Node) []any {
	out := make([]any, len(nodes))
	for i, node := range nodes {
		if !node.IsBlock {
			out[i] = jsonx.Object{
				{Key: "kind", Value: "attribute"}, {Key: "name", Value: node.Name}, {Key: "line", Value: node.Line},
				{Key: "expression", Value: node.Expression}, {Key: "code", Value: node.Code}, {Key: "endLine", Value: node.EndLine},
			}
			continue
		}
		labels := make([]any, len(node.Labels))
		for j, label := range node.Labels {
			labels[j] = label
		}
		out[i] = jsonx.Object{
			{Key: "kind", Value: "block"}, {Key: "type", Value: node.Type}, {Key: "labels", Value: labels},
			{Key: "body", Value: nodesJSON(node.Body)}, {Key: "line", Value: node.Line}, {Key: "endLine", Value: node.EndLine},
		}
	}
	return out
}

func TestHCLReaderEqualsTheReference(t *testing.T) {
	paritytest.Check(t, "domains.json", "hcl", func(input string) any {
		nodes, _ := ParseHCL(input)
		return nodesJSON(nodes)
	})
}
