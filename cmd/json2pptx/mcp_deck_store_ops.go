package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// Committing a call's spec to the deck store, and the read side of the store:
// read-back, find / replace and revision history (go-slide-creator-83kru,
// yxf1k, rq1z9, j77xe).

// deckCommit is what a spec tool asks the store to do with the spec it acted on.
type deckCommit struct {
	Tool     string
	Src      specSource
	Spec     []byte
	Filename string
	Template deckTemplateSource
	// Store is false when the call must leave the deck store alone: a dry run,
	// a spec that does not parse, or a patched render that was refused.
	Store bool
	// RenderedPptx is the artifact a successful render of Spec produced.
	RenderedPptx string
	// Publish makes a staged render visible after its source revision is
	// checked. An error leaves the handle and its history untouched.
	Publish func() error
	// AgainstRender measures the change against the last RENDERED revision
	// rather than the stored one: what a render changed is what the agent has
	// not looked at yet.
	AgainstRender bool
	// RenderIdentity is the template the render used when that is not the
	// template the deck is bound to (a one-off template argument on a bound
	// deck_id). The change list and the last-render baseline are then
	// measured on it, so the next render on the bound template reports the
	// slides as restyled rather than unchanged.
	RenderIdentity string
	// Evaluated is the template the call validated or rendered the spec on,
	// in the form of a handle's template identity (a registered name, or a
	// bring-your-own file's path). It is recorded on the revision, so a diff
	// of two revisions shows a template change made by a call's template
	// argument (go-slide-creator-oqu4a). Empty when the call evaluated on no
	// template (explain_deck_spec): the revision then takes the deck's own.
	Evaluated string

	// renderKeys and renderedSources are aligned with the physical pages of
	// RenderedPptx. A source index names a slide in the compiled DeckSpec.
	renderKeys      []string
	renderedSources []int
	// resent marks a spec sent in the call that continues a stored deck.
	resent bool
}

// deckOutcome is what the store did, and what the call changed.
type deckOutcome struct {
	DeckID   string
	Stored   bool
	Revision int
	// Continued is the stored deck a spec sent in the call was recognised as
	// a revision of: the handle as it was before this call, nil otherwise.
	Continued *deckHandle
	// Stale reports a lost race: another call replaced the stored spec while
	// this one ran, so its edit was not stored.
	Stale        bool
	PublishError error
	// Changes classifies every affected slide; Changed is the subset that
	// looks different (never nil). State is the revision's slide table.
	Changes []slideChange
	Changed []int
	State   *deckState
	// RenderedState is the successful render's physical slide table.
	RenderedState *deckState
}

// commitDeck stores (or declines to store) a call's spec and reports the
// handle, revision and per-slide change classes for the response.
func (mc *mcpConfig) commitDeck(c deckCommit) deckOutcome {
	if c.Store && c.Src.DeckID == "" && !c.Src.NewDeck {
		// A spec sent again continues the deck it revises.
		if id, held := mc.deckHandles.Continued(c); held != nil {
			c.Src.DeckID, c.Src.Handle, c.Src.BaseSpec = id, held, held.Spec
			c.resent = true
		}
	}
	out := mc.commitResolvedDeck(c)
	if out.Stale && c.resent {
		// Another call revised that deck meanwhile. The caller named no
		// deck_id, so there is nothing stale to report: store a new deck.
		c.Src.DeckID, c.Src.Handle, c.Src.BaseSpec, c.resent = "", nil, nil, false
		out = mc.commitResolvedDeck(c)
	}
	if c.resent {
		out.Continued = c.Src.Handle
	}
	return out
}

