package template

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

func TestBorrowOpenZIPCloseLeavesOwnerOpen(t *testing.T) {
	z, err := zip.OpenReader("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	reader := BorrowOpenZIP("../../templates/midnight-blue.pptx", z)
	if got := reader.ResolveTableStyleID(TemplateDefaultSentinel); got == "" {
		t.Fatal("borrowed reader did not resolve template style")
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	f, err := z.File[0].Open()
	if err != nil {
		t.Errorf("borrowed reader closed the caller's ZIP: %v", err)
	} else {
		_ = f.Close()
	}
}

func TestResolveTableStyleID_Empty(t *testing.T) {
	reader, err := OpenTemplate("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatalf("OpenTemplate: %v", err)
	}
	defer reader.Close()

	got := reader.ResolveTableStyleID("")
	want := reader.ResolveTableStyleID(TemplateDefaultSentinel)
	if got != want {
		t.Errorf("empty → %q, want template default %q", got, want)
	}
}

func TestResolveTableStyleID_ExplicitGUID(t *testing.T) {
	reader, err := OpenTemplate("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatalf("OpenTemplate: %v", err)
	}
	defer reader.Close()

	guid := "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"
	got := reader.ResolveTableStyleID(guid)
	if got != guid {
		t.Errorf("explicit GUID → %q, want %q", got, guid)
	}
}

func TestResolveTableStyleID_UnknownGUID(t *testing.T) {
	reader, err := OpenTemplate("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatalf("OpenTemplate: %v", err)
	}
	defer reader.Close()

	unknown := "{00000000-0000-0000-0000-000000000000}"
	got := reader.ResolveTableStyleID(unknown)
	if got != unknown {
		t.Errorf("unknown GUID → %q, want passthrough %q", got, unknown)
	}
}

func TestResolveTableStyleID_TemplateDefault(t *testing.T) {
	reader, err := OpenTemplate("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatalf("OpenTemplate: %v", err)
	}
	defer reader.Close()

	got := reader.ResolveTableStyleID(TemplateDefaultSentinel)

	// Must resolve to some non-empty GUID
	if got == "" {
		t.Fatal("@template-default resolved to empty string")
	}
	if got == TemplateDefaultSentinel {
		t.Fatal("@template-default was not resolved")
	}
}

func TestResolveTableStyleID_Stable(t *testing.T) {
	// Resolution must be deterministic across 100 calls.
	reader, err := OpenTemplate("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatalf("OpenTemplate: %v", err)
	}
	defer reader.Close()

	first := reader.ResolveTableStyleID(TemplateDefaultSentinel)
	for i := 0; i < 100; i++ {
		got := reader.ResolveTableStyleID(TemplateDefaultSentinel)
		if got != first {
			t.Fatalf("iteration %d: got %q, want %q", i, got, first)
		}
	}
}

// twoDeclaredStylesTemplate copies midnight-blue with a tableStyles.xml that
// declares two styles, the first the default and carrying formatting rules:
// the shipped templates declare only an empty default stub.
func twoDeclaredStylesTemplate(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	const styles = `<a:tblStyleLst xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" def="{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}">` +
		`<a:tblStyle styleId="{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}" styleName="Medium Style 2 - Accent 1"><a:firstRow><a:tcTxStyle b="on"/></a:firstRow></a:tblStyle>` +
		`<a:tblStyle styleId="{5940675A-B579-460E-94D1-54222C63F5DA}" styleName="No Style, Table Grid"><a:wholeTbl><a:tcTxStyle/></a:wholeTbl></a:tblStyle>` +
		`</a:tblStyleLst>`
	path := filepath.Join(t.TempDir(), "two-styles.pptx")
	data := rewriteZipEntry(t, src, "ppt/tableStyles.xml", func(string) string { return styles })
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHasTableStyleDefinition(t *testing.T) {
	declared := twoDeclaredStylesTemplate(t)
	cases := []struct {
		name, path string
		want       bool
	}{{name: "two declared styles", path: declared, want: true}}
	for _, name := range testutil.AllBuiltinTemplateNames() {
		// Every shipped template declares an empty default stub only.
		cases = append(cases, struct {
			name, path string
			want       bool
		}{name: name, path: "../../templates/" + name + ".pptx", want: false})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader, err := OpenTemplate(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			guid := reader.ResolveTableStyleID(TemplateDefaultSentinel)
			if got := reader.HasTableStyleDefinition(guid); got != tc.want {
				t.Errorf("default style %s definition = %t, want %t", guid, got, tc.want)
			}
		})
	}
}

func TestHasTableStyleDefinitionIgnoresEmptyStub(t *testing.T) {
	const guid = "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"
	for _, tc := range []struct {
		name string
		body string
		want bool
	}{
		{name: "empty stub", body: "", want: false},
		{name: "formatting rule", body: `<a:firstRow><a:tcTxStyle b="1"/></a:firstRow>`, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			styles := `<a:tblStyleLst xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" def="` + guid + `"><a:tblStyle styleId="` + guid + `" styleName="Test">` + tc.body + `</a:tblStyle></a:tblStyleLst>`
			path := createTestPPTXWithContent(t, map[string][]byte{
				"ppt/presentation.xml":              []byte(`<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"/>`),
				"ppt/slideLayouts/slideLayout1.xml": []byte(`<p:sldLayout xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"/>`),
				"ppt/tableStyles.xml":               []byte(styles),
			})
			reader, err := OpenTemplate(path)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			if got := reader.HasTableStyleDefinition(guid); got != tc.want {
				t.Errorf("HasTableStyleDefinition = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestTableStyleGUIDCasingResolvesToDeclaredDefinition(t *testing.T) {
	reader, err := OpenTemplate(testutil.TableStyleTemplate(t, true))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	authored := strings.ToLower(testutil.BrandTableStyleID)
	if got := reader.ResolveTableStyleID(authored); got != testutil.BrandTableStyleID {
		t.Errorf("resolved %q, want declared %q", got, testutil.BrandTableStyleID)
	}
	if !reader.HasTableStyleDefinition(authored) {
		t.Error("valid GUID case variant missed its definition")
	}
	name, ok := reader.tblStyles.lookup(authored)
	if !ok || name != "Brand Table 3" {
		t.Errorf("case variant lookup: %q, %v", name, ok)
	}
}
