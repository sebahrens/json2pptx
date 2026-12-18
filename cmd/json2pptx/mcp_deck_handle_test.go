package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

// handleTestSpec is a five-slide DeckSpec: enough slides that "which one did my
// patch touch" is a real question.
const handleTestSpec = `{
  "meta": {"title": "Quarterly Review", "template": "midnight-blue"},
  "slides": [
    {"kind": "title", "title": "Quarterly Review", "subtitle": "FY26 Q2"},
    {"kind": "section", "title": "Where we stand"},
    {"kind": "kpi_snapshot", "title": "The numbers", "kpis": [{"value": "42%", "label": "Growth"}, {"value": "1.2M", "label": "ARR"}]},
    {"kind": "section", "title": "What we do next"},
    {"kind": "closing", "title": "Approve the plan"}
  ]
}`

// deckSpecEnvelope re-decodes a validate_deck_spec result.
func deckSpecEnvelope(t *testing.T, res *mcp.CallToolResult) deckSpecEnvelopeResponse {
	t.Helper()
	if res.IsError {
		t.Fatalf("tool returned an error result: %+v", res.Content)
	}
	var out deckSpecEnvelopeResponse
	structuredInto(t, res.StructuredContent, &out)
	return out
}

// TestDeckHandleRoundTrip is the go-slide-creator-voxp acceptance test: a spec
// validated once comes back with a deck_id, and the revision that follows is a
// deck_id plus a one-op patch — no spec — which the server applies to its own
// copy and reports back as a single changed slide.
func TestDeckHandleRoundTrip(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())

	first := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": handleTestSpec}))
	if !first.OK {
		t.Fatalf("baseline spec should validate clean, got %+v", first.Findings)
	}
	if first.DeckID == "" {
		t.Fatal("validate_deck_spec returned no deck_id — the revision has nothing to hold on to")
	}
	if len(first.ChangedSlides) != 0 {
		t.Errorf("a first call changed nothing, got changed_slides=%v", first.ChangedSlides)
	}

	// The whole revision: a handle and one op. This is the request body the bead
	// measured as ~120 bytes against a 3,695-byte spec re-upload.
	patch := []any{map[string]any{"op": "replace", "path": "/slides/3/title", "value": "Where we go next"}}
	args := map[string]any{"deck_id": first.DeckID, "patch": patch}
	body, err := json.Marshal(args)
	if err != nil {
		t.Fatalf("marshal patch call: %v", err)
	}
	if len(body) > 200 {
		t.Errorf("a one-field revision costs %d request bytes, want a small patch call", len(body))
	}

	second := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, args))
	if !second.OK {
		t.Fatalf("patched spec should validate clean, got %+v", second.Findings)
	}
	if second.DeckID != first.DeckID {
		t.Errorf("deck_id changed across a patch: %q → %q; one handle should cover the session", first.DeckID, second.DeckID)
	}
	if want := []int{3}; !equalInts(second.ChangedSlides, want) {
		t.Errorf("changed_slides = %v, want %v", second.ChangedSlides, want)
	}

	// The patch persisted: a third call with the handle alone sees the new title
	// and reports nothing changed.
	third := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": first.DeckID}))
	if len(third.ChangedSlides) != 0 {
		t.Errorf("an unpatched handle call changed nothing, got %v", third.ChangedSlides)
	}
	stored, ok := mc.deckHandles.Load(first.DeckID)
	if !ok {
		t.Fatal("handle disappeared after three calls")
	}
	if !strings.Contains(string(stored.Spec), "Where we go next") {
		t.Errorf("stored spec did not keep the patch:\n%s", stored.Spec)
	}
}

func unpinnedHandleSpec() string {
	return strings.Replace(renderSpecWithTitle("Template continuity"), "  template: midnight-blue\n", "", 1)
}

