package generator

import (
	"archive/zip"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// openTemplateZip opens a template package. A package that is ISO 29500 Strict
// or holds UTF-16 XML parts is converted to UTF-8 Transitional once, here, so
// every reader and the written deck see one form; any other package is returned
// as opened (go-slide-creator-mmwxx, go-slide-creator-y8zu0). A package whose masters and layouts are drawn for
// a canvas much smaller than its slide size is rescaled to the slide the same
// way (go-slide-creator-mo1hc). The converted copy is a temporary file that is
// unlinked as soon as it is open, so nothing is left behind.
func openTemplateZip(path string) (*zip.ReadCloser, error) {
	if err := utils.CheckNotCompoundFile(path); err != nil {
		return nil, err
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	if pptx.NeedsNormalizing(&zr.Reader) {
		data, err := pptx.NormalizePackage(&zr.Reader)
		_ = zr.Close()
		if err != nil {
			return nil, err
		}
		if zr, err = pptx.OpenPackageBytes(data); err != nil {
			return nil, err
		}
	}
	data, _, err := pptx.RescaleCanvasPackage(&zr.Reader)
	if err != nil || data == nil {
		return zr, err
	}
	_ = zr.Close()
	return pptx.OpenPackageBytes(data)
}
