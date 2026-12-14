package layoutlabel_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/layoutlabel"
	"github.com/sebahrens/json2pptx/internal/template"
)

// TestProbeTemplates lists the unlabelled layouts of every template under
// J2P_E2E_TEMPLATES (a directory of .pptx files); it asserts nothing and is the
// quickest look at what Detect and Measure say about real designer files.
func TestProbeTemplates(t *testing.T) {
	dir := os.Getenv("J2P_E2E_TEMPLATES")
	if dir == "" {
		t.Skip("J2P_E2E_TEMPLATES not set")
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.pptx"))
	for _, p := range paths {
		r, err := template.OpenTemplate(p)
		if err != nil {
			t.Logf("%s: %v", p, err)
			continue
		}
		ls, err := template.ParseLayouts(r)
		_ = r.Close()
		if err != nil {
			continue
		}
		un := layoutlabel.Detect(ls)
		var b strings.Builder
		for _, u := range un {
			fmt.Fprintf(&b, "    %s %q: %s => %s\n", u.Layout.ID, u.Layout.Name, u.Reason, u.Facts.Describe())
		}
		t.Logf("%s: %d layouts, %d unlabelled\n%s", filepath.Base(p), len(ls), len(un), b.String())
	}
}
