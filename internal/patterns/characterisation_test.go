package patterns

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// Characterisation harness for the validation / decode refactors of the
// pattern package (go-slide-creator-mqez3, go-slide-creator-3dthi). For every
// registered pattern it feeds the exemplar plus a fixed battery of malformed
// inputs through Validate and Expand and snapshots the resulting errors
// (code, path, message, fix) and a digest of the expanded grid into
// testdata/characterisation/<pattern>.golden.txt. A behaviour-preserving
// refactor leaves every golden byte-identical.
//
// Regenerate (only for an intentional, reviewed difference):
//
//	CHARACTERISE_UPDATE=1 go test ./internal/patterns -run TestCharacterisation
//
// The expanded-grid digest rounds floats (charStableJSON), so the goldens hold
// on every platform and CPU the project builds for and the test runs in CI.

type charLine struct{ key, val string }

func charErrText(err error) string {
	if err == nil {
		return "ok"
	}
	var out []string
	var walk func(e error)
	walk = func(e error) {
		if j, ok := e.(interface{ Unwrap() []error }); ok {
			for _, c := range j.Unwrap() {
				walk(c)
			}
			return
		}
		if ve, ok := e.(*ValidationError); ok {
			b, _ := json.Marshal(ve)
			out = append(out, fmt.Sprintf("VE %s src=%q authored=%v", b, ve.Source, ve.Authored))
			return
		}
		var ve *ValidationError
		if errors.As(e, &ve) {
			out = append(out, "WRAPPED "+e.Error())
			return
		}
		out = append(out, "ERR "+e.Error())
	}
	walk(err)
	return strings.Join(out, " || ")
}

func charSafe(f func() string) (s string) {
	defer func() {
		if r := recover(); r != nil {
			s = fmt.Sprintf("PANIC %v", r)
		}
	}()
	return f()
}

type charPath []any // string keys / int indices

func (p charPath) String() string {
	var sb strings.Builder
	for _, s := range p {
		switch v := s.(type) {
		case string:
			sb.WriteString("." + v)
		case int:
			fmt.Fprintf(&sb, "[%d]", v)
		}
	}
	return sb.String()
}

// charLeaves lists every path in v (objects and arrays included) to depth 4.
func charLeaves(v any, p charPath, out *[]charPath) {
	if len(p) > 0 {
		*out = append(*out, append(charPath(nil), p...))
	}
	if len(p) >= 4 {
		return
	}
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			charLeaves(t[k], append(p[:len(p):len(p)], k), out)
		}
	case []any:
		for i := 0; i < len(t) && i < 2; i++ {
			charLeaves(t[i], append(p[:len(p):len(p)], i), out)
		}
	}
}

func charDeepCopy(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

func charGet(root any, p charPath) any {
	cur := root
	for _, seg := range p {
		switch k := seg.(type) {
		case string:
			m, ok := cur.(map[string]any)
			if !ok {
				return nil
			}
			cur = m[k]
		case int:
			a, ok := cur.([]any)
			if !ok || k >= len(a) {
				return nil
			}
			cur = a[k]
		}
	}
	return cur
}

// charSet returns a copy of root with the node at p replaced (del removes it).
func charSet(root any, p charPath, val any, del bool) any {
	root = charDeepCopy(root)
	if len(p) == 0 {
		return root
	}
	parent := charGet(root, p[:len(p)-1])
	switch k := p[len(p)-1].(type) {
	case string:
		if m, ok := parent.(map[string]any); ok {
			if del {
				delete(m, k)
			} else {
				m[k] = val
			}
		}
	case int:
		if a, ok := parent.([]any); ok && k < len(a) {
			if !del {
				a[k] = val
				return root
			}
			na := append(append([]any{}, a[:k]...), a[k+1:]...)
			return charSet(root, p[:len(p)-1], na, false)
		}
	}
	return root
}

type charMutation struct {
	name string
	val  any
	del  bool
}

func charMutations(node any) []charMutation {
	ms := []charMutation{
		{name: "delete", del: true},
		{name: "null", val: nil},
		{name: "empty-string", val: ""},
		{name: "blank-string", val: "   "},
		{name: "long-string", val: strings.Repeat("x", 300)},
		{name: "huge-string", val: strings.Repeat("word ", 400)},
		{name: "num-neg", val: -1},
		{name: "num-zero", val: 0},
		{name: "num-big", val: 99999},
		{name: "num-frac", val: 2.5},
		{name: "bool", val: true},
		{name: "empty-array", val: []any{}},
		{name: "empty-object", val: map[string]any{}},
		{name: "bogus-enum", val: "bogus"},
	}
	if a, ok := node.([]any); ok && len(a) > 0 {
		for _, n := range []int{1, 2, 3, 5, 7, 9, 13, 25} {
			rep := make([]any, n)
			for i := range rep {
				rep[i] = charDeepCopy(a[i%len(a)])
			}
			ms = append(ms, charMutation{name: fmt.Sprintf("repeat-%d", n), val: rep})
		}
	}
	return ms
}

type charEnv struct {
	p   Pattern
	ctx ExpandContext
}

func (e charEnv) decode(j any, newf func() any) (any, string) {
	t := newf()
	if t == nil {
		return nil, "nil-type"
	}
	b, _ := json.Marshal(j)
	if err := json.Unmarshal(b, t); err != nil {
		return nil, "decode: " + err.Error()
	}
	return t, ""
}

func (e charEnv) validate(v, o any, cells map[int]any) string {
	return charSafe(func() string { return charErrText(e.p.Validate(v, o, cells)) })
}

func (e charEnv) expand(v, o any, cells map[int]any) string {
	return charSafe(func() string {
		g, err := e.p.Expand(e.ctx, v, o, cells)
		if err != nil {
			return "expand-err " + charErrText(err)
		}
		s := fmt.Sprintf("grid %x", sha256.Sum256(charStableJSON(g)))[:21]
		if w, ok := e.p.(PostExpandWarner); ok {
			s += fmt.Sprintf(" warnings=%q", w.PostExpandWarnings(e.ctx, v, o))
		}
		return s
	})
}

// both runs Validate and, when it passes, Expand.
func (e charEnv) both(v, o any, cells map[int]any) string {
	s := "validate=" + e.validate(v, o, cells)
	if s == "validate=ok" {
		s += " expand=" + e.expand(v, o, cells)
	}
	return s
}

// charStableJSON marshals v with every float rounded to four decimals. Geometry
// is computed in float64, and the last bits depend on whether the compiler
// fuses multiply-adds (arm64 does, amd64 without GOAMD64=v3 does not), so a hash
// of the raw encoding recorded on one CPU differs on another. A tenth of a
// thousandth of a point is far below anything a slide can show, so a real
// geometry change still moves the hash while the instruction set cannot.
func charStableJSON(v any) []byte {
	raw, _ := json.Marshal(v)
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return raw
	}
	out, _ := json.Marshal(charRoundFloats(tree))
	return out
}

