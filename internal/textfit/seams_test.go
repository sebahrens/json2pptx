package textfit

// NeedsAutofit returns true if any scaling is needed. A test helper.
func (r FitResult) NeedsAutofit() bool {
	return r.FontScale > 0 || r.LnSpcReduction > 0
}

// size reports the number of memoised entries. A test helper.
func (c *boundedMemo[K, V]) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}
