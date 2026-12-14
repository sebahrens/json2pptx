package fontdirs

import (
	"reflect"
	"testing"
)

// go-slide-creator-26hrr: only the directories a deployment controls (env,
// config, data fonts) are pinned; OS directories and missing ones are not.
func TestPinnedKeepsDeploymentDirsOnly(t *testing.T) {
	got := Pinned([]Dir{
		{Path: "/env", Source: SourceEnv, Exists: true},
		{Path: "/cfg", Source: SourceConfig, Exists: true},
		{Path: "/gone", Source: SourceConfig, Exists: false},
		{Path: "/data", Source: SourceData, Exists: true},
		{Path: "/usr/share/fonts", Source: SourceSystem, Exists: true},
		{Path: "/home/u/.fonts", Source: SourceUser, Exists: true},
	})
	if want := []string{"/env", "/cfg", "/data"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Pinned = %v, want %v", got, want)
	}
}