// Continued returns the stored deck that the spec of a call revises, with its
// id: one bound to the same template whose title is the spec's and whose
// slides carry the spec's ids (go-slide-creator-o477e).
//
// An agent that keeps its deck in a file sends the whole revised spec rather
// than a patch. Matching it to its deck keeps the deck_id, so the response does
// not call every slide new and the thumbnails step carries known_hashes. The
// match is deliberately narrow: every slide of the spec has an id of its own, and at least half of
// the larger id set is common to both, so an unrelated deck that happens to
// share a title is not continued. Among several candidates the one sharing
// the most ids wins, then the one used last.
func (s *deckHandleStore) Continued(c deckCommit) (string, *deckHandle) {
	if s == nil {
		return "", nil
	}
	canonical, _ := canonicalSpec(c.Filename, c.Spec)
	var doc map[string]any
	if err := json.Unmarshal(canonical, &doc); err != nil {
		return "", nil
	}
	meta, _ := doc["meta"].(map[string]any)
	title, _ := meta["title"].(string)
	pinned, _ := meta["template"].(string)
	slides := authoredSlides(doc)
	ids := make(map[string]bool, len(slides))
	for _, slide := range slides {
		id, _ := slide["id"].(string)
		if id == "" || ids[id] {
			return "", nil
		}
		ids[id] = true
	}
	if title == "" || len(ids) == 0 {
		return "", nil
	}
	template := cmp.Or(c.Template.identity(), pinned)

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	var (
		bestID     string
		best       *deckHandle
		bestShared int
		bestUsed   time.Time
	)
	for id, entry := range s.entries {
		h := entry.handle
		if now.After(entry.expiresAt) || h.RawPresentation != nil || h.State == nil ||
			h.State.Title != title || h.templateIdentity() != template {
			continue
		}
		shared, held := 0, 0
		for _, slide := range h.State.Slides {
			if slide.ID == "" {
				continue
			}
			held++
			if ids[slide.ID] {
				shared++
			}
		}
		if shared == 0 || 2*shared < max(held, len(ids)) {
			continue
		}
		better := shared > bestShared ||
			(shared == bestShared && (entry.expiresAt.After(bestUsed) || (entry.expiresAt.Equal(bestUsed) && id < bestID)))
		if best == nil || better {
			bestID, best, bestShared, bestUsed = id, h, shared, entry.expiresAt
		}
	}
	return bestID, best
}

func (mc *mcpConfig) commitResolvedDeck(c deckCommit) deckOutcome {
	out := deckOutcome{DeckID: c.Src.DeckID, Changed: []int{}}
	source := c.Src.Handle
	var baseline *deckState
	if source != nil {
		out.Revision = source.Revision
		baseline = source.State
		if c.AgainstRender && c.RenderedPptx != "" {
			baseline = source.Rendered
		}
	}

	if c.Store {
		id, stored, ok, err := mc.storeCommit(c)
		if err != nil {
			out.PublishError = err
			return out
		}
		if !ok {
			out.Stale = true
			return out
		}
		if id != "" {
			out.DeckID, out.Stored, out.Revision, out.State = id, true, stored.Revision, stored.State
		}
	} else if c.Publish != nil {
		if err := c.Publish(); err != nil {
			out.PublishError = err
			return out
		}
	}
	if !out.Stored {
		// Not stored: describe the spec the call acted on all the same. The
		// deck_id still holds exactly that spec when the call edited nothing.
		out.State = c.unstoredState()
		out.State.setRenderKeys(c.renderKeys)
		out.Stored = source != nil && !c.Src.mutated()
	}
	if source == nil && !c.AgainstRender {
		// A spec seen for the first time has no earlier revision to differ from.
		baseline = out.State
	}
	after := out.State.renderedOn(c.RenderIdentity)
	if c.RenderedPptx != "" {
		out.RenderedState = after.physical(c.renderedSources, c.renderKeys)
		after = out.RenderedState
	}
	out.Changes = classifySlideChanges(baseline, after, c.Src.MovedIDs)
	out.Changed = visualSlideIndices(out.Changes)
	return out
}

