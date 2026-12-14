package utils

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// CreateTempBeside creates a new hidden temporary file in dir for an atomic
// write-then-rename of the file named base. Unlike os.CreateTemp it is created
// with mode 0o666 (before the umask), so a renamed result is as readable as a
// file written with os.Create. When dest already exists its permission bits
// are copied, so replacing a file keeps its mode. The pattern is
// ".<base>.<random>.tmp".
func CreateTempBeside(dir, base, dest string) (*os.File, error) {
	for range 100 {
		var b [6]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		name := filepath.Join(dir, "."+base+"."+hex.EncodeToString(b[:])+".tmp")
		f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666) //nolint:gosec // 0o666 before the umask is the point: the renamed file is as readable as one from os.Create
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if dest != "" {
			if st, err := os.Stat(dest); err == nil && st.Mode().IsRegular() {
				_ = f.Chmod(st.Mode().Perm()) // best effort; unsupported on some platforms
			}
		}
		return f, nil
	}
	return nil, fmt.Errorf("cannot create a temporary file beside %s", dest)
}
