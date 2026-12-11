package pptx

import "regexp"

// ShapeElementRE matches one <p:sp>...</p:sp> element (no attributes on the
// opening tag, as every part this engine writes or reads uses). It is the one
// definition the generator, template and word-fit passes share; group shapes
// and nested shapes are out of its scope.
var ShapeElementRE = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)

// ListStyleRE matches a shape's <a:lstStyle>...</a:lstStyle>; submatch 1 is
// its inner XML.
var ListStyleRE = regexp.MustCompile(`(?s)<a:lstStyle>(.*?)</a:lstStyle>`)