func TestDeckHandleValidateThenRenderKeepsChosenTemplate(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	first := renderDeckSpec(t, mc, map[string]any{"spec": unpinnedHandleSpec(), "template": "midnight-blue"})
	if first.DeckID == "" || first.Template != "midnight-blue" {
		t.Fatalf("initial render handle/template = %q/%q", first.DeckID, first.Template)
	}
	if first.Explanation == nil || first.Explanation.Template != "midnight-blue" {
		t.Errorf("initial render explanation uses template %+v", first.Explanation)
	}
	validated := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{
		"deck_id": first.DeckID,
		"patch":   []any{map[string]any{"op": "replace", "path": "/slides/1/title", "value": "Next steps"}},
	}))
	if !validated.OK || !equalInts(validated.ChangedSlides, []int{1}) {
		t.Fatalf("patched validation = ok:%v changed:%v findings:%+v", validated.OK, validated.ChangedSlides, validated.Findings)
	}
	explainedResult := mustCall(t, mc.handleExplainDeckSpec, map[string]any{"deck_id": first.DeckID})
	if explainedResult.IsError {
		t.Fatalf("explain failed: %+v", explainedResult.Content)
	}
	var explained explainDeckSpecResponse
	structuredInto(t, explainedResult.StructuredContent, &explained)
	if explained.Template != "midnight-blue" {
		t.Errorf("explain changed the template to %q", explained.Template)
	}
	second := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID})
	if second.Template != "midnight-blue" {
		t.Errorf("validate then render changed the template to %q", second.Template)
	}
	if second.DeckID != first.DeckID {
		t.Errorf("deck handle changed from %q to %q", first.DeckID, second.DeckID)
	}
}

func TestDeckHandleUpdatePreservesOmittedMetadata(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	id := mc.rememberDeckSource("", nil, []byte(unpinnedHandleSpec()), "authored.yaml", deckTemplateSource{Template: "midnight-blue"})
	if id == "" {
		t.Fatal("no deck handle")
	}
	h, _ := mc.deckHandles.Load(id)
	mc.rememberDeckSource(id, h, []byte(unpinnedHandleSpec()), "", deckTemplateSource{Template: ""})
	h, ok := mc.deckHandles.Load(id)
	if !ok {
		t.Fatal("updated handle missing")
	}
	if h.Template != "midnight-blue" || h.Filename != "authored.json" {
		t.Errorf("omitted metadata was lost: template=%q filename=%q", h.Template, h.Filename)
	}
	mc.rememberDeckSource(id, h, []byte(unpinnedHandleSpec()), "renamed.yaml", deckTemplateSource{Template: "studio-rail"})
	h, ok = mc.deckHandles.Load(id)
	if !ok || h.Template != "studio-rail" || h.Filename != "renamed.json" {
		t.Errorf("explicit metadata did not replace the old values: handle=%+v loaded=%v", h, ok)
	}
}

func TestValidateDeckHandleUsesRememberedTemplateForDiagnostics(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	id := mc.rememberDeckSource("", nil, []byte(unpinnedHandleSpec()), "authored.yaml", deckTemplateSource{Template: "definitely-not-a-template"})
	res := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": id}))
	if res.OK {
		t.Fatalf("validation ignored the handle's unavailable template: %+v", res.Findings)
	}
	found := false
	for _, f := range res.Findings {
		if strings.Contains(f.Code, "TEMPLATE_NOT_FOUND") {
			found = true
		}
	}
	if !found {
		t.Errorf("missing template diagnostic for handle template: %+v", res.Findings)
	}
}

