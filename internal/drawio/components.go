package drawio

import (
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
)

// The diagram of components (ADR 0027): an environment is a box, a component a vertex with the
// icon of the resource type most of it is made of, a flow an edge labelled with how many
// relationships it stands for. An environment with more than components.MaxBoxes components is
// drawn by family, as the explorer draws it.

// Where a family is drawn, as in the explorer: from where a request enters to what watches.
var familyColumn = map[string]int{
	"edge": 0, "compute": 1, "containers": 1, "messaging": 2, "database": 3, "storage": 3,
	"secrets": 4, "identity": 4, "monitoring": 4, "networking": 5, "management": 5, components.Other: 5,
}

const (
	componentIcon    = 48
	componentColumn  = 210
	componentRow     = 112
	environmentInset = 40
	environmentGap   = 40
)

// ComponentReport is what the diagram of components holds.
type ComponentReport struct {
	Environments, Vertices, Edges int
	// Environments drawn by family.
	ByFamily int
}

type componentVertex struct {
	cell, label, family, resourceType, id string
	resources                             []string
	x, y                                  int
}

// Components writes the architecture as a draw.io file. contradiction says what the sources say
// of a resource they contradict; a component of one is marked with it. Nil marks none.
func Components(architecture components.Architecture, language string, contradiction Contradiction) (string, ComponentReport) {
	said := wordsOf(language)
	var out strings.Builder
	report := ComponentReport{Environments: len(architecture.Environments)}
	out.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	out.WriteString(`<mxfile host="Context Atlas" type="device">` + "\n")
	out.WriteString(`  <diagram id="components" name="` + escape(said.parts) + `">` + "\n")
	out.WriteString(`    <mxGraphModel grid="1" gridSize="10" guides="1" tooltips="1" connect="1" arrows="1" fold="1" page="0" pageScale="1" math="0" shadow="0">` + "\n")
	out.WriteString("      <root>\n")
	out.WriteString(`        <mxCell id="0"/>` + "\n")
	out.WriteString(`        <mxCell id="1" parent="0"/>` + "\n")
	geometry := func(x, y, width, height int) string {
		return `<mxGeometry x="` + strconv.Itoa(x) + `" y="` + strconv.Itoa(y) + `" width="` + strconv.Itoa(width) + `" height="` + strconv.Itoa(height) + `" as="geometry"/>`
	}
	cell := func(attrs attributes, inner string) {
		out.WriteString("        <object" + attrs.String() + ">\n          " + inner + "\n        </object>\n")
	}

	top := padding
	widest := 0
	for e, environment := range architecture.Environments {
		box := "env" + strconv.Itoa(e+1)
		var vertices []*componentVertex
		byID := map[string]*componentVertex{}
		flows := environment.Flows
		if environment.ByFamily {
			report.ByFamily++
			flows = environment.GroupFlows
			for _, group := range environment.Groups {
				var resources []string
				resourceType := ""
				for _, id := range group.Components {
					for _, component := range environment.Components {
						if component.ID == id {
							resources = append(resources, component.Resources...)
							if resourceType == "" && len(component.ResourceTypes) > 0 {
								resourceType = component.ResourceTypes[0].Name
							}
						}
					}
				}
				vertex := &componentVertex{id: group.Family, label: said.family(group.Family) + "\n" + said.group(len(group.Components), group.Resources), family: group.Family, resourceType: resourceType, resources: resources}
				vertices = append(vertices, vertex)
				byID[group.Family] = vertex
			}
		} else {
			for _, component := range environment.Components {
				resourceType := ""
				if len(component.ResourceTypes) > 0 {
					resourceType = component.ResourceTypes[0].Name
				}
				vertex := &componentVertex{id: component.ID, label: component.Key + "\n" + said.family(component.Family) + " · " + strconv.Itoa(len(component.Resources)), family: component.Family, resourceType: resourceType, resources: component.Resources}
				vertices = append(vertices, vertex)
				byID[component.ID] = vertex
			}
		}
		// Columns by family, the empty ones left out; rows in the order of the labels.
		used := map[int][]*componentVertex{}
		for _, vertex := range vertices {
			column, known := familyColumn[vertex.family]
			if !known {
				column = familyColumn[components.Other]
			}
			used[column] = append(used[column], vertex)
		}
		position, rows := 0, 0
		for column := 0; column <= 5; column++ {
			list := used[column]
			if len(list) == 0 {
				continue
			}
			for row, vertex := range list {
				vertex.x = environmentInset + position*componentColumn + (componentColumn-componentIcon)/2 - environmentInset/2
				vertex.y = environmentInset + row*componentRow
			}
			rows = max(rows, len(list))
			position++
		}
		width := max(position, 1)*componentColumn + environmentInset
		height := max(rows, 1)*componentRow + environmentInset
		widest = max(widest, width)
		label := environment.Path
		// A source that is not versioned records `unversioned`: no revision to say (ADR 0125).
		if environment.Revision != "" && environment.Revision != "unversioned" {
			label += strings.Replace(said.revision, "%s", environment.Revision, 1)
		}
		cell(attributes{{"id", box}, {"label", label}, {"environment", environment.ID}}, `<mxCell style="`+escape(directoryBox)+`" vertex="1" parent="1">`+geometry(padding, top, width, height)+`</mxCell>`)
		for v, vertex := range vertices {
			vertex.cell = box + "c" + strconv.Itoa(v+1)
			style := componentBox + strokeOfBoxes
			if found, ok := shapeOf(vertex.resourceType); ok && found.style != "" {
				style = found.style
			}
			// What the sources say of the first resource of it they contradict (the ninth
			// interviews).
			line := ""
			if contradiction != nil {
				for _, resource := range vertex.resources {
					if line = contradiction(resource); line != "" {
						break
					}
				}
			}
			disputed := line != ""
			label := vertex.label
			if disputed {
				label += "\n" + said.contradicted + "\n" + line
				style = withStyle(style, conflictStroke)
			}
			attrs := attributes{{"id", vertex.cell}, {"label", label}, {"atlasComponent", vertex.id}, {"family", vertex.family}, {"resources", strconv.Itoa(len(vertex.resources))}}
			if disputed {
				attrs = append(attrs, [2]string{"conflict", "true"})
			}
			if vertex.resourceType != "" {
				attrs = append(attrs, [2]string{"resourceType", vertex.resourceType})
			}
			attrs = append(attrs, [2]string{"atlasIds", strings.Join(vertex.resources[:min(len(vertex.resources), 50)], " ")})
			cell(attrs, `<mxCell style="`+escape(style)+`" vertex="1" parent="`+box+`">`+geometry(vertex.x, vertex.y, componentIcon, componentIcon)+`</mxCell>`)
			report.Vertices++
		}
		f := 0
		for _, flow := range flows {
			// A line for each type of relationship (ADR 0125).
			for n, typed := range flow.ByType {
				from, to := byID[flow.From], byID[flow.To]
				if from == nil || to == nil {
					continue
				}
				// A rule that lets in what it names is drawn the way the traffic goes (ADR 0119).
				if letsIn(typed.Type) {
					from, to = to, from
				}
				status := core.Unknown
				if len(typed.Statuses) > 0 {
					status = typed.Statuses[0].Name
				}
				label := said.relationship(typed.Type)
				if dependency(typed.Type) {
					if word, found := said.reached[to.family]; found {
						label = word
					}
				}
				if typed.Count > 1 {
					label += " ×" + strconv.Itoa(typed.Count)
				}
				if status == core.Inference {
					label += said.inferred
				}
				width := "strokeWidth=1.5;"
				if typed.Count > 3 {
					width = "strokeWidth=2.5;"
				}
				f++
				cell(attributes{{"id", box + "f" + strconv.Itoa(f)}, {"label", label}, {"types", typed.Type + " " + strconv.Itoa(typed.Count)}, {"status", status}, {"atlasIds", strings.Join(typed.RelationshipIDs, " ")}},
					`<mxCell value="`+escape(label)+`" style="`+escape(edgeBase+width+lineOf[status])+`" edge="1" parent="`+box+`" source="`+from.cell+`" target="`+to.cell+`">`+labelAlong(n)+`</mxCell>`)
				report.Edges++
			}
		}
		top += height + environmentGap
	}
	note := said.note
	out.WriteString(`        <mxCell id="note" value="` + escape(note) + `" style="` + escape(noteStyle+"whiteSpace=wrap;") + `" vertex="1" parent="1">` + geometry(padding, top, max(widest, 600), 60) + "</mxCell>\n")
	out.WriteString("      </root>\n    </mxGraphModel>\n  </diagram>\n</mxfile>\n")
	return out.String(), report
}
