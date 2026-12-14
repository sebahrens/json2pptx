package template

import (
	"bytes"
	"regexp"
)

var langAttr = regexp.MustCompile(`\blang="([^"]*)"`)

// StylesLang returns the first lang attribute inside the element that opens
// with startTag (for example "p:txStyles") and closes with endTag, "" when the
// element or a lang is absent. It is how a template's own text language is read
// from its master's text styles or the presentation's default text style.
func StylesLang(data []byte, startTag, endTag string) string {
	i := bytes.Index(data, []byte("<"+startTag))
	if i < 0 {
		return ""
	}
	region := data[i:]
	if j := bytes.Index(region, []byte(endTag)); j >= 0 {
		region = region[:j]
	}
	if m := langAttr.FindSubmatch(region); m != nil {
		return string(m[1])
	}
	return ""
}
