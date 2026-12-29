package generator

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sebahrens/json2pptx/svggen"
)

// The exhibit render cache (go-slide-creator-ubbkl).
//
// A long-lived server regenerates a deck for every revision: validate, render,
// a repair trial, a notes-only patch. The charts and diagrams are the slow part
// of generation, and a revision that did not touch an exhibit asks svggen for
// the same request it asked a moment ago. The cache keeps the last renders
// under a hash of the request (every field svggen reads, including the ones the
// JSON form omits), so an unchanged exhibit costs a copy. It is off unless the
// process opts in with EnableExhibitCache: the CLI renders each deck once, and
// tests that reconfigure svggen between renders see no stale hit.

const (
	exhibitCacheEntries  = 256
	exhibitCacheMaxBytes = 128 << 20
)

var (
	exhibitCache      atomic.Pointer[exhibitRenderCache]
	exhibitCacheHits  atomic.Int64
	exhibitCacheCalls atomic.Int64
)

// EnableExhibitCache turns the process-wide exhibit render cache on (or off,
// dropping what it holds).
func EnableExhibitCache(on bool) {
	if !on {
		exhibitCache.Store(nil)
		return
	}
	if exhibitCache.Load() == nil {
		exhibitCache.CompareAndSwap(nil, newExhibitRenderCache())
	}
}

// ExhibitCacheStats reports the exhibit renders asked for and those answered
// from the cache since the process started.
func ExhibitCacheStats() (calls, hits int64) {
	return exhibitCacheCalls.Load(), exhibitCacheHits.Load()
}

type exhibitRenderCache struct {
	mu    sync.Mutex
	items map[string]*list.Element
	order *list.List // front: most recent
	bytes int
}

type exhibitEntry struct {
	key  string
	out  *svggen.RenderOutput
	size int
}

func newExhibitRenderCache() *exhibitRenderCache {
	return &exhibitRenderCache{items: map[string]*list.Element{}, order: list.New()}
}

// exhibitKey names a request: its JSON form and the style fields the JSON form
// leaves out (TestExhibitKeyCoversEveryStyleField keeps that list whole).
func exhibitKey(req *svggen.RequestEnvelope, formats []string) (string, bool) {
	body, err := json.Marshal(req)
	if err != nil {
		return "", false
	}
	h := sha256.New()
	h.Write(body)
	s := req.Style
	fmt.Fprintf(h, "\n%s|%q|%v|%v|%v|%v|%v|%v|%v|%s", strings.Join(formats, ","), s.ViewingMode,
		s.PlacementWidthPt, s.PlacementHeightPt, s.MinReadablePt, s.DataPaletteFixed,
		s.DataPaletteSwapped, s.DataPaletteSwapDistance, s.ShowValuesSet, s.HighlightColor)
	return hex.EncodeToString(h.Sum(nil)), true
}

func cloneRenderOutput(o *svggen.RenderOutput) *svggen.RenderOutput {
	c := *o
	if o.RenderResult != nil {
		r := *o.RenderResult
		r.PNG = append([]byte(nil), o.PNG...)
		r.PDF = append([]byte(nil), o.PDF...)
		if o.SVG != nil {
			doc := *o.SVG
			doc.Content = append([]byte(nil), o.SVG.Content...)
			r.SVG = &doc
		}
		c.RenderResult = &r
	}
	c.Findings = append([]svggen.Finding{}, o.Findings...)
	return &c
}

func renderOutputSize(o *svggen.RenderOutput) int {
	n := 256
	if o.RenderResult != nil {
		n += len(o.PNG) + len(o.PDF)
		if o.SVG != nil {
			n += len(o.SVG.Content)
		}
	}
	return n
}

func (c *exhibitRenderCache) get(key string) *svggen.RenderOutput {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return nil
	}
	c.order.MoveToFront(el)
	e, ok := el.Value.(*exhibitEntry)
	if !ok {
		return nil
	}
	return cloneRenderOutput(e.out)
}

func (c *exhibitRenderCache) put(key string, out *svggen.RenderOutput) {
	size := renderOutputSize(out)
	if size > exhibitCacheMaxBytes/4 {
		return
	}
	stored := cloneRenderOutput(out)
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		if old, isEntry := el.Value.(*exhibitEntry); isEntry {
			c.bytes -= old.size
		}
		c.order.Remove(el)
		delete(c.items, key)
	}
	c.items[key] = c.order.PushFront(&exhibitEntry{key: key, out: stored, size: size})
	c.bytes += size
	for c.order.Len() > exhibitCacheEntries || c.bytes > exhibitCacheMaxBytes {
		last := c.order.Back()
		c.order.Remove(last)
		if e, isEntry := last.Value.(*exhibitEntry); isEntry {
			delete(c.items, e.key)
			c.bytes -= e.size
		}
	}
}

// renderExhibit is svggen.RenderMultiFormatWithFindings behind the exhibit
// cache. A failed render is never cached.
func renderExhibit(req *svggen.RequestEnvelope, formats ...string) (*svggen.RenderOutput, error) {
	cache := exhibitCache.Load()
	if cache == nil {
		return svggen.RenderMultiFormatWithFindings(req, formats...)
	}
	exhibitCacheCalls.Add(1)
	key, ok := exhibitKey(req, formats)
	if !ok {
		return svggen.RenderMultiFormatWithFindings(req, formats...)
	}
	if out := cache.get(key); out != nil {
		exhibitCacheHits.Add(1)
		return out, nil
	}
	out, err := svggen.RenderMultiFormatWithFindings(req, formats...)
	if err == nil && out != nil {
		cache.put(key, out)
	}
	return out, err
}
