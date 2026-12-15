package generator

import (
	"archive/zip"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// openTemplateZip opens a template package. An ISO 29500 Strict package is
// converted to Transitional once, here, so every reader and the written deck
// see one vocabulary; a Transitional package is returned as opened
// (go-slide-creator-mmwxx). A package whose masters and layouts are drawn for
// a canvas much smaller than its slide size is rescaled to the slide the same
// way (go-slide-creator-mo1hc). The converted copy is a temporary file that is
// unlinked as soon as it is open, so nothing is left behind.
func openTemplateZip(path string) (*zip.ReadCloser, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	if pptx.IsStrictPackage(&zr.Reader) {
		data, err := pptx.TransitionalPackage(&zr.Reader)
		_ = zr.Close()
		if err != nil {
			return nil, err
		}
		return pptx.OpenPackageBytes(data)
	}
	data, _, err := pptx.RescaleCanvasPackage(&zr.Reader)
	if err != nil || data == nil {
		return zr, err
	}
	_ = zr.Close()
	return pptx.OpenPackageBytes(data)
}
