package patterns

import (
	"math"
	"strconv"
	"strings"
)

// currencySymbols are rendered BEFORE the number ("$210m", not "210$m").
const currencySymbols = "$€£¥₹₩₽₺₪₫฿₦₱"

// thinSpace separates a number from an alphabetic unit ("1,240.5 EUR M").
// U+2009 is narrower than a word space, which is the typographic convention
// for a value + unit pair and keeps the label compact inside a bar.
const thinSpace = " "

// FormatMagnitudeLabel renders a numeric value with an optional unit for use as
// a chart / bar value label. It is the single formatter shared by the
// value-bearing patterns so they cannot drift apart (go-slide-creator-d6zo,
// which is the same defect go-slide-creator-8u9k fixed for waterfall-bridge):
//
//   - thousands separators: 1240.5 -> "1,240.5"
//   - one decimal by default: 96.44 -> "96.4";  12.0 -> "12". More decimals
//     (up to labelMaxDecimals) are used only when one decimal would print a
//     nonzero value as 0 ("+$0.04", not "+$0"); see LabelDecimals for the
//     chart-level variant that also keeps distinct values distinct.
//   - currency units lead:  ("210", "$m")     -> "$210m"
//   - other units follow, separated by a thin space: ("1240.5", "EUR M") ->
//     "1,240.5 EUR M". A single-character symbolic unit such as "%" is
//     appended tight ("96.4%") since that is the convention.
//
// When signed is true the label carries an explicit "+" / "−" so a delta's
// direction is unambiguous.
func FormatMagnitudeLabel(v float64, unit string, signed bool) string {
	return FormatMagnitudeLabelDecimals(v, unit, signed, LabelDecimals([]float64{v}))
}

// FormatMagnitudeLabelDecimals is FormatMagnitudeLabel with an explicit
// maximum number of decimals (trailing zeros are dropped). Callers labelling a
// whole series pass LabelDecimals(series) so every label shares one precision.
func FormatMagnitudeLabelDecimals(v float64, unit string, signed bool, decimals int) string {
	abs := math.Abs(v)
	body := groupThousands(roundToDecimals(abs, decimals))

	prefix, suffix := splitUnit(unit)
	body = prefix + body + suffix

	switch {
	case signed && v < 0:
		return "−" + body
	case signed && v > 0:
		return "+" + body
	default:
		return body
	}
}

// exactLabelDecimals returns the fewest decimals (0..labelMaxDecimals) at
// which every value prints exactly, so a label never states a rounded figure
// (0.25 is "0.25", not "0.2"). Values needing more than labelMaxDecimals are
// cut at the cap.
func exactLabelDecimals(values []float64) int {
	for d := 0; d < labelMaxDecimals; d++ {
		p := math.Pow(10, float64(d))
		exact := true
		for _, v := range values {
			if math.Abs(math.Round(v*p)/p-v) > 1e-9*math.Max(1, math.Abs(v)) {
				exact = false
				break
			}
		}
		if exact {
			return d
		}
	}
	return labelMaxDecimals
}

// labelMaxDecimals caps how far LabelDecimals extends the precision.
const labelMaxDecimals = 4

// LabelDecimals returns the number of decimals a series of value labels needs:
// one by default, raised (up to labelMaxDecimals) until no nonzero value
// rounds to 0 and no two distinct magnitudes round to the same label — a
// bridge of 1.97 → 2.03 with ±0.0x deltas printed "$2 … +$0 … $2" at one
// decimal (go-slide-creator-csclk.88).
func LabelDecimals(values []float64) int {
	for d := 1; d < labelMaxDecimals; d++ {
		if labelDecimalsOK(values, d) {
			return d
		}
	}
	return labelMaxDecimals
}

func labelDecimalsOK(values []float64, d int) bool {
	seen := make(map[string]float64, len(values))
	for _, v := range values {
		abs := math.Abs(v)
		key := roundToDecimals(abs, d)
		if abs != 0 && key == "0" {
			return false
		}
		if prev, ok := seen[key]; ok && prev != abs {
			return false
		}
		seen[key] = abs
	}
	return true
}

// roundToDecimals renders a non-negative value with at most d decimal places,
// dropping trailing zeros (and the point when the value is integral).
func roundToDecimals(abs float64, d int) string {
	p := math.Pow(10, float64(d))
	out := strconv.FormatFloat(math.Round(abs*p)/p, 'f', d, 64)
	if strings.IndexByte(out, '.') >= 0 {
		out = strings.TrimRight(strings.TrimRight(out, "0"), ".")
	}
	return out
}

// groupThousands inserts thousands separators into the integer part of an
// already-formatted decimal string.
func groupThousands(s string) string {
	intPart, frac := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart, frac = s[:dot], s[dot:]
	}
	if len(intPart) <= 3 {
		return intPart + frac
	}

	var b strings.Builder
	lead := len(intPart) % 3
	if lead > 0 {
		b.WriteString(intPart[:lead])
	}
	for i := lead; i < len(intPart); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(intPart[i : i+3])
	}
	return b.String() + frac
}

// splitUnit splits a unit into the part rendered before the number (a currency
// symbol, optionally preceded by a short country code: "$", "US$", "€") and the
// part rendered after it. A suffix made of letters is separated from the number
// by a thin space; a symbolic suffix such as "%" is kept tight.
func splitUnit(unit string) (prefix, suffix string) {
	unit = strings.TrimSpace(unit)
	if unit == "" {
		return "", ""
	}

	runes := []rune(unit)
	for i, r := range runes {
		if !strings.ContainsRune(currencySymbols, r) {
			continue
		}
		// Allow a short country code before the symbol (US$, A$, HK$).
		lead := string(runes[:i])
		if len(lead) <= 2 && strings.ToUpper(lead) == lead && !strings.ContainsAny(lead, "0123456789 ") {
			return string(runes[:i+1]), strings.TrimSpace(string(runes[i+1:]))
		}
		break
	}

	if unitNeedsSpace(unit) {
		return "", thinSpace + unit
	}
	return "", unit
}

// unitNeedsSpace reports whether a suffix unit reads as a word (or words) and
// therefore needs separating from the number.
//
// Tight: symbols ("%", "x") and the short magnitude suffixes that are
// conventionally set against the number ("12bn", "7m", "70kg").
// Separated: multi-word units ("EUR M") and words of three or more letters
// ("pts", "USD").
func unitNeedsSpace(unit string) bool {
	hasLetter := false
	for _, r := range unit {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			hasLetter = true
		case r == ' ':
			return true // multi-word unit, e.g. "EUR M"
		case r == '.':
			// part of an abbreviation ("pts.")
		default:
			return false // contains a symbol: tight suffix ("%", "°C")
		}
	}
	return hasLetter && len([]rune(unit)) >= 3
}

// FormatUnitLabel attaches a unit to an ALREADY-FORMATTED value string, using
// the same placement rules as FormatMagnitudeLabel: a currency symbol leads the
// number, a word unit follows it after a thin space, and a symbolic or short
// magnitude suffix is kept tight.
//
// It exists for callers whose value is authored as a display string rather than
// a number (KPI cards, stat tiles), where re-parsing it would risk changing the
// author's chosen precision. An empty unit returns the value unchanged.
func FormatUnitLabel(value, unit string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.TrimSpace(unit) == "" {
		return value
	}
	prefix, suffix := splitUnit(unit)
	return prefix + value + suffix
}
