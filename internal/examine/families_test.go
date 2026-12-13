package examine

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-0asdh: layouts are grouped by master (or background) and
// named by the colour word their names show; a one-family template reports none.
func TestLayoutFamiliesGroupByMasterAndColourWord(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Purple - Title Slide"},
		{ID: "slideLayout2", Name: "Purple - Text"},
		{ID: "slideLayout3", Name: "Blue - Title Slide"},
		{ID: "slideLayout4", Name: "Blue - Text"},
	}
	profile := &template.TemplateProfile{Layouts: []types.LayoutMetadata{
		{ID: "slideLayout1", MasterPath: "ppt/slideMasters/slideMaster1.xml"},
		{ID: "slideLayout2", MasterPath: "ppt/slideMasters/slideMaster1.xml"},
		{ID: "slideLayout3", MasterPath: "ppt/slideMasters/slideMaster2.xml"},
		{ID: "slideLayout4", MasterPath: "ppt/slideMasters/slideMaster2.xml"},
	}}
	got := buildLayoutFamilies(layouts, profile)
	if len(got) != 2 || got[0].Name != "Purple" || got[1].Name != "Blue" || len(got[0].Layouts) != 2 {
		t.Fatalf("families = %+v", got)
	}
	if one := buildLayoutFamilies(layouts[:2], &template.TemplateProfile{Layouts: profile.Layouts[:2]}); one != nil {
		t.Errorf("a single family is reported: %+v", one)
	}
}
