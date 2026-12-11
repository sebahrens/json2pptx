package generator

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestClosestMatchPinned pins ClosestMatch and the not-found messages built on
// it for ASCII and non-ASCII typos, so the shared textdist helper keeps the
// did-you-mean output identical. Distances count runes (not bytes), so
// non-ASCII candidates such as "café" are one edit from "cafe".
func TestClosestMatchPinned(t *testing.T) {
	candidates := []string{"title", "content", "two-column", "section", "blank", "image-left", "Content", "tableau", "café", "naïve"}
	inputs := []string{
		"", "titel", "Title", "CONTENT", "contnet", "two-colum", "sektion", "blnk", "image_left",
		"cafe", "café", "cafè", "naive", "naïf", "日本語", "tableu", "xyzzy", "slideLayout12",
	}
	var got strings.Builder
	for _, in := range inputs {
		for _, max := range []int{1, 3, 4} {
			m, d := ClosestMatch(in, candidates, max)
			fmt.Fprintf(&got, "%q max=%d -> %q %d\n", in, max, m, d)
		}
		fmt.Fprintf(&got, "%q layout: %s\n", in, LayoutNotFoundError(in, candidates))
		fmt.Fprintf(&got, "%q canonical: %s\n", in, SuggestedCanonicalLayout(in, candidates))
	}
	m, d := ClosestMatch("a", nil, 3)
	fmt.Fprintf(&got, "nil -> %q %d\n", m, d)
	if p := os.Getenv("PIN_DUMP"); p != "" {
		_ = os.WriteFile(p, []byte(got.String()), 0o644)
	}
	if got.String() != closestMatchPinWant {
		t.Fatalf("ClosestMatch output drifted:\n%s", got.String())
	}
}

const closestMatchPinWant = `"" max=1 -> "" -1
"" max=3 -> "" -1
"" max=4 -> "café" 4
"" layout: layout_id "" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]
"" canonical: 
"titel" max=1 -> "" -1
"titel" max=3 -> "title" 2
"titel" max=4 -> "title" 2
"titel" layout: layout_id "titel" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "title"?
"titel" canonical: title
"Title" max=1 -> "title" 1
"Title" max=3 -> "title" 1
"Title" max=4 -> "title" 1
"Title" layout: layout_id "Title" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "title"?
"Title" canonical: title
"CONTENT" max=1 -> "" -1
"CONTENT" max=3 -> "" -1
"CONTENT" max=4 -> "" -1
"CONTENT" layout: layout_id "CONTENT" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]
"CONTENT" canonical: 
"contnet" max=1 -> "" -1
"contnet" max=3 -> "content" 2
"contnet" max=4 -> "content" 2
"contnet" layout: layout_id "contnet" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "content"?
"contnet" canonical: content
"two-colum" max=1 -> "two-column" 1
"two-colum" max=3 -> "two-column" 1
"two-colum" max=4 -> "two-column" 1
"two-colum" layout: layout_id "two-colum" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "two-column"?
"two-colum" canonical: two-column
"sektion" max=1 -> "section" 1
"sektion" max=3 -> "section" 1
"sektion" max=4 -> "section" 1
"sektion" layout: layout_id "sektion" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "section"?
"sektion" canonical: section
"blnk" max=1 -> "blank" 1
"blnk" max=3 -> "blank" 1
"blnk" max=4 -> "blank" 1
"blnk" layout: layout_id "blnk" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "blank"?
"blnk" canonical: blank
"image_left" max=1 -> "image-left" 1
"image_left" max=3 -> "image-left" 1
"image_left" max=4 -> "image-left" 1
"image_left" layout: layout_id "image_left" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "image-left"?
"image_left" canonical: image-left
"cafe" max=1 -> "café" 1
"cafe" max=3 -> "café" 1
"cafe" max=4 -> "café" 1
"cafe" layout: layout_id "cafe" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "café"?
"cafe" canonical: café
"café" max=1 -> "café" 0
"café" max=3 -> "café" 0
"café" max=4 -> "café" 0
"café" layout: layout_id "café" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "café"?
"café" canonical: café
"cafè" max=1 -> "café" 1
"cafè" max=3 -> "café" 1
"cafè" max=4 -> "café" 1
"cafè" layout: layout_id "cafè" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "café"?
"cafè" canonical: café
"naive" max=1 -> "naïve" 1
"naive" max=3 -> "naïve" 1
"naive" max=4 -> "naïve" 1
"naive" layout: layout_id "naive" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "naïve"?
"naive" canonical: naïve
"naïf" max=1 -> "" -1
"naïf" max=3 -> "naïve" 2
"naïf" max=4 -> "naïve" 2
"naïf" layout: layout_id "naïf" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "naïve"?
"naïf" canonical: naïve
"日本語" max=1 -> "" -1
"日本語" max=3 -> "" -1
"日本語" max=4 -> "café" 4
"日本語" layout: layout_id "日本語" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]
"日本語" canonical: 
"tableu" max=1 -> "tableau" 1
"tableu" max=3 -> "tableau" 1
"tableu" max=4 -> "tableau" 1
"tableu" layout: layout_id "tableu" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]; did you mean "tableau"?
"tableu" canonical: tableau
"xyzzy" max=1 -> "" -1
"xyzzy" max=3 -> "" -1
"xyzzy" max=4 -> "" -1
"xyzzy" layout: layout_id "xyzzy" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]
"xyzzy" canonical: 
"slideLayout12" max=1 -> "" -1
"slideLayout12" max=3 -> "" -1
"slideLayout12" max=4 -> "" -1
"slideLayout12" layout: layout_id "slideLayout12" not found in template; available layouts: [Content, blank, café, content, image-left, naïve, section, tableau, title, two-column]
"slideLayout12" canonical: 
nil -> "" -1
`
