package pptx

import (
	"github.com/sebahrens/json2pptx/internal/testutil"
	"strings"
	"testing"
)

func findingCodes(r *Report) map[string]Finding {
	out := map[string]Finding{}
	for _, f := range r.Findings {
		out[f.Code] = f
	}
	return out
}

// TestOutputValidator_TemplateMainContentType: a deck whose presentation part
// is declared as a template is blocking (go-slide-creator-eku0k).
func TestOutputValidator_TemplateMainContentType(t *testing.T) {
	for _, tc := range []struct {
		contentType string
		flagged     bool
	}{
		{ContentTypePresentationMain, false},
		{ContentTypeTemplateMain, true},
		{ContentTypeTemplateMainMacro, true},
	} {
		files := validPPTXFiles()
		files["[Content_Types].xml"] = strings.Replace(files["[Content_Types].xml"], ContentTypePresentationMain, tc.contentType, 1)
		report, err := ValidateOutputBytes(testutil.ZipBytes(t, files))
		if err != nil {
			t.Fatal(err)
		}
		f, ok := findingCodes(report)["OPC_TEMPLATE_MAIN_CONTENT_TYPE"]
		if ok != tc.flagged || (ok && f.Severity != SeverityBlocking) {
			t.Errorf("%s: flagged=%v (%+v), want %v blocking", tc.contentType, ok, f, tc.flagged)
		}
	}
}

// TestOutputValidator_DuplicateMasterLayoutIDs: a sldMasterId and a sldLayoutId
// (or two sldLayoutIds in different masters) sharing an id is blocking
// (go-slide-creator-fj1tv).
func TestOutputValidator_DuplicateMasterLayoutIDs(t *testing.T) {
	master := func(ids ...string) string {
		var b strings.Builder
		b.WriteString(`<?xml version="1.0"?><p:sldMaster xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldLayoutIdLst>`)
		for i, id := range ids {
			b.WriteString(`<p:sldLayoutId id="` + id + `" r:id="rId` + string(rune('1'+i)) + `"/>`)
		}
		b.WriteString(`</p:sldLayoutIdLst></p:sldMaster>`)
		return b.String()
	}
	build := func(m1, m2 string) *Report {
		files := validPPTXFiles()
		files["ppt/presentation.xml"] = strings.Replace(files["ppt/presentation.xml"], `<p:sldIdLst>`,
			`<p:sldMasterIdLst xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldMasterId id="2147483648" r:id="rId1"/><p:sldMasterId id="2147483656" r:id="rId3"/></p:sldMasterIdLst><p:sldIdLst>`, 1)
		files["ppt/slideMasters/slideMaster1.xml"] = m1
		files["ppt/slideMasters/slideMaster2.xml"] = m2
		report, err := ValidateOutputBytes(testutil.ZipBytes(t, files))
		if err != nil {
			t.Fatal(err)
		}
		return report
	}

	clean := build(master("2147483649", "2147483650"), master("2147483657"))
	if f, ok := findingCodes(clean)["OPC_DUPLICATE_LAYOUT_ID"]; ok {
		t.Errorf("unique ids flagged: %+v", f)
	}

	dup := build(master("2147483649", "2147483656"), master("2147483657"))
	f, ok := findingCodes(dup)["OPC_DUPLICATE_LAYOUT_ID"]
	if !ok || f.Severity != SeverityBlocking || !strings.Contains(f.Message, "2147483656") {
		t.Errorf("a layout id equal to a master id must be blocking, got %+v (found=%v)", f, ok)
	}

	across := build(master("2147483649", "2147483650"), master("2147483650"))
	if _, ok := findingCodes(across)["OPC_DUPLICATE_LAYOUT_ID"]; !ok {
		t.Error("the same layout id in two masters must be flagged")
	}
}
