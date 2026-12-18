package slides

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

type orgEntry struct{ id, name, title, parent string }
type orgResolution struct {
	entries       []orgEntry
	children      map[string][]string
	root          string
	path, problem string
	hard          bool
}

// The org-chart pattern draws every node at full size or refuses with the
// node it could not fit, so these are the budgets it is built for; a tree past
// them keeps every named node as an indented list.
const (
	orgMaxNodes    = 16
	orgMaxDepth    = 5
	orgMaxSiblings = 8
	orgLabelMax    = 80
)

// leaves counts the nodes with no reports: each takes its own slot across the
// slide, so their number sets the box width every label must fit.
func (r orgResolution) leaves() int {
	n := 0
	for _, e := range r.entries {
		if len(r.children[e.id]) == 0 {
			n++
		}
	}
	return n
}

// orgLabelBudget is the name and title length that still fits a box when n
// leaves share the slide width (measured with a name and a title of that length
// on a 16:9 template; wider tiers shrink the box, never the type).
func orgLabelBudget(n int) int {
	switch {
	case n <= 5:
		return orgLabelMax
	case n == 6:
		return 60
	case n == 7:
		return 50
	}
	return 40
}

func resolveOrg(body map[string]any) orgResolution {
	raw, ok := body["nodes"].([]any)
	if !ok {
		return orgResolution{path: "nodes", problem: "nodes must be an array", hard: true}
	}
	if len(raw) == 0 {
		return orgResolution{path: "nodes", problem: "provide at least one named node", hard: true}
	}
	r := orgResolution{children: map[string][]string{}}
	byID := map[string]int{}
	for i, item := range raw {
		e, path, problem := parseOrgEntry(item, i)
		if problem != "" {
			return orgResolution{path: path, problem: problem, hard: true}
		}
		if _, exists := byID[e.id]; exists {
			return orgResolution{path: fmt.Sprintf("nodes[%d].id", i), problem: "id must be unique", hard: true}
		}
		byID[e.id] = i
		r.entries = append(r.entries, e)
	}
	var roots []string
	for i, e := range r.entries {
		if e.parent == "" {
			roots = append(roots, e.id)
			if r.root == "" {
				r.root = e.id
			}
			continue
		}
		if _, exists := byID[e.parent]; !exists {
			return orgResolution{path: fmt.Sprintf("nodes[%d].parent", i), problem: "parent must name an existing node id", hard: true}
		}
		r.children[e.parent] = append(r.children[e.parent], e.id)
	}
	if r.root == "" {
		return orgResolution{path: "nodes", problem: "at least one root node must omit parent", hard: true}
	}
	visited := map[string]bool{}
	var walk func(string, int)
	maxDepth := 0
	walk = func(id string, depth int) {
		if visited[id] {
			return
		}
		visited[id] = true
		if depth > maxDepth {
			maxDepth = depth
		}
		for _, child := range r.children[id] {
			walk(child, depth+1)
		}
	}
	for _, root := range roots {
		walk(root, 1)
	}
	if len(visited) != len(r.entries) {
		return orgResolution{path: "nodes", problem: "nodes must form one connected reporting tree without cycles", hard: true}
	}
	if len(r.entries) > orgMaxNodes {
		r.path = "nodes"
		r.problem = fmt.Sprintf("%d nodes exceed the %d-node visual budget", len(r.entries), orgMaxNodes)
		return r
	}
	if maxDepth > orgMaxDepth {
		r.path = "nodes"
		r.problem = "tree exceeds five reporting levels"
		return r
	}
	labelMax := orgLabelBudget(r.leaves())
	for i, e := range r.entries {
		if utf8.RuneCountInString(e.name) > labelMax {
			r.path = fmt.Sprintf("nodes[%d].name", i)
			r.problem = fmt.Sprintf("name exceeds %d characters (the limit with %d boxes side by side)", labelMax, r.leaves())
			return r
		}
		if utf8.RuneCountInString(e.title) > labelMax {
			r.path = fmt.Sprintf("nodes[%d].title", i)
			r.problem = fmt.Sprintf("title exceeds %d characters (the limit with %d boxes side by side)", labelMax, r.leaves())
			return r
		}
		if len(r.children[e.id]) > orgMaxSiblings {
			r.path = fmt.Sprintf("nodes[%d]", i)
			r.problem = fmt.Sprintf("node has more than %d direct reports", orgMaxSiblings)
			return r
		}
	}
	return r
}

