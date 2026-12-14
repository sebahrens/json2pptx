package libreoffice

import (
	"strings"
	"testing"
)

func TestProfileURL(t *testing.T) {
	cases := []struct{ name, goos, in, want string }{
		{"windows drive with spaces", "windows", `C:\Users\Jane Doe\AppData\Local\lo`, "file:///C:/Users/Jane%20Doe/AppData/Local/lo"},
		{"windows drive forward slashes", "windows", `D:/tmp/lo`, "file:///D:/tmp/lo"},
		{"windows UNC share", "windows", `\\server\share\lo dir`, "file://server/share/lo%20dir"},
		{"windows trailing slash", "windows", `C:\lo\`, "file:///C:/lo"},
		{"windows reserved characters", "windows", `C:\a#b\c?d\100%`, "file:///C:/a%23b/c%3Fd/100%25"},
		{"unix plain", "linux", "/tmp/json2pptx-lo-1", "file:///tmp/json2pptx-lo-1"},
		{"unix spaces", "darwin", "/Users/Jane Doe/lo", "file:///Users/Jane%20Doe/lo"},
		{"unix reserved", "linux", "/tmp/a#b?c%d", "file:///tmp/a%23b%3Fc%25d"},
		{"unix trailing slash", "linux", "/tmp/lo/", "file:///tmp/lo"},
		{"unix root", "linux", "/", "file:///"},
	}
	for _, c := range cases {
		if got := profileURL(c.in, c.goos); got != c.want {
			t.Errorf("%s: profileURL(%q, %s) = %q, want %q", c.name, c.in, c.goos, got, c.want)
		}
	}
}

func TestProfileArgs(t *testing.T) {
	if got := ProfileArgs(""); got != nil {
		t.Errorf("empty dir should yield no argument, got %v", got)
	}
	got := ProfileArgs(t.TempDir())
	if len(got) != 1 || !strings.HasPrefix(got[0], "-env:UserInstallation=file://") {
		t.Errorf("ProfileArgs = %v, want one file:// argument", got)
	}
}
