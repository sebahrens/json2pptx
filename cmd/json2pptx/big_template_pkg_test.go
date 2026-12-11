package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Package-level helpers for the large-template generation tests
// (go-slide-creator-34943): a decoded view of a slide's shapes and structural
// checks over a generated package, with no LibreOffice involved.

type bigShape struct {
	Kind   string // sp, pic, graphicFrame
	ID     string
	Name   string
	PhType string // "" when not a placeholder, "obj" when the type is implicit
	PhIdx  string // "" when the placeholder carries no idx
	IsPh   bool
	Text   string
	Rot    string // rot attribute of the first xfrm
	Geom   string // first prstGeom preset
	// X, Y, W, H is the first off/ext frame in EMU (HasFrame when one was found).
	X, Y, W, H int
	HasFrame   bool
}

func hasAttr(e xml.StartElement, name string) bool {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return true
		}
	}
	return false
}

func attrInt(e xml.StartElement, name string) int {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			n, _ := strconv.Atoi(a.Value)
			return n
		}
	}
	return 0
}

// slideShapes decodes the shapes of one slide part in document order.
func slideShapes(t testing.TB, data []byte) []bigShape {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	var out []bigShape
	var cur *bigShape
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatalf("slide xml: %v", err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			name := e.Name.Local
			if cur == nil {
				if name == "sp" || name == "pic" || name == "graphicFrame" {
					cur = &bigShape{Kind: name}
				}
				continue
			}
			switch name {
			case "cNvPr":
				if cur.ID == "" {
					for _, a := range e.Attr {
						switch a.Name.Local {
						case "id":
							cur.ID = a.Value
						case "name":
							cur.Name = a.Value
						}
					}
				}
			case "ph":
				cur.IsPh, cur.PhType = true, "obj"
				for _, a := range e.Attr {
					switch a.Name.Local {
					case "type":
						cur.PhType = a.Value
					case "idx":
						cur.PhIdx = a.Value
					}
				}
			case "xfrm":
				if cur.Rot == "" {
					for _, a := range e.Attr {
						if a.Name.Local == "rot" {
							cur.Rot = a.Value
						}
					}
				}
			case "off":
				if !cur.HasFrame {
					cur.X, cur.Y = attrInt(e, "x"), attrInt(e, "y")
				}
			case "ext":
				if !cur.HasFrame && hasAttr(e, "cx") {
					cur.W, cur.H = attrInt(e, "cx"), attrInt(e, "cy")
					cur.HasFrame = true
				}
			case "prstGeom":
				if cur.Geom == "" {
					for _, a := range e.Attr {
						if a.Name.Local == "prst" {
							cur.Geom = a.Value
						}
					}
				}
			}
		case xml.CharData:
			if cur != nil {
				cur.Text += string(e) // whitespace between tags is included; assert with Contains
			}
		case xml.EndElement:
			if cur != nil && e.Name.Local == cur.Kind {
				out = append(out, *cur)
				cur = nil
			}
		}
	}
}

func findPh(shapes []bigShape, phType, idx string) *bigShape {
	for i := range shapes {
		s := &shapes[i]
		if s.IsPh && (phType == "" || s.PhType == phType) && s.PhIdx == idx {
			return s
		}
	}
	return nil
}

// bigPackage is a generated deck read into memory.
type bigPackage struct {
	files map[string][]byte
	names []string
}

func readBigPackage(t testing.TB, data []byte) *bigPackage {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	p := &bigPackage{files: map[string][]byte{}}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if _, dup := p.files[f.Name]; dup {
			t.Errorf("duplicate zip entry %s", f.Name)
		}
		p.files[f.Name] = b
		p.names = append(p.names, f.Name)
	}
	sort.Strings(p.names)
	return p
}

type bigRel struct {
	ID, Type, Target, Mode string
}

func parseRels(t testing.TB, data []byte) []bigRel {
	t.Helper()
	var doc struct {
		Rels []struct {
			ID     string `xml:"Id,attr"`
			Type   string `xml:"Type,attr"`
			Target string `xml:"Target,attr"`
			Mode   string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var out []bigRel
	for _, r := range doc.Rels {
		out = append(out, bigRel{r.ID, r.Type, r.Target, r.Mode})
	}
	return out
}

// resolveTarget resolves a relationship target against the part owning the rels.
func resolveTarget(owner, target string) string {
	if strings.HasPrefix(target, "/") {
		return strings.TrimPrefix(target, "/")
	}
	return path.Clean(path.Join(path.Dir(owner), target))
}

// ownerOfRels maps "ppt/slides/_rels/slide1.xml.rels" to "ppt/slides/slide1.xml".
func ownerOfRels(relsName string) string {
	if relsName == "_rels/.rels" {
		return ""
	}
	dir, file := path.Split(relsName)
	return path.Join(path.Dir(strings.TrimSuffix(dir, "/")), strings.TrimSuffix(file, ".rels"))
}

// danglingRels lists every internal relationship whose target part is absent.
func (p *bigPackage) danglingRels(t testing.TB) []string {
	t.Helper()
	var bad []string
	for _, name := range p.names {
		if !strings.HasSuffix(name, ".rels") {
			continue
		}
		owner := ownerOfRels(name)
		for _, r := range parseRels(t, p.files[name]) {
			if r.Mode == "External" {
				continue
			}
			target := resolveTarget(owner, r.Target)
			if _, ok := p.files[target]; !ok {
				bad = append(bad, name+" "+r.ID+" -> "+target)
			}
		}
	}
	return bad
}

// orphanMedia lists ppt/media parts no relationship points at.
func (p *bigPackage) orphanMedia(t testing.TB) []string {
	t.Helper()
	referenced := map[string]bool{}
	for _, name := range p.names {
		if !strings.HasSuffix(name, ".rels") {
			continue
		}
		owner := ownerOfRels(name)
		for _, r := range parseRels(t, p.files[name]) {
			if r.Mode != "External" {
				referenced[resolveTarget(owner, r.Target)] = true
			}
		}
	}
	var orphans []string
	for _, name := range p.names {
		if strings.HasPrefix(name, "ppt/media/") && !referenced[name] {
			orphans = append(orphans, name)
		}
	}
	return orphans
}

// mediaHashes returns the SHA-256 digests of every ppt/media part.
func (p *bigPackage) mediaHashes() map[string]string {
	out := map[string]string{}
	for _, name := range p.names {
		if strings.HasPrefix(name, "ppt/media/") {
			sum := sha256.Sum256(p.files[name])
			out[hex.EncodeToString(sum[:])] = name
		}
	}
	return out
}

// duplicateShapeIDs lists, per slide part, the cNvPr ids used twice.
func (p *bigPackage) duplicateShapeIDs(t testing.TB) []string {
	t.Helper()
	var bad []string
	for _, name := range p.names {
		if !strings.HasPrefix(name, "ppt/slides/slide") || !strings.HasSuffix(name, ".xml") {
			continue
		}
		seen := map[string]bool{}
		dec := xml.NewDecoder(bytes.NewReader(p.files[name]))
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			if e, ok := tok.(xml.StartElement); ok && e.Name.Local == "cNvPr" {
				for _, a := range e.Attr {
					if a.Name.Local == "id" {
						if seen[a.Value] {
							bad = append(bad, name+" id "+a.Value)
						}
						seen[a.Value] = true
					}
				}
			}
		}
	}
	return bad
}
