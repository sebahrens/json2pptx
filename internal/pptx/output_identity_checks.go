package pptx

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	sldMasterIDAttrRe = regexp.MustCompile(`<(?:\w+:)?sldMasterId\b[^>]*\bid="(\d+)"`)
	sldLayoutIDAttrRe = regexp.MustCompile(`<(?:\w+:)?sldLayoutId\b[^>]*\bid="(\d+)"`)
	slideMasterPartRe = regexp.MustCompile(`^ppt/slideMasters/slideMaster\d+\.xml$`)
)

func (ov *OutputValidator) packageFinding(code, path, message string) Finding {
	return Finding{
		Code:       code,
		Severity:   SeverityBlocking,
		Path:       path,
		Message:    message,
		Phase:      "opc",
		Validator:  "structural",
		SlideIndex: -1,
		Scope:      RepairScopeGenerator,
	}
}

// mainContentTypeFindings reports a presentation part declared as a template
// (.potx / .potm): a deck written with it is not a presentation PowerPoint
// opens as one (go-slide-creator-eku0k).
func (ov *OutputValidator) mainContentTypeFindings() []Finding {
	data, err := ov.pkg.ReadEntry(ContentTypesPath)
	if err != nil {
		return nil // reported by the structural validator
	}
	ct, err := ParseContentTypes(data)
	if err != nil {
		return nil
	}
	got := ct.Override("/ppt/presentation.xml")
	if !IsTemplateMainContentType(got) {
		return nil
	}
	return []Finding{ov.packageFinding("OPC_TEMPLATE_MAIN_CONTENT_TYPE", ContentTypesPath,
		fmt.Sprintf("/ppt/presentation.xml is declared as %q; a deck must declare %q", got, ContentTypePresentationMain))}
}

// masterAndLayoutIDFindings reports an id that more than one <p:sldMasterId>
// (presentation.xml) or <p:sldLayoutId> (a slide master) carries: the two lists
// share one id space, and a duplicate there is a package PowerPoint repairs
// (go-slide-creator-fj1tv).
func (ov *OutputValidator) masterAndLayoutIDFindings() []Finding {
	owners := map[string][]string{}
	collect := func(path string, re *regexp.Regexp, kind string) {
		data, err := ov.pkg.ReadEntry(path)
		if err != nil {
			return
		}
		for _, m := range re.FindAllSubmatch(data, -1) {
			owners[string(m[1])] = append(owners[string(m[1])], kind+" in "+path)
		}
	}
	collect("ppt/presentation.xml", sldMasterIDAttrRe, "sldMasterId")
	for _, entry := range ov.pkg.Entries() {
		if slideMasterPartRe.MatchString(entry) {
			collect(entry, sldLayoutIDAttrRe, "sldLayoutId")
		}
	}
	var dup []string
	for id, where := range owners {
		if len(where) > 1 {
			dup = append(dup, id)
		}
	}
	slices.Sort(dup)
	var findings []Finding
	for _, id := range dup {
		findings = append(findings, ov.packageFinding("OPC_DUPLICATE_LAYOUT_ID", "ppt/presentation.xml",
			fmt.Sprintf("id %s is used %d times across master and layout lists (%s); the ids must be unique",
				id, len(owners[id]), strings.Join(owners[id], ", "))))
	}
	return findings
}

// strictNamespaceFindings reports every XML or .rels part that still names an
// ISO 29500 Strict namespace or relationship type (purl.oclc.org). The engine
// converts a Strict template when it opens it, so a deck holding one is a
// mixed package PowerPoint cannot be expected to open (go-slide-creator-mmwxx).
func (ov *OutputValidator) strictNamespaceFindings() []Finding {
	var findings []Finding
	for _, entry := range ov.pkg.Entries() {
		if !strings.HasSuffix(entry, ".xml") && !strings.HasSuffix(entry, ".rels") {
			continue
		}
		data, err := ov.pkg.ReadEntry(entry)
		if err != nil || !IsStrictXML(data) {
			continue
		}
		findings = append(findings, ov.packageFinding("OPC_STRICT_NAMESPACE", entry,
			"the part uses an ISO 29500 Strict namespace or relationship type ("+StrictMarker+"...); a deck must be wholly Transitional"))
	}
	return findings
}
