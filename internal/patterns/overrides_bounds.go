package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Numeric override bounds (go-slide-creator-kyxuz).
//
// Every typed pattern states its numeric overrides (font sizes, index and
// percentage knobs) once in the JSON Schema agents read. Validate used to
// ignore those bounds, so a 500pt body_size or a 1pt header_size was accepted
// and rendered as an overflowing or unreadable slide. withOverrideBounds makes
// the schema the enforced contract: each typed pattern's Validate wraps its own
// checks with it, so schema and Validate cannot drift on a top-level overrides
// bound again (TestSchemaLimitsMatchValidate pins this).
//
// An override left at its zero value is "unset" and always passes; nested or
// cross-field bounds stay with the pattern's own Validate.

type overrideBound struct {
	min, max *float64
}

var overrideBoundsCache sync.Map // pattern name -> map[string]overrideBound

// overrideBoundsOf returns the top-level numeric overrides bounds p's schema
// declares, keyed by override name.
func overrideBoundsOf(p Pattern) map[string]overrideBound {
	if cached, ok := overrideBoundsCache.Load(p.Name()); ok {
		return cached.(map[string]overrideBound) //nolint:errcheck // stored below as this type
	}
	out := map[string]overrideBound{}
	if s := p.Schema(); s != nil {
		if ovr := s.raw.Properties["overrides"]; ovr != nil {
			for key, prop := range ovr.raw.Properties {
				if prop == nil || (prop.raw.Minimum == nil && prop.raw.Maximum == nil) {
					continue
				}
				if prop.raw.Type != TypeNumber && prop.raw.Type != TypeInteger {
					continue
				}
				out[key] = overrideBound{min: prop.raw.Minimum, max: prop.raw.Maximum}
			}
		}
	}
	overrideBoundsCache.Store(p.Name(), out)
	return out
}

// overrideBoundErrors reports each top-level numeric override outside the
// bounds p's schema declares for it. Errors come back sorted by key.
func overrideBoundErrors(p Pattern, overrides any) []error {
	bounds := overrideBoundsOf(p)
	if len(bounds) == 0 || overrides == nil {
		return nil
	}
	raw, err := json.Marshal(overrides)
	if err != nil {
		return nil
	}
	var set map[string]any
	if json.Unmarshal(raw, &set) != nil {
		return nil
	}
	keys := make([]string, 0, len(bounds))
	for k := range bounds {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var errs []error
	for _, key := range keys {
		val, ok := set[key].(float64)
		if !ok || val == 0 {
			continue // absent / unset
		}
		b := bounds[key]
		lo, hi := "", ""
		bad := false
		if b.min != nil {
			lo = fmt.Sprintf("%g", *b.min)
			bad = bad || val < *b.min
		}
		if b.max != nil {
			hi = fmt.Sprintf("%g", *b.max)
			bad = bad || val > *b.max
		}
		if !bad {
			continue
		}
		path := "overrides." + key
		var rng string
		var fix *FixSuggestion
		switch {
		case b.min != nil && b.max != nil:
			rng = fmt.Sprintf("must be %s–%s", lo, hi)
			fix = ReplaceValueFix(path, int(*b.min), int(*b.max))
		case b.min != nil:
			rng = "must be at least " + lo
			fix = ReplaceValueFix(path, int(*b.min), int(*b.min))
		default:
			rng = "must be at most " + hi
			fix = ReplaceValueFix(path, int(*b.max), int(*b.max))
		}
		errs = append(errs, &ValidationError{
			Pattern: p.Name(),
			Path:    path,
			Code:    ErrCodeOutOfRange,
			Message: fmt.Sprintf("%s: %s %s, got %g", p.Name(), path, rng, val),
			Fix:     fix,
		})
	}
	return errs
}

// withOverrideBounds joins base (a pattern's own Validate result) with the
// schema override-bound errors for overrides, flattened into one
// errors.Join so per-field findings stay individually addressable. A path the
// pattern already reported is not reported twice.
func withOverrideBounds(p Pattern, overrides any, base error) error {
	extra := overrideBoundErrors(p, overrides)
	if len(extra) == 0 {
		return base
	}
	var errs []error
	seen := map[string]bool{}
	if base != nil {
		if j, ok := base.(interface{ Unwrap() []error }); ok {
			errs = append(errs, j.Unwrap()...)
		} else {
			errs = append(errs, base)
		}
		for _, e := range errs {
			var ve *ValidationError
			if errors.As(e, &ve) {
				seen[strings.TrimPrefix(ve.Path, "overrides.")] = true
			}
		}
	}
	for _, e := range extra {
		var ve *ValidationError
		if errors.As(e, &ve) && seen[strings.TrimPrefix(ve.Path, "overrides.")] {
			continue
		}
		errs = append(errs, e)
	}
	return errors.Join(errs...)
}
