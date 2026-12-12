package patterns

import "os"

// DarkPageRulesEnabled reports whether the dark-page colour rules (canvas
// colours, native diagram and table re-inking, band-sampled takeaway ink)
// apply. JSON2PPTX_DARK_PAGE=off turns them all off: a diagnostic switch the
// byte-identity test uses to prove a light template renders the same with and
// without them (go-slide-creator-0q0io).
func DarkPageRulesEnabled() bool { return os.Getenv("JSON2PPTX_DARK_PAGE") != "off" }