func charRoundFloats(v any) any {
	switch x := v.(type) {
	case float64:
		return math.Round(x*1e4) / 1e4
	case []any:
		for i := range x {
			x[i] = charRoundFloats(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = charRoundFloats(x[k])
		}
	}
	return v
}

func charPatternLines(p Pattern, ctx ExpandContext) []charLine {
	e := charEnv{p: p, ctx: ctx}
	var lines []charLine
	add := func(k, v string) { lines = append(lines, charLine{k, v}) }

	// Exemplar (when the pattern provides one).
	var exemplar any
	if ex, ok := p.(interface{ ExemplarValues() any }); ok {
		exemplar = ex.ExemplarValues()
	}
	var exJSON any
	if exemplar != nil {
		b, _ := json.Marshal(exemplar)
		_ = json.Unmarshal(b, &exJSON)
		add("exemplar", e.both(exemplar, nil, nil))
		if o := p.NewOverrides(); o != nil {
			add("exemplar+empty-overrides", e.both(exemplar, o, nil))
		}
	}
	zeroV := p.NewValues()
	add("zero-values", e.both(zeroV, nil, nil))

	// Wrong Go types / nils for values, overrides and cell overrides.
	type odd struct{ A int }
	var typedNilV any
	if vt := reflect.TypeOf(p.NewValues()); vt != nil {
		typedNilV = reflect.Zero(vt).Interface()
	}
	oddVals := []struct {
		n string
		v any
	}{{"nil", nil}, {"string", "x"}, {"struct", &odd{}}, {"typed-nil", typedNilV}, {"map", map[string]any{"a": 1}}}
	for _, ov := range oddVals {
		add("values-"+ov.n+"/validate", e.validate(ov.v, nil, nil))
		add("values-"+ov.n+"/expand", e.expand(ov.v, nil, nil))
	}
	base := exemplar
	if base == nil {
		base = zeroV
	}
	var typedNilO any
	if ot := reflect.TypeOf(p.NewOverrides()); ot != nil {
		typedNilO = reflect.Zero(ot).Interface()
	}
	oddOvr := []struct {
		n string
		o any
	}{{"string", "x"}, {"struct", &odd{}}, {"typed-nil", typedNilO}, {"map", map[string]any{"a": 1}}}
	for _, ov := range oddOvr {
		add("overrides-"+ov.n+"/validate", e.validate(base, ov.o, nil))
		add("overrides-"+ov.n+"/expand", e.expand(base, ov.o, nil))
	}
	for _, cv := range []struct {
		n string
		c map[int]any
	}{{"string", map[int]any{0: "x"}}, {"struct", map[int]any{0: &odd{}}}, {"far-index", map[int]any{999: p.NewCellOverride()}}, {"neg-index", map[int]any{-1: p.NewCellOverride()}}} {
		add("cell-overrides-"+cv.n+"/validate", e.validate(base, nil, cv.c))
		add("cell-overrides-"+cv.n+"/expand", e.expand(base, nil, cv.c))
	}

	// Values mutations over the exemplar JSON.
	if exJSON != nil {
		var paths []charPath
		charLeaves(exJSON, nil, &paths)
		for _, lp := range paths {
			node := charGet(exJSON, lp)
			for _, m := range charMutations(node) {
				mut := charSet(exJSON, lp, m.val, m.del)
				v, derr := e.decode(mut, p.NewValues)
				key := "values" + lp.String() + "/" + m.name
				if derr != "" {
					add(key, derr)
					continue
				}
				// Expand only the cheap structural mutations.
				if len(lp) <= 2 && (m.name == "delete" || m.name == "long-string" || strings.HasPrefix(m.name, "repeat-")) {
					add(key, e.both(v, nil, nil))
				} else {
					add(key, "validate="+e.validate(v, nil, nil))
				}
			}
		}
	}

	// Overrides mutations: every top-level override key from the schema.
	var sch struct {
		Properties map[string]struct {
			Properties map[string]struct {
				Type string   `json:"type"`
				Enum []string `json:"enum"`
			} `json:"properties"`
		} `json:"properties"`
	}
	if b, err := json.Marshal(p.Schema()); err == nil {
		_ = json.Unmarshal(b, &sch)
	}
	if ovr := sch.Properties["overrides"]; p.NewOverrides() != nil {
		keys := make([]string, 0, len(ovr.Properties))
		for k := range ovr.Properties {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			prop := ovr.Properties[k]
			vals := []charMutation{
				{name: "bogus", val: "bogus"}, {name: "long-string", val: strings.Repeat("x", 300)},
				{name: "num-neg", val: -1}, {name: "num-zero", val: 0}, {name: "num-one", val: 1}, {name: "num-two", val: 2},
				{name: "num-big", val: 99999}, {name: "num-frac", val: 0.5}, {name: "true", val: true}, {name: "false", val: false},
				{name: "empty-array", val: []any{}}, {name: "empty-object", val: map[string]any{}},
				{name: "array-3", val: []any{"a", "b", "c"}},
			}
			for _, en := range prop.Enum {
				vals = append(vals, charMutation{name: "enum-" + en, val: en})
			}
			for _, m := range vals {
				o, derr := e.decode(map[string]any{k: m.val}, p.NewOverrides)
				key := "overrides." + k + "/" + m.name
				if derr != "" {
					add(key, derr)
					continue
				}
				if strings.HasPrefix(m.name, "enum-") {
					add(key, e.both(base, o, nil))
				} else {
					add(key, "validate="+e.validate(base, o, nil))
				}
			}
		}
	}

	// Expansion coverage added for the cell-override applier refactor
	// (go-slide-creator-bfnvs): valid cell_overrides on the first cells and
	// every main override key set to plain values, each run through Expand.
	if p.NewCellOverride() != nil {
		for _, cj := range []struct {
			n string
			j map[string]any
		}{
			{"all", map[string]any{"accent_bar": true, "emphasis": "bold-italic", "align": "r", "vertical_align": "b", "font_size": 11, "color": "accent2"}},
			{"bar", map[string]any{"accent_bar": true}},
			{"text", map[string]any{"emphasis": "italic", "align": "c", "font_size": 9}},
		} {
			co, derr := e.decode(cj.j, p.NewCellOverride)
			if derr != "" {
				add("cell-expand."+cj.n, derr)
				continue
			}
			for idx := 0; idx < 14; idx++ {
				add(fmt.Sprintf("cell-expand.%s[%d]", cj.n, idx), e.both(base, nil, map[int]any{idx: co}))
			}
		}
	}
	if ovr := sch.Properties["overrides"]; p.NewOverrides() != nil {
		keys := make([]string, 0, len(ovr.Properties))
		for k := range ovr.Properties {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, m := range []charMutation{{name: "true", val: true}, {name: "false", val: false}, {name: "num-one", val: 1}, {name: "num-two", val: 2}, {name: "array-3", val: []any{"a", "b", "c"}}} {
				o, derr := e.decode(map[string]any{k: m.val}, p.NewOverrides)
				key := "overrides-expand." + k + "/" + m.name
				if derr != "" {
					add(key, derr)
					continue
				}
				add(key, e.both(base, o, nil))
			}
		}
	}
	return lines
}

func TestCharacterisation(t *testing.T) {
	update := os.Getenv("CHARACTERISE_UPDATE") != ""
	dir := filepath.Join("testdata", "characterisation")
	if update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ctx := restraintCtx()
	for _, p := range Default().List() {
		t.Run(p.Name(), func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			for _, l := range charPatternLines(p, ctx) {
				fmt.Fprintf(&buf, "%s\t%s\n", l.key, l.val)
			}
			path := filepath.Join(dir, p.Name()+".golden.txt")
			if update {
				if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s (CHARACTERISE_UPDATE=1 to record): %v", path, err)
			}
			if bytes.Equal(want, buf.Bytes()) {
				return
			}
			wl, gl := strings.Split(string(want), "\n"), strings.Split(buf.String(), "\n")
			shown := 0
			for i := 0; i < len(wl) || i < len(gl); i++ {
				var w, g string
				if i < len(wl) {
					w = wl[i]
				}
				if i < len(gl) {
					g = gl[i]
				}
				if w != g {
					t.Errorf("line %d differs\n want: %s\n  got: %s", i+1, w, g)
					if shown++; shown >= 5 {
						break
					}
				}
			}
		})
	}
}