// storeCommit writes the call's spec to the store: under a new id for a fork
// or a spec seen for the first time, else as the next revision of its deck_id.
// It reports false when another call replaced the stored spec meanwhile.
func (mc *mcpConfig) storeCommit(c deckCommit) (string, *deckHandle, bool, error) {
	source := c.Src.Handle
	h := newDeckHandleFor(c.Spec, c.Filename, c.Template.Template)
	h.TemplatePath, h.BaseDir, h.TemplateHash = c.Template.TemplatePath, c.Template.BaseDir, c.Template.Hash
	if h.TemplatePath != "" {
		h.Template = ""
	}
	h.storeTool, h.pendingRenderPptx, h.storeMoved = c.Tool, c.RenderedPptx, c.Src.MovedIDs
	h.pendingRenderIdentity, h.storeEvaluated = c.RenderIdentity, c.Evaluated
	h.pendingRenderKeys = c.renderKeys
	h.pendingRenderSources = c.renderedSources
	if c.Src.Restore > 0 {
		h.storeNote = fmt.Sprintf("restored revision %d", c.Src.Restore)
	}
	if c.Src.Rebound && h.Template == "" && h.TemplatePath == "" {
		// The call named no template of its own: the deck goes back to the
		// one the restored revision was bound to, and the history says so.
		h.Template, h.TemplatePath, h.BaseDir = c.Src.Template, c.Src.TemplatePath, c.Src.BaseDir
		h.storeNote += fmt.Sprintf(" on its template %s", cmp.Or(h.Template, h.TemplatePath))
	}
	if c.resent {
		h.storeNote = "spec sent again"
	}
	switch {
	case source != nil && c.Src.Fork:
		// A fork is a new deck that starts as a copy: it keeps the source's
		// template and slide ids, and has its own history.
		h.NextSlideID = source.NextSlideID
		if h.Template == "" && h.TemplatePath == "" {
			h.Template, h.TemplatePath = source.Template, source.TemplatePath
		}
		if h.BaseDir == "" {
			h.BaseDir = source.BaseDir
		}
		from := source.Revision
		if c.Src.Restore > 0 {
			from = c.Src.Restore
		}
		h.storeNote = fmt.Sprintf("fork of %s revision %d", c.Src.DeckID, from)
		var forkSource *deckHandle
		if c.Publish != nil {
			forkSource = source
		}
		id, ok, err := mc.deckHandles.saveAfter(h, c.Src.DeckID, forkSource, c.Publish)
		return id, h, ok, err
	case c.Src.DeckID != "":
		if c.Filename == "" {
			// Omitting the filename on an existing deck means "keep its name".
			h.Filename = ""
		}
		ok, err := mc.deckHandles.updateAfter(c.Src.DeckID, source, h, c.Publish)
		return c.Src.DeckID, h, ok, err
	}
	id, ok, err := mc.deckHandles.saveAfter(h, "", nil, c.Publish)
	return id, h, ok, err
}

// unstoredState digests the spec of a call that stored nothing, with the ids
// its new slides would have been given.
func (c deckCommit) unstoredState() *deckState {
	source := c.Src.Handle
	canonical, name := canonicalSpec(c.Filename, c.Spec)
	next := 0
	if source != nil {
		next = source.NextSlideID
	}
	canonical, _ = withSlideIDs(canonical, next)
	identity := c.Template.identity()
	if identity == "" && source != nil {
		identity = source.templateIdentity()
	}
	return specDeckState(name, canonical, identity)
}

// slideIDForPath returns the id of the slide a semantic path (slides[3].title)
// or a 0-based index names, so a finding can be followed by an id-addressed
// patch (go-slide-creator-1w3uo).
func (s *deckState) slideIDForPath(path string) string {
	if s == nil {
		return ""
	}
	m := flatSlidePath.FindStringSubmatch(path)
	if m == nil {
		return ""
	}
	i, err := strconv.Atoi(m[1])
	if err != nil || i < 0 || i >= len(s.Slides) {
		return ""
	}
	return s.Slides[i].ID
}

var flatSlidePath = regexp.MustCompile(`^slides\[(\d+)\]`)

// prefixUnstoredPatch makes a suggested patch call self-contained when the
// call that produced it did not store its own edit: the suggestion's ops
// address the edited spec, so the edit has to travel with them
// (go-slide-creator-j77xe).
func prefixUnstoredPatch(call *patterns.ToolCallSuggestion, src specSource) {
	if call == nil || call.ArgsTemplate == nil {
		return
	}
	ops, ok := call.ArgsTemplate["patch"].([]any)
	if !ok {
		return
	}
	if len(src.RawPatch) > 0 {
		combined := make([]any, 0, len(src.RawPatch)+len(ops))
		combined = append(combined, src.RawPatch...)
		call.ArgsTemplate["patch"] = append(combined, ops...)
	}
	if src.Restore > 0 {
		call.ArgsTemplate["restore"] = src.Restore
	}
}

