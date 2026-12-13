package generator

import (
	"archive/zip"
	"os"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// openTemplateZip opens a template package. An ISO 29500 Strict package is
// converted to Transitional once, here, so every reader and the written deck
// see one vocabulary; a Transitional package is returned as opened
// (go-slide-creator-mmwxx). The converted copy is a temporary file that is
// unlinked as soon as it is open, so nothing is left behind.
func openTemplateZip(path string) (*zip.ReadCloser, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	if !pptx.IsStrictPackage(&zr.Reader) {
		return zr, nil
	}
	data, err := pptx.TransitionalPackage(&zr.Reader)
	_ = zr.Close()
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp("", "json2pptx-transitional-*.pptx")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return nil, werr
	}
	return zip.OpenReader(tmp.Name())
}
