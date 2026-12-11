package main

import (
	"testing"
	"time"

	"github.com/sebahrens/json2pptx/internal/template"
)

// testMCOption adjusts the mcpConfig that newTestMC builds.
type testMCOption func(t *testing.T, mc *mcpConfig)

// newTestMC builds the standard test mcpConfig: the shipped templates, a
// per-test output directory and a 24-hour template cache. Options add the
// optional stores or override one field, so a test names only what differs.
func newTestMC(t *testing.T, opts ...testMCOption) *mcpConfig {
	t.Helper()
	mc := &mcpConfig{
		templatesDir: "../../templates",
		outputDir:    t.TempDir(),
		cache:        template.NewMemoryCache(24 * time.Hour),
	}
	for _, opt := range opts {
		opt(t, mc)
	}
	return mc
}

// withDeckHandles attaches a live deck handle store.
func withDeckHandles() testMCOption {
	return func(_ *testing.T, mc *mcpConfig) { mc.deckHandles = newDeckHandleStore(deckHandleTTL) }
}

// withLoopSessions attaches a resumable loop session store.
func withLoopSessions() testMCOption {
	return func(_ *testing.T, mc *mcpConfig) { mc.loopSessions = newLoopSessionStore(loopSessionTTL) }
}

// withIdempotency attaches an idempotency cache.
func withIdempotency() testMCOption {
	return func(_ *testing.T, mc *mcpConfig) { mc.idempotency = newIdempotencyCache(idempotencyCacheTTL) }
}

// withTemplatesDir overrides the templates directory.
func withTemplatesDir(dir string) testMCOption {
	return func(_ *testing.T, mc *mcpConfig) { mc.templatesDir = dir }
}

// withOutputDir overrides the output directory.
func withOutputDir(dir string) testMCOption {
	return func(_ *testing.T, mc *mcpConfig) { mc.outputDir = dir }
}

// withCacheTTL replaces the template cache with one of the given TTL.
func withCacheTTL(ttl time.Duration) testMCOption {
	return func(_ *testing.T, mc *mcpConfig) { mc.cache = template.NewMemoryCache(ttl) }
}

// withoutCache leaves the template cache nil.
func withoutCache() testMCOption {
	return func(_ *testing.T, mc *mcpConfig) { mc.cache = nil }
}

// withBareConfig leaves only the templates directory set: no output
// directory and no cache.
func withBareConfig() testMCOption {
	return func(_ *testing.T, mc *mcpConfig) {
		mc.outputDir = ""
		mc.cache = nil
	}
}
