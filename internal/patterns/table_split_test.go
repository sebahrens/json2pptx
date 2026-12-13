package patterns

import "testing"

// go-slide-creator-ltphp: one split row for every finding about one table.
func TestTableSplitRow(t *testing.T) {
	tests := []struct {
		name                                     string
		dataRows, logicalRows, keptRows, ceiling int
		want                                     int
	}{
		{"25 rows split into 9, 9 and 7", 25, 26, 0, 10, 9},
		{"the frame's kept rows cap a page", 25, 26, 5, 10, 5},
		{"a frame that holds more than the ceiling is capped by the ceiling", 25, 26, 13, 10, 9},
		{"11 rows split in two", 11, 12, 0, 10, 6},
		{"wrapped rows halve the page", 20, 41, 0, 10, 4},
		{"one row", 1, 2, 0, 10, 1},
	}
	for _, tt := range tests {
		if got := TableSplitRow(tt.dataRows, tt.logicalRows, tt.keptRows, tt.ceiling); got != tt.want {
			t.Errorf("%s: TableSplitRow(%d,%d,%d,%d) = %d, want %d", tt.name, tt.dataRows, tt.logicalRows, tt.keptRows, tt.ceiling, got, tt.want)
		}
	}
}