// The spec's pin is the deck's template: it outranks a remembered default, and
// a call's template argument replaces it for that call only
// (go-slide-creator-ifkxs).
func TestPinnedTemplateOverridesRememberedOrRequestedTemplate(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	pinned := renderDeckSpec(t, mc, map[string]any{
		"spec":     renderSpecWithTitle("Pinned template"),
		"template": "studio-rail",
	})
	if pinned.Template != "studio-rail" || pinned.Explanation == nil || pinned.Explanation.Template != "studio-rail" {
		t.Errorf("the template argument did not render this call: template=%q explanation=%+v", pinned.Template, pinned.Explanation)
	}
	if len(pinned.Warnings) == 0 || !strings.Contains(pinned.Warnings[0], `overrides meta.template "midnight-blue" for this call only`) {
		t.Errorf("the response does not say the pin was replaced: %v", pinned.Warnings)
	}
	if h, ok := mc.deckHandles.Load(pinned.DeckID); !ok || h.Template != "midnight-blue" {
		t.Errorf("the deck is not bound to its pin: %+v", h)
	}
	back := renderDeckSpec(t, mc, map[string]any{"deck_id": pinned.DeckID})
	if back.Template != "midnight-blue" {
		t.Errorf("the next render without the argument is on %q, want the pin", back.Template)
	}
	explainedResult := mustCall(t, mc.handleExplainDeckSpec, map[string]any{"deck_id": pinned.DeckID})
	if explainedResult.IsError {
		t.Fatalf("explain failed: %+v", explainedResult.Content)
	}
	var explained explainDeckSpecResponse
	structuredInto(t, explainedResult.StructuredContent, &explained)
	if explained.Template != "midnight-blue" {
		t.Errorf("explanation ignored spec pin: %q", explained.Template)
	}

	// A stale remembered default must not cause a false missing-template
	// diagnostic when the spec itself pins a valid template.
	id := mc.rememberDeckSource("", nil, []byte(renderSpecWithTitle("Pinned template")), "pinned.yaml", deckTemplateSource{Template: "definitely-not-a-template"})
	validated := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": id}))
	if !validated.OK {
		t.Errorf("validation used stale remembered template instead of pin: %+v", validated.Findings)
	}
}

// explain_deck_spec is a read-only planning view: called with a template on a
// deck_id that has none it plans on that template, leaves the handle unbound
// and says so, where validate_deck_spec and render_deck_spec bind it
// (go-slide-creator-jrrp4).
func TestExplainDeckSpecDoesNotBindTheHandle(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	explain := func(args map[string]any) explainDeckSpecResponse {
		t.Helper()
		res := mustCall(t, mc.handleExplainDeckSpec, args)
		if res.IsError {
			t.Fatalf("explain failed: %+v", res.Content)
		}
		var out explainDeckSpecResponse
		structuredInto(t, res.StructuredContent, &out)
		return out
	}
	readOnly := func(e explainDeckSpecResponse) bool {
		return strings.Contains(strings.Join(e.Warnings, "\n"), "explain_deck_spec is read-only and leaves the deck_id unbound")
	}

	first := explain(map[string]any{"spec": unpinnedHandleSpec(), "template": "studio-rail"})
	if first.DeckID == "" || first.Template != "studio-rail" || !readOnly(first) {
		t.Fatalf("explain on an unbound deck: deck_id=%q template=%q warnings=%v", first.DeckID, first.Template, first.Warnings)
	}
	if h, ok := mc.deckHandles.Load(first.DeckID); !ok || h.Template != "" || h.TemplatePath != "" {
		t.Fatalf("explain bound the handle: %+v", h)
	}
	again := explain(map[string]any{"deck_id": first.DeckID, "template": "studio-rail"})
	if !readOnly(again) {
		t.Errorf("explain on the still unbound deck_id does not say it is read-only: %v", again.Warnings)
	}
	if plain := explain(map[string]any{"deck_id": first.DeckID}); plain.Template == "studio-rail" || readOnly(plain) {
		t.Errorf("explain without a template: template=%q warnings=%v", plain.Template, plain.Warnings)
	}

	// validate binds; from then on the notice is the bound deck's own.
	deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": first.DeckID, "template": "studio-rail"}))
	if h, ok := mc.deckHandles.Load(first.DeckID); !ok || h.Template != "studio-rail" {
		t.Fatalf("validate_deck_spec did not bind the handle: %+v", h)
	}
	other := explain(map[string]any{"deck_id": first.DeckID, "template": "warm-coral"})
	if other.Template != "warm-coral" || readOnly(other) || !strings.Contains(strings.Join(other.Warnings, "\n"), `stays bound to "studio-rail"`) {
		t.Errorf("explain on a bound deck: template=%q warnings=%v", other.Template, other.Warnings)
	}
	if h, _ := mc.deckHandles.Load(first.DeckID); h.Template != "studio-rail" {
		t.Errorf("explain rebound the handle to %q", h.Template)
	}
}

