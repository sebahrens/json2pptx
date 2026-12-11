package stencil

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// node is one element of a parsed part, remembering the byte range it
// occupies in the source so edits can splice the original bytes instead of
// re-serialising (which would rewrite namespace prefixes).
type node struct {
	Prefix   string // namespace prefix as written ("p", "a", ...)
	Local    string
	Attrs    []xml.Attr // Name.Space holds the written prefix
	Start    int        // offset of '<'
	End      int        // offset just past '>' of the end tag
	Children []*node
	Text     string // concatenated direct character data
}

// attr returns the value of an unprefixed attribute.
func (n *node) attr(local string) string {
	for _, a := range n.Attrs {
		if a.Name.Space == "" && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// child returns the first direct child with the given local name.
func (n *node) child(local string) *node {
	for _, c := range n.Children {
		if c.Local == local {
			return c
		}
	}
	return nil
}

// walk visits n and every descendant in document order.
func (n *node) walk(fn func(*node)) {
	fn(n)
	for _, c := range n.Children {
		c.walk(fn)
	}
}

// parseTree parses data into an element tree with byte ranges. It also
// returns the xmlns declarations of the root element (prefix -> URI).
func parseTree(data []byte) (*node, map[string]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	var stack []*node
	var root *node
	ns := map[string]string{}
	for {
		before := int(dec.InputOffset())
		tok, err := dec.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("parse xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{Prefix: t.Name.Space, Local: t.Name.Local, Attrs: t.Attr, Start: before}
			if len(stack) == 0 {
				root = n
				for _, a := range t.Attr {
					if a.Name.Space == "xmlns" {
						ns[a.Name.Local] = a.Value
					}
				}
			} else {
				p := stack[len(stack)-1]
				p.Children = append(p.Children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, nil, fmt.Errorf("parse xml: unbalanced end element %s", t.Name.Local)
			}
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			n.End = int(dec.InputOffset())
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(t)
			}
		}
	}
	if root == nil {
		return nil, nil, fmt.Errorf("parse xml: no root element")
	}
	if len(stack) != 0 {
		return nil, nil, fmt.Errorf("parse xml: unclosed element %s", stack[len(stack)-1].Local)
	}
	return root, ns, nil
}

// shapeKinds are the spTree children that carry a cNvPr and are cloned.
var shapeKinds = map[string]bool{"sp": true, "grpSp": true, "cxnSp": true, "pic": true, "graphicFrame": true}

func (n *node) isShape() bool { return shapeKinds[n.Local] && n.Prefix == "p" }

// nvProps returns the name and id of a shape's cNvPr.
func (n *node) nvProps() (name string, id string) {
	if len(n.Children) == 0 {
		return "", ""
	}
	c := n.Children[0].child("cNvPr")
	if c == nil {
		return "", ""
	}
	return c.attr("name"), c.attr("id")
}

// isPlaceholder reports whether the shape is a layout placeholder (nvPr/ph).
func (n *node) isPlaceholder() bool {
	if len(n.Children) == 0 {
		return false
	}
	if p := n.Children[0].child("nvPr"); p != nil {
		return p.child("ph") != nil
	}
	return false
}

// paragraphsText returns the a:t text of each a:p under n, one entry per paragraph.
func (n *node) paragraphsText() []string {
	var out []string
	n.walk(func(c *node) {
		if c.Local != "p" || c.Prefix != "a" {
			return
		}
		var sb strings.Builder
		c.walk(func(t *node) {
			if t.Local == "t" && t.Prefix == "a" {
				sb.WriteString(t.Text)
			}
		})
		out = append(out, sb.String())
	})
	return out
}