// --- read-back, find, history ---

// deckFindHit is one occurrence of a find query in a stored spec.
type deckFindHit struct {
	Path    string `json:"path"`
	SlideID string `json:"slide_id,omitempty"`
	Index   *int   `json:"index,omitempty"`
	Excerpt string `json:"excerpt"`
	// Skipped says why a replace left this hit alone.
	Skipped string `json:"skipped,omitempty"`
}

// maxDeckFindHits caps the hits one find reports; hit_count is the full count.
const maxDeckFindHits = 100

// findSkipKeys are fields find and replace leave alone: they select a kind,
// template or composition, and rewriting one as text would break the spec.
var findSkipKeys = map[string]bool{
	"id": true, "kind": true, "type": true, "layout": true,
	"template": true, "archetype": true, "layout_id": true, "slide_type": true,
	"placeholder_id": true, "direction": true,
}

// deckSlidePointers maps each authored slide's JSON Pointer to the slide.
func deckSlidePointers(doc any) map[string]map[string]any {
	out := map[string]map[string]any{}
	root, ok := doc.(map[string]any)
	if !ok {
		return out
	}
	if slides, ok := root["slides"].([]any); ok {
		for i, s := range slides {
			if m, ok := s.(map[string]any); ok {
				out["/slides/"+strconv.Itoa(i)] = m
			}
		}
	}
	st, ok := root["structure"].(map[string]any)
	if !ok {
		return out
	}
	for _, key := range []string{"cover", "closing"} {
		if m, ok := st[key].(map[string]any); ok {
			out["/structure/"+key] = m
		}
	}
	sections, _ := st["sections"].([]any)
	for i, sec := range sections {
		sm, ok := sec.(map[string]any)
		if !ok {
			continue
		}
		slides, _ := sm["slides"].([]any)
		for j, s := range slides {
			if m, ok := s.(map[string]any); ok {
				out[fmt.Sprintf("/structure/sections/%d/slides/%d", i, j)] = m
			}
		}
	}
	return out
}

// findInSpec walks every string and number of a decoded spec and reports the
// ones that match query. With replace non-nil it rewrites them in place and
// returns the equivalent patch ops.
func findInSpec(doc any, state *deckState, query string, replace *string) (hits []deckFindHit, ops []any) {
	f := &specFinder{query: query, replace: replace, slides: deckSlidePointers(doc), indexByID: map[string]int{}}
	if state != nil {
		for i, s := range state.Slides {
			if s.ID != "" {
				f.indexByID[s.ID] = i
			}
		}
	}
	f.queryNumber, f.queryIsNumber = parseFindNumber(query)
	if replace != nil {
		f.replaceNumber, f.replaceIsNumber = parseFindNumber(*replace)
	}
	f.walk(doc, "", func(any) {})
	return f.hits, f.ops
}

// specFinder is one find (or find + replace) pass over a decoded spec.
type specFinder struct {
	query   string
	replace *string

	queryNumber, replaceNumber     float64
	queryIsNumber, replaceIsNumber bool

	slides    map[string]map[string]any // slide pointer → slide
	indexByID map[string]int

	hits []deckFindHit
	ops  []any
}

// walk visits node at pointer; set replaces it in its parent.
func (f *specFinder) walk(node any, pointer string, set func(any)) {
	switch v := node.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			if !findSkipKeys[k] {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			path := pointer + "/" + escapePointerSegment(key)
			if key == "pattern" {
				// Semantic pattern strings are selectors. Raw PatternInput
				// objects carry authored content in values, separate from
				// their name, settings and geometry.
				if pattern, ok := v[key].(map[string]any); ok {
					f.walk(pattern["values"], path+"/values", func(nv any) { pattern["values"] = nv })
				}
				continue
			}
			f.walk(v[key], path, func(nv any) { v[key] = nv })
		}
	case []any:
		for i := range v {
			f.walk(v[i], pointer+"/"+strconv.Itoa(i), func(nv any) { v[i] = nv })
		}
	case string:
		f.visitString(v, pointer, set)
	case float64:
		f.visitNumber(v, pointer, set)
	}
}

