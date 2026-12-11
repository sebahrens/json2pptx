package patterns

import (
	"errors"
	"testing"
)

// The sentinel table is the single source of codes and sentinels: every row is
// reachable through ValidationError.Unwrap, rows are unique and non-empty.
func TestSentinelTableRowsAreUniqueAndWrapped(t *testing.T) {
	seen := map[string]bool{}
	for _, row := range sentinelTable {
		if row.code == "" || row.text == "" {
			t.Errorf("sentinel row %+v has an empty code or text", row)
		}
		if seen[row.code] {
			t.Errorf("duplicate sentinel code %s", row.code)
		}
		seen[row.code] = true
		want := codeSentinel[row.code]
		if want == nil {
			t.Errorf("%s: no sentinel built", row.code)
			continue
		}
		if !errors.Is(&ValidationError{Code: row.code}, want) {
			t.Errorf("%s: ValidationError does not wrap its sentinel", row.code)
		}
	}
	if !errors.Is(&ValidationError{Code: ErrCodeRequired}, ErrRequired) {
		t.Error("ErrRequired is not the sentinel for ErrCodeRequired")
	}
}
