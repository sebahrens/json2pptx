package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sebahrens/json2pptx/internal/generator"
)

// The validated-generation cache (go-slide-creator-ubbkl).
//
// validate_deck_spec generates the deck once into a scratch directory and
// throws the file away; render_deck_spec then generated it again. Generation is
// deterministic in what it is given, so the validated deck is kept under a
// fingerprint of everything generation reads, and a render with the same
// fingerprint promotes it: the file is written to the render's output path and
// the validated result is returned, with no second generation. Any difference
// (spec, template bytes, local asset bytes, output validation, SVG config)
// changes the fingerprint and generates afresh.

const (
	validatedRunEntries  = 4
	validatedRunMaxBytes = 96 << 20
)

// generationRuns counts full generations made by runCompiledDeckSpec; tests
// read it to pin "validate then render generates once".
var generationRuns atomic.Int64

type validatedRun struct {
	key    string
	result []byte // JSON of the semanticRenderResult: a render gets its own copy
	pptx   []byte
	// base is the fingerprint of the same generation with every speaker note
	// blanked, and notes the notes it carried, per slide: a revision that
	// changes only notes patches the kept deck instead of generating it again.
	base  string
	notes []string
}

// validatedRunStore keeps the most recent validated decks.
type validatedRunStore struct {
	mu      sync.Mutex
	entries []*validatedRun // oldest first
}

func newValidatedRunStore() *validatedRunStore { return &validatedRunStore{} }

func (s *validatedRunStore) put(e *validatedRun) {
	if s == nil || len(e.pptx) > validatedRunMaxBytes {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.entries[:0:0]
	for _, old := range s.entries {
		if old.key != e.key {
			kept = append(kept, old)
		}
	}
	kept = append(kept, e)
	total, from := 0, len(kept)
	for from > 0 && len(kept)-from < validatedRunEntries && total+len(kept[from-1].pptx) <= validatedRunMaxBytes {
		from--
		total += len(kept[from].pptx)
	}
	s.entries = kept[from:]
}

// sameBase is the newest kept run that generated the same deck apart from its
// speaker notes, other than the run named by key.
func (s *validatedRunStore) sameBase(base, key string) *validatedRun {
	if s == nil || base == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.entries) - 1; i >= 0; i-- {
		if e := s.entries[i]; e.base == base && e.key != key {
			return e
		}
	}
	return nil
}

func (s *validatedRunStore) get(key string) *validatedRun {
	if s == nil || key == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.entries {
		if e.key == key {
			return e
		}
	}
	return nil
}

type keepValidatedRunKey struct{}

// withKeepValidatedRun marks a validate call's own evaluation: only that run
// is kept for a following render; the remedy search's trial runs are not.
func withKeepValidatedRun(ctx context.Context) context.Context {
	return context.WithValue(ctx, keepValidatedRunKey{}, true)
}

func keepsValidatedRun(ctx context.Context) bool {
	v, _ := ctx.Value(keepValidatedRunKey{}).(bool)
	return v
}

// runFingerprint names one generation: key covers everything generation reads;
// base is the same without the speaker notes, which reach the file only as
// notes parts.
type runFingerprint struct {
	key, base string
	notes     []string
	subtitled []bool
}

// validatedRunFingerprint names a generation: the compiled deck, the compile
// diagnostics, the template file's bytes, the bytes of every local file the
// deck names, and the options generation reads. "" means the generation cannot
// be fingerprinted (a URL asset, an unreadable template) and is never cached.
func (mc *mcpConfig) validatedRunFingerprint(input *PresentationInput, diags any, templateHash, baseDir string, opts specRunOptions) string {
	return mc.runFingerprints(input, diags, templateHash, baseDir, opts).key
}

func (mc *mcpConfig) runFingerprints(input *PresentationInput, diags any, templateHash, baseDir string, opts specRunOptions) runFingerprint {
	if mc.validatedRuns == nil || templateHash == "" || hasURLReferences(input.Slides) {
		return runFingerprint{}
	}
	deck, err := json.Marshal(input)
	if err != nil {
		return runFingerprint{}
	}
	diagJSON, err := json.Marshal(diags)
	if err != nil {
		return runFingerprint{}
	}
	fp := runFingerprint{key: mc.hashRun(deck, diagJSON, templateHash, baseDir, opts, input)}
	blank := *input
	blank.Slides = append([]SlideInput(nil), input.Slides...)
	for i := range blank.Slides {
		fp.notes = append(fp.notes, blank.Slides[i].SpeakerNotes)
		fp.subtitled = append(fp.subtitled, blank.Slides[i].Subtitle != "")
		blank.Slides[i].SpeakerNotes = ""
	}
	if blankDeck, err := json.Marshal(&blank); err == nil {
		fp.base = mc.hashRun(blankDeck, diagJSON, templateHash, baseDir, opts, input)
	}
	return fp
}

func (mc *mcpConfig) hashRun(deck, diagJSON []byte, templateHash, baseDir string, opts specRunOptions, input *PresentationInput) string {
	h := sha256.New()
	fmt.Fprintf(h, "deck=%d\n", len(deck))
	h.Write(deck)
	fmt.Fprintf(h, "\ndiags=%d\n", len(diagJSON))
	h.Write(diagJSON)
	fmt.Fprintf(h, "\ntemplate=%s\nbase=%s\nvalidation=%s\nsvg=%s/%v/%s/%d\naccent=%s\nallow=%v\n",
		templateHash, baseDir, opts.OutputValidation,
		mc.cfg.SVG.Strategy, mc.cfg.SVG.Scale, mc.cfg.SVG.NativeCompatibility, mc.cfg.SVG.MaxPNGWidth,
		input.AccentStrategy, mc.cfg.Images.AllowedBasePaths)
	h.Write(localAssetStamp(deck, baseDir))
	return hex.EncodeToString(h.Sum(nil))
}

