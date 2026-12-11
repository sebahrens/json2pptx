package utils

import (
	"archive/zip"
	"fmt"
)

// ReadFileFromZip reads a file by name from a ZIP reader. A test helper;
// production code reads through ZipIndex / ReadZipEntryLimited.
func ReadFileFromZip(r *zip.Reader, name string) ([]byte, error) {
	for _, f := range r.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer func() { _ = rc.Close() }()
			return readLimited(rc, name)
		}
	}
	return nil, fmt.Errorf("file not found in ZIP: %s", name)
}
