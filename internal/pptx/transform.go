package pptx

import (
	"bytes"
	"fmt"
)

// WriteTransform writes an a:xfrm element with position, size, and optional
// rotation/flip attributes into buf.
// Rotation is specified in 60,000ths of a degree (e.g., 5400000 = 90°).
func WriteTransform(buf *bytes.Buffer, bounds RectEmu, rotation int64, flipH, flipV bool) {
	buf.WriteString(`<a:xfrm`)
	if rotation != 0 {
		fmt.Fprintf(buf, ` rot="%d"`, rotation)
	}
	if flipH {
		buf.WriteString(` flipH="1"`)
	}
	if flipV {
		buf.WriteString(` flipV="1"`)
	}
	buf.WriteString(`>`)
	fmt.Fprintf(buf, `<a:off x="%d" y="%d"/>`, bounds.X, bounds.Y)
	fmt.Fprintf(buf, `<a:ext cx="%d" cy="%d"/>`, bounds.CX, bounds.CY)
	buf.WriteString(`</a:xfrm>`)
}
