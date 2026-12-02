// Package svgicon reads an icon a person downloaded and keeps of it only shapes: the elements
// and attributes that draw, from a list, with values that cannot name anything outside the
// icon. What it keeps is data, which the explorer turns back into elements one by one; no text
// of the file is ever parsed as markup in the page (ADR 0020).
//
// The package computes. It is handed the text of a file.
package svgicon

import (
	"encoding/xml"
	"errors"
	"regexp"
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// Bounds of one icon.
const (
	MaxElements = 2000
	MaxDepth    = 32
)

const svgNamespace = "http://www.w3.org/2000/svg"

// The elements that are kept, and those that are left out with everything inside them.
var kept = map[string]bool{
	"g": true, "defs": true, "path": true, "rect": true, "circle": true, "ellipse": true, "line": true,
	"polyline": true, "polygon": true, "linearGradient": true, "radialGradient": true, "stop": true,
}

// Elements that draw something; an icon must have one.
var drawing = map[string]bool{"path": true, "rect": true, "circle": true, "ellipse": true, "line": true, "polyline": true, "polygon": true}

var (
	geometry  = regexp.MustCompile(`^[0-9A-Za-z.,+\-\s%]*$`)
	number    = regexp.MustCompile(`^[0-9.eE+\-]+%?$`)
	keyword   = regexp.MustCompile(`^[A-Za-z-]+$`)
	colour    = regexp.MustCompile(`^(#[0-9A-Fa-f]{3,8}|[A-Za-z]+|rgba?\([0-9.,\s%]+\))$`)
	reference = regexp.MustCompile(`^url\(#([A-Za-z0-9_.-]+)\)$`)
	transform = regexp.MustCompile(`^((matrix|translate|scale|rotate|skewX|skewY)\s*\([0-9eE.,+\-\s]*\)[\s,]*)+$`)
	name      = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	viewBox   = regexp.MustCompile(`^\s*-?[0-9.]+([\s,]+-?[0-9.]+){3}\s*$`)
	length    = regexp.MustCompile(`^([0-9.]+)(px)?$`)
)

// What each attribute may hold.
var attributes = map[string]*regexp.Regexp{
	"d": geometry, "x": geometry, "y": geometry, "x1": geometry, "y1": geometry, "x2": geometry, "y2": geometry,
	"cx": geometry, "cy": geometry, "r": geometry, "rx": geometry, "ry": geometry, "fx": geometry, "fy": geometry,
	"width": geometry, "height": geometry, "points": geometry, "offset": geometry,
	"fill": nil, "stroke": nil, "stop-color": nil,
	"stroke-width": number, "opacity": number, "fill-opacity": number, "stroke-opacity": number, "stop-opacity": number,
	"stroke-miterlimit": number,
	"stroke-linecap":    keyword, "stroke-linejoin": keyword, "fill-rule": keyword, "clip-rule": keyword,
	"gradientUnits": keyword, "spreadMethod": keyword,
	"transform": transform, "gradientTransform": transform,
}

// Paint: a colour, or a gradient of the same icon.
var paints = map[string]bool{"fill": true, "stroke": true, "stop-color": true}

// Element is one kept element.
type Element struct {
	Tag      string
	Attrs    [][2]string
	Children []Element
}

// Icon is what is kept of a file.
type Icon struct {
	ViewBox  string
	Elements []Element
}

// JSON returns the icon as the explorer reads it.
func (i *Icon) JSON() any {
	var elements func([]Element) []any
	elements = func(list []Element) []any {
		out := make([]any, len(list))
		for n, element := range list {
			attrs := jsonx.Object{}
			for _, pair := range element.Attrs {
				attrs = append(attrs, jsonx.Member{Key: pair[0], Value: pair[1]})
			}
			out[n] = jsonx.Object{{Key: "tag", Value: element.Tag}, {Key: "attrs", Value: attrs}, {Key: "children", Value: elements(element.Children)}}
		}
		return out
	}
	return jsonx.Object{{Key: "viewBox", Value: i.ViewBox}, {Key: "elements", Value: elements(i.Elements)}}
}

// Parse reads the text of an SVG file. Every ID it keeps starts with the prefix, so that the
// icons of one page do not name each other's gradients.
func Parse(text, prefix string) (*Icon, error) {
	if strings.Contains(text, "<!ENTITY") {
		return nil, errors.New("the file declares an entity")
	}
	decoder := xml.NewDecoder(strings.NewReader(text))
	decoder.Strict = true
	icon := &Icon{}
	ids := map[string]bool{}
	count, draws := 0, false
	var root bool

	// read reads the children of an element up to its end. Each kept child is appended.
	var read func(depth int, keep bool) ([]Element, error)
	read = func(depth int, keep bool) ([]Element, error) {
		var children []Element
		for {
			token, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			switch t := token.(type) {
			case xml.EndElement:
				return children, nil
			case xml.StartElement:
				if count++; count > MaxElements {
					return nil, errors.New("the file has too many elements")
				}
				if depth+1 > MaxDepth {
					return nil, errors.New("the file nests too deeply")
				}
				keepThis := keep && kept[t.Name.Local] && (t.Name.Space == svgNamespace || t.Name.Space == "")
				inner, err := read(depth+1, keepThis)
				if err != nil {
					return nil, err
				}
				if !keepThis {
					continue
				}
				element := Element{Tag: t.Name.Local, Attrs: attributesOf(t, prefix, ids), Children: inner}
				draws = draws || drawing[element.Tag]
				children = append(children, element)
			}
		}
	}
	for {
		token, err := decoder.Token()
		if err != nil {
			return nil, errors.New("the file is not an SVG document")
		}
		start, isStart := token.(xml.StartElement)
		if !isStart {
			continue
		}
		if root || start.Name.Local != "svg" || start.Name.Space != svgNamespace {
			return nil, errors.New("the file is not an SVG document")
		}
		root = true
		icon.ViewBox = sizeOf(start)
		if icon.Elements, err = read(1, true); err != nil {
			return nil, errors.New("the file cannot be read as an icon: " + err.Error())
		}
		break
	}
	if icon.ViewBox == "" {
		return nil, errors.New("the file says neither its viewBox nor its size")
	}
	if !draws {
		return nil, errors.New("the file draws nothing that is kept")
	}
	icon.Elements = resolve(icon.Elements, prefix, ids)
	return icon, nil
}

func sizeOf(start xml.StartElement) string {
	var width, height string
	for _, a := range start.Attr {
		switch a.Name.Local {
		case "viewBox":
			if viewBox.MatchString(a.Value) {
				return strings.Join(strings.Fields(strings.ReplaceAll(a.Value, ",", " ")), " ")
			}
		case "width":
			width = a.Value
		case "height":
			height = a.Value
		}
	}
	w, h := length.FindStringSubmatch(width), length.FindStringSubmatch(height)
	if w == nil || h == nil {
		return ""
	}
	return "0 0 " + w[1] + " " + h[1]
}

// attributesOf keeps the attributes of an element that draw, and the declarations of its style
// attribute that do, in place of an attribute of the same name.
func attributesOf(start xml.StartElement, prefix string, ids map[string]bool) [][2]string {
	var out [][2]string
	set := func(key, value string) {
		value = strings.TrimSpace(value)
		pattern, known := attributes[key]
		switch {
		case !known:
			return
		case paints[key]:
			if !colour.MatchString(value) && !reference.MatchString(value) {
				return
			}
		case !pattern.MatchString(value):
			return
		}
		for i := range out {
			if out[i][0] == key {
				out[i][1] = value
				return
			}
		}
		out = append(out, [2]string{key, value})
	}
	var style string
	for _, a := range start.Attr {
		switch {
		case a.Name.Space != "":
		case a.Name.Local == "id":
			if (start.Name.Local == "linearGradient" || start.Name.Local == "radialGradient") && name.MatchString(a.Value) {
				ids[a.Value] = true
				out = append(out, [2]string{"id", prefix + a.Value})
			}
		case a.Name.Local == "style":
			style = a.Value
		default:
			set(a.Name.Local, a.Value)
		}
	}
	for _, declaration := range strings.Split(style, ";") {
		if key, value, found := strings.Cut(declaration, ":"); found {
			set(strings.TrimSpace(key), value)
		}
	}
	return out
}

// resolve points a paint at a gradient of this icon by its new ID, and drops a paint that names
// a gradient the icon does not have.
func resolve(elements []Element, prefix string, ids map[string]bool) []Element {
	for i := range elements {
		var attrs [][2]string
		for _, pair := range elements[i].Attrs {
			if found := reference.FindStringSubmatch(pair[1]); found != nil && paints[pair[0]] {
				if !ids[found[1]] {
					continue
				}
				pair[1] = "url(#" + prefix + found[1] + ")"
			}
			attrs = append(attrs, pair)
		}
		if attrs == nil {
			attrs = [][2]string{}
		}
		elements[i].Attrs = attrs
		elements[i].Children = resolve(elements[i].Children, prefix, ids)
	}
	if elements == nil {
		return []Element{}
	}
	return elements
}