// localAssetStamp hashes every string in the deck that names an existing
// file, so a replaced image changes the fingerprint.
func localAssetStamp(deck []byte, baseDir string) []byte {
	var doc any
	if json.Unmarshal(deck, &doc) != nil {
		return nil
	}
	seen := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			if x != "" && len(x) < 1024 && !strings.ContainsAny(x, "\n<>") {
				seen[x] = true
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		case map[string]any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(doc)
	names := make([]string, 0, len(seen))
	for s := range seen {
		names = append(names, s)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, s := range names {
		p := filepath.Clean(s)
		if !filepath.IsAbs(p) && baseDir != "" {
			p = filepath.Join(baseDir, p)
		}
		info, err := os.Stat(p) //nolint:gosec,nolintlint // read-only stat of a path the deck names, only fingerprinted
		if err != nil || info.IsDir() || info.Size() > 64<<20 {
			continue
		}
		data, err := os.ReadFile(p) //nolint:gosec,nolintlint // a path the deck itself names, read only to fingerprint it
		if err != nil {
			continue
		}
		fmt.Fprintf(h, "%s=%x\n", s, sha256.Sum256(data))
	}
	return h.Sum(nil)
}

// keepValidatedRun stores a successful run for a later render.
func (mc *mcpConfig) keepValidatedRun(fp runFingerprint, res semanticRenderResult) {
	if mc.validatedRuns == nil || fp.key == "" || !res.OK || res.OutputPath == "" || res.ContentHash == "" {
		return
	}
	f, err := os.Open(res.OutputPath) // #nosec G304 -- the rendered deck's output path
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > validatedRunMaxBytes {
		return
	}
	pptx, err := io.ReadAll(io.LimitReader(f, validatedRunMaxBytes+1))
	if err != nil || len(pptx) > validatedRunMaxBytes {
		return
	}
	// Another render may have replaced the destination after publication.
	sum := sha256.Sum256(pptx)
	if hex.EncodeToString(sum[:]) != res.ContentHash {
		return
	}
	body, err := json.Marshal(res)
	if err != nil {
		return
	}
	mc.validatedRuns.put(&validatedRun{key: fp.key, result: body, pptx: pptx, base: fp.base, notes: fp.notes})
}

// promoteValidatedRun answers a render from the deck validate already
// generated: the file goes to the render's own output path and the validated
// result is returned with that path. ok=false means generate afresh.
func (mc *mcpConfig) promoteValidatedRun(key, outputPath string, start time.Time) (semanticRenderResult, bool) {
	var res semanticRenderResult
	e := mc.validatedRuns.get(key)
	if e == nil || json.Unmarshal(e.result, &res) != nil {
		return res, false
	}
	return writePromotedDeck(res, e.pptx, outputPath, start)
}

// writePromotedDeck writes a kept deck to a render's output path and returns
// the kept result pointed at it.
func writePromotedDeck(res semanticRenderResult, pptx []byte, outputPath string, start time.Time) (semanticRenderResult, bool) {
	outputPath = filepath.Clean(outputPath)
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return res, false
	}
	unlock := lockOutputPath(outputPath)
	defer unlock()
	_, statErr := os.Stat(outputPath)
	tmp, err := os.CreateTemp(filepath.Dir(outputPath), ".promote-*.pptx")
	if err != nil {
		return res, false
	}
	_, werr := tmp.Write(pptx)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), outputPath) != nil {
		_ = os.Remove(tmp.Name())
		return res, false
	}
	res.OutputPath = outputPath
	res.Overwrote = statErr == nil
	res.DurationMs = time.Since(start).Milliseconds()
	return res, true
}

// patchKeptNotes answers a render whose deck differs from a kept one only in
// speaker notes: the kept deck takes the new notes and nothing is generated
// (go-slide-creator-ubbkl). ok=false means generate afresh: no kept deck of the
// same shape, a deck that was split into more slides than the spec has (the
// notes' slide positions would not line up), a slide whose subtitle may go into
// its notes, or notes the patch cannot write (removed, or no notes master yet).
func (mc *mcpConfig) patchKeptNotes(fp runFingerprint, outputPath string, start time.Time) (semanticRenderResult, bool) {
	var res semanticRenderResult
	e := mc.validatedRuns.sameBase(fp.base, fp.key)
	if e == nil || len(e.notes) != len(fp.notes) || json.Unmarshal(e.result, &res) != nil || res.SlideCount != len(fp.notes) {
		return res, false
	}
	changed := map[int]string{}
	for i, text := range fp.notes {
		if text == e.notes[i] {
			continue
		}
		if fp.subtitled[i] || strings.TrimSpace(text) == "" {
			return res, false
		}
		changed[i] = text
	}
	patched, ok, err := generator.PatchSpeakerNotes(e.pptx, changed)
	if err != nil || !ok {
		return res, false
	}
	sum := sha256.Sum256(patched)
	res.ContentHash = hex.EncodeToString(sum[:])
	out, ok := writePromotedDeck(res, patched, outputPath, start)
	if !ok {
		return res, false
	}
	if body, err := json.Marshal(out); err == nil {
		mc.validatedRuns.put(&validatedRun{key: fp.key, result: body, pptx: patched, base: fp.base, notes: fp.notes})
	}
	return out, true
}