func (f *specFinder) visitString(v, pointer string, set func(any)) {
	spans := findSpans(v, f.query)
	if len(spans) == 0 {
		return
	}
	hit := f.hitAt(pointer, findExcerpt(v, spans[0], len(f.query)))
	if f.replace != nil {
		rewritten := replaceSpans(v, spans, len(f.query), *f.replace)
		set(rewritten)
		hit.Excerpt = findExcerpt(rewritten, spans[0], len(*f.replace))
		f.ops = append(f.ops, map[string]any{"op": specPatchReplace, "path": pointer, "value": rewritten})
	}
	f.hits = append(f.hits, hit)
}

func (f *specFinder) visitNumber(v float64, pointer string, set func(any)) {
	if !f.queryIsNumber || v != f.queryNumber {
		return
	}
	hit := f.hitAt(pointer, strconv.FormatFloat(v, 'f', -1, 64))
	switch {
	case f.replace == nil:
	case f.replaceIsNumber:
		set(f.replaceNumber)
		hit.Excerpt = strconv.FormatFloat(f.replaceNumber, 'f', -1, 64)
		f.ops = append(f.ops, map[string]any{"op": specPatchReplace, "path": pointer, "value": f.replaceNumber})
	default:
		hit.Skipped = "a number: the replacement is not numeric"
	}
	f.hits = append(f.hits, hit)
}

// hitAt builds a hit and names the slide the pointer lies in.
func (f *specFinder) hitAt(pointer, excerpt string) deckFindHit {
	hit := deckFindHit{Path: pointer, Excerpt: excerpt}
	for prefix, slide := range f.slides {
		if pointer != prefix && !strings.HasPrefix(pointer, prefix+"/") {
			continue
		}
		if id, ok := slide["id"].(string); ok {
			hit.SlideID = id
			if i, ok := f.indexByID[id]; ok {
				hit.Index = &i
			}
		}
		break
	}
	return hit
}

func escapePointerSegment(seg string) string {
	return strings.ReplaceAll(strings.ReplaceAll(seg, "~", "~0"), "/", "~1")
}

func parseFindNumber(s string) (float64, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return n, err == nil
}

