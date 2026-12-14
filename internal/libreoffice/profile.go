// Package libreoffice holds the pure helpers every LibreOffice caller shares.
package libreoffice

import (
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

// ProfileArgs returns the -env:UserInstallation argument that gives a headless
// LibreOffice run the private profile in dir, so concurrent runs do not share
// (and lock) the default profile. An empty dir yields no argument.
func ProfileArgs(dir string) []string {
	if dir == "" {
		return nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	return []string{"-env:UserInstallation=" + ProfileURL(abs)}
}

// ProfileURL renders an absolute directory as the file URI LibreOffice
// expects: file:///C:/Users/Jane%20Doe/lo for a drive path, file://server/share/x
// for a UNC share, file:///tmp/a%20b on Unix, with %, #, ? and spaces escaped.
func ProfileURL(abs string) string { return profileURL(abs, runtime.GOOS) }

func profileURL(abs, goos string) string {
	u := url.URL{Scheme: "file"}
	if goos != "windows" {
		u.Path = trimTrailingSlash(abs)
		return u.String()
	}
	p := strings.ReplaceAll(abs, `\`, "/")
	switch {
	case strings.HasPrefix(p, "//"): // \\server\share\dir
		host, rest, _ := strings.Cut(strings.TrimLeft(p, "/"), "/")
		u.Host = host
		u.Path = "/" + rest
	case len(p) >= 2 && p[1] == ':': // C:\dir
		u.Path = "/" + p
	default:
		u.Path = p
	}
	u.Path = trimTrailingSlash(u.Path)
	return u.String()
}

func trimTrailingSlash(p string) string {
	for len(p) > 1 && strings.HasSuffix(p, "/") {
		p = p[:len(p)-1]
	}
	return p
}