// TestDeckHandleExpiry pins the TTL contract: a handle older than the TTL is
// gone, and using it is a diagnosed error naming spec as the way back — not a
// silent render of a stale deck.
func TestDeckHandleExpiry(t *testing.T) {
	ctx := context.Background()
	mc := newTestMC(t, withDeckHandles())

	clock := time.Now()
	mc.deckHandles.now = func() time.Time { return clock }

	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": handleTestSpec}))
	id := env.DeckID
	if id == "" {
		t.Fatal("no deck_id to expire")
	}
	if _, ok := mc.deckHandles.Load(id); !ok {
		t.Fatal("handle not loadable immediately after it was minted")
	}

	// Just inside the TTL: still there.
	clock = clock.Add(deckHandleTTL - time.Minute)
	if _, ok := mc.deckHandles.Load(id); !ok {
		t.Fatalf("handle expired %v early", time.Minute)
	}

	// Past it: gone, and the call that names it is an error.
	clock = clock.Add(2 * time.Minute)
	if _, ok := mc.deckHandles.Load(id); ok {
		t.Fatal("handle survived its TTL")
	}
	res, err := mc.handleValidateDeckSpec(ctx, makeRequest(map[string]any{"deck_id": id}))
	if err != nil {
		t.Fatalf("validate_deck_spec(expired deck_id) returned a go error: %v", err)
	}
	if !res.IsError {
		t.Fatal("an expired deck_id must be a tool error, not a silent pass")
	}
	text := resultText(res)
	if !strings.Contains(text, "expired") || !strings.Contains(text, "spec") {
		t.Errorf("expiry error should say the handle expired and name spec as the way back, got:\n%s", text)
	}
}

// TestDeckHandleRefreshesTTLOnUse pins that an actively edited deck does not
// expire out from under a long revision loop.
func TestDeckHandleRefreshesTTLOnUse(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	clock := time.Now()
	mc.deckHandles.now = func() time.Time { return clock }

	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": handleTestSpec}))
	id := env.DeckID

	// Touch it every half-TTL for three TTLs' worth of wall clock.
	for i := 0; i < 6; i++ {
		clock = clock.Add(deckHandleTTL / 2)
		if _, ok := mc.deckHandles.Load(id); !ok {
			t.Fatalf("handle expired at step %d despite continuous use", i)
		}
		res := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": id}))
		if res.DeckID != id {
			t.Fatalf("step %d: deck_id changed to %q", i, res.DeckID)
		}
	}
}

// TestDeckHandleExactlyOneSpecSource pins the three accepted call forms: spec,
// deck_id, or deck_id+patch. Sending both, or a patch with no handle, is a
// diagnosed error rather than a guess at which the caller meant.
func TestDeckHandleExactlyOneSpecSource(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())

	cases := []struct {
		name string
		args map[string]any
		want string
	}{
		{"spec and deck_id", map[string]any{"spec": handleTestSpec, "deck_id": "deck_abc"}, "not both"},
		{"patch without deck_id", map[string]any{"spec": handleTestSpec, "patch": []any{}}, "needs deck_id"},
		{"neither", map[string]any{}, "spec"},
		{"unknown deck_id", map[string]any{"deck_id": "deck_nope"}, "unknown or expired"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := mc.handleValidateDeckSpec(context.Background(), makeRequest(tc.args))
			if err != nil {
				t.Fatalf("go error: %v", err)
			}
			if !res.IsError {
				t.Fatalf("want a tool error, got %+v", res.StructuredContent)
			}
			if text := resultText(res); !strings.Contains(text, tc.want) {
				t.Errorf("error text should mention %q, got:\n%s", tc.want, text)
			}
		})
	}
}

