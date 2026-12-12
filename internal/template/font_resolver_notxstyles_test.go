package template

import "testing"

// A slide master without p:txStyles (typical of LibreOffice-converted and some
// POI files) or with a titleStyle that has no lvl1pPr must not panic the font
// resolver (go-slide-creator-jah9l).
func TestParseMasterFontStyles_MissingTxStyles(t *testing.T) {
	masters := map[string]string{
		"no txStyles": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldMaster xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree/></p:cSld></p:sldMaster>`,
		"empty txStyles": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldMaster xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree/></p:cSld><p:txStyles/></p:sldMaster>`,
		"titleStyle without lvl1pPr": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldMaster xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree/></p:cSld><p:txStyles><p:titleStyle><a:lvl2pPr><a:defRPr sz="2000"/></a:lvl2pPr></p:titleStyle><p:bodyStyle/><p:otherStyle/></p:txStyles></p:sldMaster>`,
		"lvl1pPr without defRPr": `<?xml version="1.0" encoding="UTF-8"?>
<p:sldMaster xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree/></p:cSld><p:txStyles><p:titleStyle><a:lvl1pPr algn="l"/></p:titleStyle></p:txStyles></p:sldMaster>`,
	}
	for name, xml := range masters {
		t.Run(name, func(t *testing.T) {
			r := &MasterFontResolver{cache: map[string]*MasterFontStyles{}}
			styles := r.parseMasterFontStyles([]byte(xml))
			if styles == nil {
				t.Fatal("expected empty styles, got nil")
			}
			if styles.TitleStyle != nil {
				t.Errorf("TitleStyle = %+v, want nil", styles.TitleStyle)
			}
		})
	}
}