// findSpans returns the byte offsets where query occurs in text, ignoring
// ASCII case. A query that starts or ends with a digit only matches a whole
// number: "9.4" finds "$9.4m" but not "19.4" or "9.45".
func findSpans(text, query string) []int {
	if query == "" || len(query) > len(text) {
		return nil
	}
	hay, needle := asciiLower(text), asciiLower(query)
	var out []int
	for from := 0; from <= len(hay)-len(needle); {
		i := strings.Index(hay[from:], needle)
		if i < 0 {
			break
		}
		start := from + i
		end := start + len(needle)
		if numberBoundary(hay, needle, start, end) {
			out = append(out, start)
			from = end
		} else {
			from = start + 1
		}
	}
	return out
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func numberBoundary(hay, needle string, start, end int) bool {
	if isDigit(needle[0]) && start > 0 {
		prev, width := utf8.DecodeLastRuneInString(hay[:start])
		if isDigit(hay[start-1]) || joinsDigits(hay, prev, start-width, start) {
			return false
		}
	}
	if isDigit(needle[len(needle)-1]) && end < len(hay) {
		next, width := utf8.DecodeRuneInString(hay[end:])
		if isDigit(hay[end]) || joinsDigits(hay, next, end, end+width) {
			return false
		}
	}
	return true
}

// joinsDigits recognizes separators internal to a number. Commas and dots
// between digits can be decimal or grouping marks. Spaced lists are distinct
// because the separator must touch both digits. A space alone groups digits
// only before a three-digit group.
func joinsDigits(s string, sep rune, left, right int) bool {
	if left == 0 || right == len(s) || !isDigit(s[left-1]) || !isDigit(s[right]) {
		return false
	}
	switch sep {
	case '.', ',', '\'', '’':
		return true
	case ' ', '\u00a0', '\u2009', '\u202f':
		return right+2 < len(s) && isDigit(s[right+1]) && isDigit(s[right+2]) &&
			(right+3 == len(s) || !isDigit(s[right+3]))
	default:
		return false
	}
}

func replaceSpans(text string, spans []int, width int, replacement string) string {
	var b strings.Builder
	last := 0
	for _, start := range spans {
		b.WriteString(text[last:start])
		b.WriteString(replacement)
		last = start + width
	}
	b.WriteString(text[last:])
	return b.String()
}

// findExcerpt returns the match with up to 30 bytes of context either side,
// cut on rune boundaries.
func findExcerpt(text string, start, width int) string {
	const context = 30
	from, to := start-context, start+width+context
	prefix, suffix := "…", "…"
	if from <= 0 {
		from, prefix = 0, ""
	}
	if to >= len(text) {
		to, suffix = len(text), ""
	}
	for from > 0 && from < len(text) && !isRuneStart(text[from]) {
		from--
	}
	for to < len(text) && !isRuneStart(text[to]) {
		to++
	}
	return prefix + text[from:to] + suffix
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

// deckStoreReadArgs are validate_deck_spec's read-side arguments.
type deckStoreReadArgs struct {
	Read    string
	Find    string
	Replace *string
}

func parseDeckStoreReadArgs(tool string, request mcp.CallToolRequest) (deckStoreReadArgs, *mcp.CallToolResult) {
	var a deckStoreReadArgs
	var errRes *mcp.CallToolResult
	if a.Read, _, errRes = semanticOptionalString(tool, "read", request); errRes != nil {
		return a, errRes
	}
	if a.Find, _, errRes = semanticOptionalString(tool, "find", request); errRes != nil {
		return a, errRes
	}
	replace, present, errRes := semanticOptionalString(tool, "replace", request)
	if errRes != nil {
		return a, errRes
	}
	if present {
		if a.Find == "" {
			return a, argInvalidValue(tool, diagnostics.CodeMissingParameter, "find",
				"replace rewrites what find locates, so it needs find", "string", "9.4", nil)
		}
		a.Replace = &replace
	}
	if a.Read != "" && a.Replace != nil {
		return a, argInvalidValue(tool, diagnostics.CodeAmbiguousInput, "read",
			"read returns the stored deck without changing it, so it cannot be combined with replace; run the replace first", "string", nil, nil)
	}
	return a, nil
}

// deckSpecReadResult answers the read-only forms of validate_deck_spec: read
// back the spec, one slide, or the history, or list where a query occurs. It
// reports handled=false when the call is an ordinary validation.
func (mc *mcpConfig) deckSpecReadResult(ctx context.Context, tool string, a deckStoreReadArgs, src specSource) (*mcp.CallToolResult, bool) {
	if a.Read == "" && (a.Find == "" || a.Replace != nil) {
		return nil, false
	}
	canonical, name := canonicalSpec(src.Filename, src.Data)
	next := 0
	if src.Handle != nil {
		next = src.Handle.NextSlideID
	}
	canonical, _ = withSlideIDs(canonical, next)
	var doc any
	if err := json.Unmarshal(canonical, &doc); err != nil {
		return argInvalidValue(tool, diagnostics.CodeInvalidParameter, "spec",
			fmt.Sprintf("the spec could not be decoded: %v", err), "object|string", nil, nil), true
	}
	state := specDeckState(name, canonical, src.Template)

	resp := deckSpecEnvelopeResponse{
		FindingEnvelope: diagnostics.BuildEnvelope(diagnostics.EnvelopeOptions{
			Subcommand:  tool,
			InputSHA256: diagnostics.ComputeInputSHA256(src.Data),
		}, nil),
		DeckID:        src.DeckID,
		Stored:        src.DeckID != "" && !src.mutated(),
		ChangedSlides: []int{},
	}
	if src.Handle != nil {
		resp.Revision = src.Handle.Revision
		if src.Restore > 0 {
			resp.Revision = src.Restore
		}
	}

	switch {
	case a.Find != "":
		hits, _ := findInSpec(doc, state, a.Find, nil)
		resp.setHits(hits)
		resp.Summary = fmt.Sprintf("%d occurrence(s) of %q", len(hits), a.Find)
	case a.Read == "spec":
		resp.Spec = canonical
		resp.Summary = "stored spec"
	case a.Read == "history":
		if src.Handle == nil {
			return argInvalidValue(tool, diagnostics.CodeInvalidParameter, "read",
				"history is kept per deck_id; send the deck_id a previous call returned", "string", "history", nextCallRetryWith(tool, "deck_id", "<deck_id from an earlier response>", map[string]any{"read": a.Read})), true
		}
		resp.Revisions, resp.Slides = src.Handle.history()
		resp.Summary = fmt.Sprintf("%d revision(s); current is %d", len(resp.Revisions), src.Handle.Revision)
	case strings.HasPrefix(a.Read, revisionDiffPrefix):
		// Any two kept revisions, not only neighbours (go-slide-creator-rq1z9).
		if src.Handle == nil {
			return argInvalidValue(tool, diagnostics.CodeInvalidParameter, "read",
				"revisions are kept per deck_id; send the deck_id a previous call returned", "string", "diff:1..2", nextCallRetryWith(tool, "deck_id", "<deck_id from an earlier response>", map[string]any{"read": a.Read})), true
		}
		from, to, err := parseRevisionDiff(a.Read, src.Handle.Revision)
		if err == nil {
			resp.Diff, err = src.Handle.diffRevisions(from, to)
		}
		if err != nil {
			return deckReadError(tool, src, err, "history"), true
		}
		resp.ChangedSlides = visualSlideIndices(resp.Diff.Changes)
		resp.Summary = resp.Diff.summary()
	default:
		slide, ref, err := readStoredSlide(doc, state, a.Read)
		if err != nil {
			return deckReadError(tool, src, err, "spec"), true
		}
		resp.Slide, resp.SlideRef = slide, ref
		resp.Summary = "stored slide " + a.Read
	}
	res, err := api.MCPSuccessResult(ctx, resp)
	if err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal %s response: %v", tool, err)), true
	}
	return res, true
}

// deckReadError suggests a bound read that exposes the available slides or
// revisions. For an inline spec or pending patch, keep the author's original
// arguments in their client instead of reflecting them back in the envelope.
func deckReadError(tool string, src specSource, err error, read string) *mcp.CallToolResult {
	if src.DeckID == "" || len(src.RawPatch) > 0 {
		return argInvalidValue("", diagnostics.CodeInvalidParameter, "read",
			err.Error()+". Retry with your original arguments and a corrected read value.", "string", read, nil)
	}
	bindings := map[string]any{"deck_id": src.DeckID}
	if src.Restore > 0 && read != "history" {
		bindings["restore"] = src.Restore
	}
	return argInvalidValue(tool, diagnostics.CodeInvalidParameter, "read", err.Error(), "string", read,
		nextCallRetryWith(tool, "read", read, bindings))
}

// setHits attaches find results, capped at maxDeckFindHits.
func (r *deckSpecEnvelopeResponse) setHits(hits []deckFindHit) {
	n := len(hits)
	r.HitCount = &n
	if n > maxDeckFindHits {
		hits = hits[:maxDeckFindHits]
	}
	if hits == nil {
		hits = []deckFindHit{}
	}
	r.Hits = &hits
}

// readStoredSlide returns one authored slide, named by id or by 0-based index
// into the rendered deck.
func readStoredSlide(doc any, state *deckState, which string) (json.RawMessage, *slideRef, error) {
	slides := authoredSlides(doc)
	var ids []string
	target := ""
	if i, err := strconv.Atoi(which); err == nil {
		if state == nil || i < 0 || i >= len(state.Slides) {
			n := 0
			if state != nil {
				n = len(state.Slides)
			}
			return nil, nil, fmt.Errorf("read: slide index %d is outside the deck (%d slides)", i, n)
		}
		if target = state.Slides[i].ID; target == "" {
			return nil, nil, fmt.Errorf("read: slide index %d is generated from the structure (%s) and has no stored slide; read \"spec\" instead", i, strings.TrimPrefix(state.Slides[i].Key, "@"))
		}
	} else {
		target = which
	}
	for _, s := range slides {
		id, _ := s["id"].(string)
		if id == "" {
			continue
		}
		if id != target {
			ids = append(ids, id)
			continue
		}
		raw, err := json.Marshal(s)
		if err != nil {
			return nil, nil, fmt.Errorf("read: slide %q could not be encoded: %v", which, err)
		}
		ref := &slideRef{ID: id}
		if state != nil {
			for i, st := range state.Slides {
				if st.ID == id {
					ref.Index, ref.SlideNumber, ref.Kind = i, i+1, st.Kind
				}
			}
		}
		return raw, ref, nil
	}
	return nil, nil, fmt.Errorf("read must be \"spec\", \"history\", \"diff:A..B\", or a slide id or 0-based index; no slide has id %q (ids: %s)", which, strings.Join(ids, ", "))
}

// authorCannotActNote reports a finding about the template's own drawing, not
// the author's spec: the contrast fix on deck chrome (footer, page number,
// title-band text). It is true of every call on the deck, so it is reported
// once per deck_id and counted afterwards (go-slide-creator-jbu6e).
func authorCannotActNote(code, message string) bool {
	return (code == "contrast_autofixed" || strings.HasSuffix(code, ".contrast_autofixed")) &&
		strings.HasPrefix(message, "auto-fixed low-contrast text") && strings.Contains(message, " on chrome: ")
}

// noteRepeats marks each key as reported for deckID and returns, per key,
// whether an EARLIER call had already reported it. A call's own repeats are
// all kept: the first report shows every place it happens. An empty deckID
// (nothing stored, nothing to remember against) repeats nothing.
func (s *deckHandleStore) noteRepeats(deckID string, keys []string) []bool {
	seen := make([]bool, len(keys))
	if s == nil || deckID == "" || len(keys) == 0 {
		return seen
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, live := s.entries[deckID]; !live {
		return seen
	}
	if s.noted == nil {
		s.noted = map[string]map[string]bool{}
	}
	for id := range s.noted {
		if _, live := s.entries[id]; !live {
			delete(s.noted, id)
		}
	}
	before := s.noted[deckID]
	if before == nil {
		before = map[string]bool{}
		s.noted[deckID] = before
	}
	fresh := map[string]bool{}
	for i, k := range keys {
		seen[i] = before[k]
		fresh[k] = true
	}
	for k := range fresh {
		before[k] = true
	}
	return seen
}

// repeatedNotesWarning is the count that stands for the notes dropped.
func repeatedNotesWarning(n int) string {
	return fmt.Sprintf("%d template-chrome contrast note(s) already reported for this deck_id are not repeated", n)
}

// quietRepeatedFindings drops the author-cannot-act findings a previous call on
// this deck_id already reported and returns how many it dropped.
func (mc *mcpConfig) quietRepeatedFindings(deckID string, env *diagnostics.FindingEnvelope) int {
	var idx []int
	var keys []string
	for i, f := range env.Findings {
		if authorCannotActNote(f.Code, f.Message) {
			idx = append(idx, i)
			keys = append(keys, f.Code+"|"+f.Message)
		}
	}
	repeated := mc.deckHandles.noteRepeats(deckID, keys)
	drop := map[int]bool{}
	for j, i := range idx {
		if repeated[j] {
			drop[i] = true
		}
	}
	if len(drop) == 0 {
		return 0
	}
	kept := make([]diagnostics.Finding, 0, len(env.Findings)-len(drop))
	for i, f := range env.Findings {
		if !drop[i] {
			kept = append(kept, f)
		}
	}
	env.Findings = kept
	summary := make([]diagnostics.Diagnostic, len(kept))
	for i, f := range kept {
		summary[i].Severity = f.Severity
	}
	env.Summary = diagnostics.Summary(summary)
	return len(drop)
}

// quietRepeatedDiagnostics is quietRepeatedFindings for a render's diagnostics.
func (mc *mcpConfig) quietRepeatedDiagnostics(deckID string, ds []semanticDiagnostic) ([]semanticDiagnostic, int) {
	var idx []int
	var keys []string
	for i, d := range ds {
		if authorCannotActNote(d.Code, d.Message) {
			idx = append(idx, i)
			keys = append(keys, d.Code+"|"+d.Message)
		}
	}
	repeated := mc.deckHandles.noteRepeats(deckID, keys)
	drop := map[int]bool{}
	for j, i := range idx {
		if repeated[j] {
			drop[i] = true
		}
	}
	if len(drop) == 0 {
		return ds, 0
	}
	kept := make([]semanticDiagnostic, 0, len(ds)-len(drop))
	for i, d := range ds {
		if !drop[i] {
			kept = append(kept, d)
		}
	}
	return kept, len(drop)
}
