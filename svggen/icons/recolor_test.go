package icons

import (
	"bytes"
	"strings"
	"testing"
)

func TestNormalizeHex(t *testing.T) {
	for in, want := range map[string]string{"#abc": "#AABBCC", "1f3864": "#1F3864", "#11223344": "#112233", "accent1": "", "#12": "", "#GGGGGG": ""} {
		if got := NormalizeHex(in); got != want {
			t.Errorf("NormalizeHex(%q)=%q want %q", in, got, want)
		}
	}
}

func TestRecolorRootTagCases(t *testing.T) {
	tests := []struct{ name, in, fill, want string }{
		{"outline", `<svg fill="none" stroke="currentColor"><path/></svg>`, "#4a90e2", `<svg fill="none" stroke="#4A90E2"><path/></svg>`},
		{"filled", `<svg fill="currentColor"><path/></svg>`, "#FF0000", `<svg fill="#FF0000"><path/></svg>`},
		{"replace root fill", `<svg fill="#000000" viewBox="0 0 1 1"><path/></svg>`, "#AABBCC", `<svg fill="#AABBCC" viewBox="0 0 1 1"><path/></svg>`},
		{"insert root fill", `<svg viewBox="0 0 1 1"><path/></svg>`, "#00FF00", `<svg viewBox="0 0 1 1" fill="#00FF00"><path/></svg>`},
		{"non-hex ignored", `<svg fill="currentColor"/>`, "accent1", `<svg fill="currentColor"/>`},
		{"not svg", `nope`, "#FF0000", `nope`},
	}
	for _, tt := range tests {
		if got := string(Recolor([]byte(tt.in), tt.fill)); got != tt.want {
			t.Errorf("%s: got %s want %s", tt.name, got, tt.want)
		}
	}
}

// Bundled currentColor icons recolour as the two former copies did: only the
// root tag changes, the body is byte-identical.
func TestRecolorBundledIconsOnlyRootTagChanges(t *testing.T) {
	for _, set := range []string{"outline", "filled"} {
		names, err := List(set)
		if err != nil {
			t.Fatal(err)
		}
		for i, n := range names {
			if i%25 != 0 {
				continue
			}
			src, _ := Lookup(set + ":" + n)
			got := Recolor(src, "#1F3864")
			si := bytes.Index(src, []byte("<svg"))
			ei := si + bytes.IndexByte(src[si:], '>')
			if !bytes.HasSuffix(got, src[ei:]) {
				t.Fatalf("%s:%s: body changed", set, n)
			}
			if !bytes.Contains(got, []byte(`="#1F3864"`)) {
				t.Fatalf("%s:%s: not recoloured", set, n)
			}
		}
	}
}

func TestRecolorOfficeConvertToShape(t *testing.T) {
	in := `<svg viewBox="0 0 32 32" xmlns="http://www.w3.org/2000/svg"><style>.MsftOfcThm_Text1_Fill_v2{fill:#000000;}</style><path d="M4 4h24v24H4z" class="MsftOfcThm_Text1_Fill_v2" fill="#000000"/><path fill="none" stroke='red' d="M0 0"/><rect fill="url(#g)"/><g style="fill:#123456;stroke:none;fill-opacity:.5"/></svg>`
	out := string(Recolor([]byte(in), "#D4463A"))
	if strings.Contains(out, "MsftOfcThm_") || strings.Contains(out, "#000000") || strings.Contains(out, "#123456") || strings.Contains(out, "'red'") {
		t.Errorf("hard-coded paint survived: %s", out)
	}
	for _, keep := range []string{`fill="none"`, `fill="url(#g)"`, "stroke:none", "fill-opacity:.5", `class="Recolored_Text1_Fill_v2"`, ".Recolored_Text1_Fill_v2{fill:#D4463A;}", `stroke="#D4463A"`} {
		if !strings.Contains(out, keep) {
			t.Errorf("missing %q in %s", keep, out)
		}
	}
}