// TestSpecPatchOps covers the patch vocabulary against a stored deck, including
// the two structural edits a revision needs (insert a slide, drop one) and what
// each reports as changed.
func TestSpecPatchOps(t *testing.T) {
	newSlide := map[string]any{"kind": "section", "title": "Competition"}
	cases := []struct {
		name    string
		ops     []any
		want    []int
		slides  int
		contain string
	}{
		{
			name:    "replace a field",
			ops:     []any{map[string]any{"op": "replace", "path": "/slides/0/subtitle", "value": "FY26 Q3"}},
			want:    []int{0},
			slides:  5,
			contain: "FY26 Q3",
		},
		{
			// replace on a field the spec does not hold yet sets it, as add
			// does (go-slide-creator-39384).
			name:    "replace upserts a field the spec lacks",
			ops:     []any{map[string]any{"op": "replace", "path": "/slides/4/subtitle", "value": "UPSERTED-NOTE"}},
			want:    []int{4},
			slides:  5,
			contain: "UPSERTED-NOTE",
		},
		{
			// The inserted divider is new, and the divider after it is now
			// chapter 3 instead of 2. The two slides that only shifted are
			// renumbered, which changed_slides does not list
			// (go-slide-creator-v5e9h).
			name:    "insert a slide: the tail only shifts",
			ops:     []any{map[string]any{"op": "add", "path": "/slides/2", "value": newSlide}},
			want:    []int{2, 4},
			slides:  6,
			contain: "Competition",
		},
		{
			name:   "append a slide",
			ops:    []any{map[string]any{"op": "add", "path": "/slides/-", "value": newSlide}},
			want:   []int{5},
			slides: 6,
		},
		{
			// Removing the first divider renumbers the second one's chapter.
			name:   "remove a slide",
			ops:    []any{map[string]any{"op": "remove", "path": "/slides/1"}},
			want:   []int{2},
			slides: 4,
		},
		{
			name: "retarget the template",
			ops:  []any{map[string]any{"op": "replace", "path": "/meta/template", "value": "studio-rail"}},
			// A deck-level edit restyles every slide (go-slide-creator-6p9mm).
			want:    []int{0, 1, 2, 3, 4},
			slides:  5,
			contain: "studio-rail",
		},
		{
			name: "several ops apply in order",
			ops: []any{
				map[string]any{"op": "replace", "path": "/slides/1/title", "value": "Standing"},
				map[string]any{"op": "add", "path": "/slides/-", "value": newSlide},
			},
			want:   []int{1, 5},
			slides: 6,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			first := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": handleTestSpec}))
			got := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": first.DeckID, "patch": tc.ops}))
			if !equalInts(got.ChangedSlides, tc.want) {
				t.Errorf("changed_slides = %v, want %v", got.ChangedSlides, tc.want)
			}
			stored, ok := mc.deckHandles.Load(first.DeckID)
			if !ok {
				t.Fatal("handle lost")
			}
			if n := len(slideDigests(stored.Spec)); n != tc.slides {
				t.Errorf("stored spec has %d slides, want %d", n, tc.slides)
			}
			if tc.contain != "" && !strings.Contains(string(stored.Spec), tc.contain) {
				t.Errorf("stored spec missing %q:\n%s", tc.contain, stored.Spec)
			}
		})
	}
}

