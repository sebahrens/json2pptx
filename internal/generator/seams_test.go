package generator

// IsNativeAvailable returns true as native SVG embedding requires no external tools. A test helper.
func (c *SVGConverter) IsNativeAvailable() bool { return true }

// IsResvgAvailable checks if resvg is available. A test helper.
func (c *SVGConverter) IsResvgAvailable() bool {
	c.findTools()
	return c.resvgPath != ""
}

// IsRsvgConvertAvailable checks if rsvg-convert is available. A test helper.
func (c *SVGConverter) IsRsvgConvertAvailable() bool {
	c.findTools()
	return c.rsvgConvertPath != ""
}

// IsEMFAvailable checks if EMF conversion is available (inkscape). A test helper.
func (c *SVGConverter) IsEMFAvailable() bool {
	c.findTools()
	return c.inkscapePath != ""
}

// DefaultSVGConverter returns the package-level SVG converter. A test helper.
func DefaultSVGConverter() *SVGConverter {
	defaultSVGConverterMu.RLock()
	defer defaultSVGConverterMu.RUnlock()
	return defaultSVGConverter
}

// IsRunning returns whether the cleanup daemon is currently running. A test helper.
func (c *TempFileCleaner) IsRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}