func parseOrgEntry(item any, i int) (orgEntry, string, string) {
	path := fmt.Sprintf("nodes[%d]", i)
	obj, ok := item.(map[string]any)
	if !ok {
		return orgEntry{}, path, "node must be an object"
	}
	id, ok := obj["id"].(string)
	if !ok || strings.TrimSpace(id) == "" {
		return orgEntry{}, path + ".id", "id must be a non-empty string"
	}
	name, ok := obj["name"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return orgEntry{}, path + ".name", "name must be a non-empty string"
	}
	e := orgEntry{id: strings.TrimSpace(id), name: strings.TrimSpace(name)}
	if v, present := obj["title"]; present {
		s, ok := v.(string)
		if !ok {
			return orgEntry{}, path + ".title", "title must be a string"
		}
		e.title = strings.TrimSpace(s)
	}
	if v, present := obj["parent"]; present {
		s, ok := v.(string)
		if !ok {
			return orgEntry{}, path + ".parent", "parent must be a string"
		}
		e.parent = strings.TrimSpace(s)
	}
	return e, "", ""
}

// OrgLoneRoot is a node with no parent and no reports in a chart that has other
// roots: drawn as a box beside the tree, joined to nothing.
type OrgLoneRoot struct {
	Index int
	Name  string
}

// OrgLoneRoots lists the nodes of a chart with several roots that neither
// report to anyone nor have reports (go-slide-creator-jy4s9). A second root
// that heads its own reports is a second tree and is not listed.
func OrgLoneRoots(body map[string]any) []OrgLoneRoot {
	r := resolveOrg(body)
	if r.root == "" {
		return nil
	}
	roots := 0
	for _, e := range r.entries {
		if e.parent == "" {
			roots++
		}
	}
	if roots < 2 {
		return nil
	}
	var out []OrgLoneRoot
	for i, e := range r.entries {
		if e.parent == "" && len(r.children[e.id]) == 0 {
			out = append(out, OrgLoneRoot{Index: i, Name: e.name})
		}
	}
	return out
}

func OrgFits(body map[string]any) bool { return resolveOrg(body).problem == "" }
func OrgIssue(body map[string]any) (string, string, bool) {
	r := resolveOrg(body)
	return r.path, r.problem, r.hard
}

func CompileOrg(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	r := resolveOrg(in.Body)
	if r.problem != "" || in.Layout == "content" {
		return compileOrgFallback(in)
	}
	nodes := make([]map[string]any, 0, len(r.entries))
	for _, e := range r.entries {
		node := map[string]any{"id": e.id, "name": e.name}
		if e.title != "" {
			node["title"] = e.title
		}
		if e.parent != "" {
			node["parent"] = e.parent
		}
		nodes = append(nodes, node)
	}
	values, err := json.Marshal(map[string]any{"nodes": nodes})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal org-chart values: %w", err)
	}
	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "blank-title", Pattern: &deckinput.PatternInput{Name: "org-chart", Values: values}}
	links := titleLink(slide, in)
	links = append(links, SourceLink{RawPath: in.rawSlide() + ".pattern.values.nodes", SemanticPath: in.semSlide() + ".nodes"})
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

func compileOrgFallback(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	r := resolveOrg(in.Body)
	depth := map[string]int{}
	var markDepth func(string, int)
	markDepth = func(id string, level int) {
		if _, seen := depth[id]; seen {
			return
		}
		depth[id] = level
		for _, child := range r.children[id] {
			markDepth(child, level+1)
		}
	}
	if r.root != "" {
		markDepth(r.root, 0)
	}
	names := map[string]string{}
	for _, e := range r.entries {
		names[e.id] = e.name
	}
	raw, _ := in.Body["nodes"].([]any)
	bullets := make([]string, 0, len(raw))
	for _, item := range raw {
		obj, ok := item.(map[string]any)
		if !ok {
			bullets = append(bullets, fmt.Sprint(item))
			continue
		}
		id, _ := obj["id"].(string)
		line := strings.Repeat("↳ ", depth[id]) + fmt.Sprint(obj["name"])
		if v, present := obj["title"]; present {
			line += " — " + fmt.Sprint(v)
		}
		if v, present := obj["parent"]; present && fmt.Sprint(v) != "" {
			parent := fmt.Sprint(v)
			if name := names[parent]; name != "" {
				parent = name
			}
			line += " (reports to " + parent + ")"
		}
		bullets = append(bullets, line)
	}
	if len(bullets) == 0 {
		return CompileFallback(in)
	}
	return bulletFallback(in, "nodes", bullets)
}