// TestSpecPatchRejectsBadOps pins that a malformed patch is refused with the
// offending index and a copy-ready example, rather than partially applied.
func TestSpecPatchRejectsBadOps(t *testing.T) {
	cases := []struct {
		name string
		ops  any
		want string
	}{
		{"unknown op", []any{map[string]any{"op": "frobnicate", "path": "/slides/0/title", "value": "x"}}, "unknown patch op"},
		{"relative path", []any{map[string]any{"op": "replace", "path": "slides/0/title", "value": "x"}}, "JSON Pointer"},
		{"missing value", []any{map[string]any{"op": "replace", "path": "/slides/0/title"}}, "needs a value"},
		{"index past the end", []any{map[string]any{"op": "replace", "path": "/slides/9/title", "value": "x"}}, "outside the array"},
		{"replace below an object that is not there", []any{map[string]any{"op": "replace", "path": "/meta/chrome/footer", "value": "x"}}, `{"op":"add","path":"/meta/chrome","value":{}}`},
		{"root", []any{map[string]any{"op": "replace", "path": "/", "value": map[string]any{}}}, "not the document root"},
		{"not an array", map[string]any{"op": "replace"}, "array of {op, path, value}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			first := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": handleTestSpec}))
			res, err := mc.handleValidateDeckSpec(context.Background(), makeRequest(map[string]any{"deck_id": first.DeckID, "patch": tc.ops}))
			if err != nil {
				t.Fatalf("go error: %v", err)
			}
			if !res.IsError {
				t.Fatalf("want a tool error, got %+v", res.StructuredContent)
			}
			if text := resultText(res); !strings.Contains(text, tc.want) {
				t.Errorf("error text should mention %q, got:\n%s", tc.want, text)
			}
			// A refused patch leaves the stored deck exactly as it was.
			stored, _ := mc.deckHandles.Load(first.DeckID)
			if n := len(slideDigests(stored.Spec)); n != 5 {
				t.Errorf("a refused patch mutated the stored deck: %d slides", n)
			}
		})
	}
}

// TestDeckHandleStoreIsNilTolerant pins that a config without a handle store
// (the CLI paths and older tests) still works: no deck_id, no panic.
func TestDeckHandleStoreIsNilTolerant(t *testing.T) {
	var store *deckHandleStore
	if id := store.Save(&deckHandle{}); id != "" {
		t.Errorf("nil store minted id %q", id)
	}
	store.Update("deck_x", nil, &deckHandle{})
	if _, ok := store.Load("deck_x"); ok {
		t.Error("nil store loaded something")
	}

	mc := newTestMC(t, withBareConfig())
	res, err := mc.handleValidateDeckSpec(context.Background(), makeRequest(map[string]any{"spec": handleTestSpec}))
	if err != nil {
		t.Fatalf("go error: %v", err)
	}
	env := deckSpecEnvelope(t, res)
	if env.DeckID != "" {
		t.Errorf("a server without a handle store must omit deck_id, got %q", env.DeckID)
	}
}

// mustCall invokes an MCP handler with the given arguments.
func mustCall(t *testing.T, h func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error), args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := h(context.Background(), makeRequest(args))
	if err != nil {
		t.Fatalf("handler returned a go error: %v", err)
	}
	return res
}

func equalInts(got, want []int) bool {
	return slices.Equal(got, want)
}

// TestDeckHandlePatchesAYAMLSpec pins that the handle normalizes what it stores:
// a YAML spec is patchable, and the stored copy re-parses as the deck it was.
func TestDeckHandlePatchesAYAMLSpec(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	first := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": validSemanticSpec}))
	if !first.OK {
		t.Fatalf("baseline YAML spec should validate clean, got %+v", first.Findings)
	}
	if first.DeckID == "" {
		t.Fatal("a YAML spec should still get a deck_id")
	}
	second := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{
		"deck_id": first.DeckID,
		"patch":   []any{map[string]any{"op": "replace", "path": "/slides/1/title", "value": "Thank you"}},
	}))
	if !second.OK {
		t.Fatalf("patched YAML spec should validate clean, got %+v", second.Findings)
	}
	if want := []int{1}; !equalInts(second.ChangedSlides, want) {
		t.Errorf("changed_slides = %v, want %v", second.ChangedSlides, want)
	}
	stored, _ := mc.deckHandles.Load(first.DeckID)
	if !strings.HasSuffix(stored.Filename, ".json") {
		t.Errorf("stored filename %q must claim JSON — the stored bytes are JSON and Parse dispatches on the extension", stored.Filename)
	}
	if !strings.Contains(string(stored.Spec), "Thank you") {
		t.Errorf("stored spec lost the patch:\n%s", stored.Spec)
	}
}
