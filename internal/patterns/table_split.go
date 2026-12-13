package patterns

// TableSplitRow is the rows-per-page a table is split at. It is the one answer
// shared by every finding that proposes splitting a table (density_exceeded,
// table_rows_truncated), so two findings about one table never name two
// different rows and applying either fix clears both (go-slide-creator-ltphp).
//
// dataRows is the number of body rows; logicalRows the table's logical row
// count including the header and wrapped lines (dataRows+1 when unwrapped);
// keptRows the rows the table's frame holds (0 = not known); maxLogicalRows
// the density ceiling, header included. A page repeats the header, so a page
// holds at most (maxLogicalRows-1) lines of body. The pages come out balanced:
// 25 rows under a ceiling of 10 split into 9, 9 and 7, not 10, 10 and 5.
func TableSplitRow(dataRows, logicalRows, keptRows, maxLogicalRows int) int {
	if dataRows <= 1 {
		return 1
	}
	lines := 1.0
	if logicalRows-1 > dataRows {
		lines = float64(logicalRows-1) / float64(dataRows)
	}
	per := int(float64(maxLogicalRows-1) / lines)
	if per < 1 {
		per = 1
	}
	if keptRows > 0 && keptRows < per {
		per = keptRows
	}
	if per >= dataRows {
		per = (dataRows + 1) / 2
	}
	pages := (dataRows + per - 1) / per
	return (dataRows + pages - 1) / pages
}
