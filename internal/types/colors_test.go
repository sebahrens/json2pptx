package types

import "testing"

func TestThemeColorHex(t *testing.T) {
	colors := []ThemeColor{
		{Name: "dk1", RGB: "#111111"}, {Name: "lt1", RGB: "FFFFFF"},
		{Name: "dk2", RGB: "#222222"}, {Name: "lt2", RGB: "#EEEEEE"},
		{Name: "accent1", RGB: "#fd5108"},
	}
	dark := map[string]string{"bg1": "dk1", "tx1": "lt1", "bg2": "dk2", "tx2": "lt2"}
	tests := []struct {
		name   string
		clrMap map[string]string
		want   string
		ok     bool
	}{
		{"tx1", nil, "#111111", true},
		{"bg1", nil, "#FFFFFF", true}, // bare RGB gets '#'
		{"bg2", nil, "#EEEEEE", true},
		{"accent1", nil, "#fd5108", true}, // case is kept
		{"dk1", nil, "#111111", true},
		{"accent2", nil, "", false}, // not in the theme
		{"nope", nil, "", false},
		{"tx1", dark, "#FFFFFF", true},
		{"bg1", dark, "#111111", true},
		{"tx2", dark, "#EEEEEE", true},
		{"dk1", dark, "#111111", true}, // a physical slot is never remapped
		{"accent1", dark, "#fd5108", true},
	}
	for _, tt := range tests {
		got, ok := ThemeColorHex(tt.name, colors, tt.clrMap)
		if got != tt.want || ok != tt.ok {
			t.Errorf("ThemeColorHex(%q, map=%v) = %q,%v want %q,%v", tt.name, tt.clrMap != nil, got, ok, tt.want, tt.ok)
		}
	}
}

func TestHexPredicates(t *testing.T) {
	tests := []struct {
		in                    string
		hex6, hexColor, hexRG bool
		norm                  string
	}{
		{"FF0000", true, true, true, "#FF0000"},
		{"ff00aa", true, true, true, "#FF00AA"},
		{"#ff00aa", false, true, true, "#FF00AA"},
		{"#fff", false, true, false, ""},
		{"fff", false, true, false, ""},
		{"GG0000", false, false, false, ""},
		{"#GG0000", false, false, false, ""},
		{"FF00", false, false, false, ""},
		{"", false, false, false, ""},
	}
	for _, tt := range tests {
		if got := IsHex6(tt.in); got != tt.hex6 {
			t.Errorf("IsHex6(%q) = %v", tt.in, got)
		}
		if got := IsHexColor(tt.in); got != tt.hexColor {
			t.Errorf("IsHexColor(%q) = %v", tt.in, got)
		}
		if got := IsHexRGB(tt.in); got != tt.hexRG {
			t.Errorf("IsHexRGB(%q) = %v", tt.in, got)
		}
		if got := NormalizeHex(tt.in); got != tt.norm {
			t.Errorf("NormalizeHex(%q) = %q want %q", tt.in, got, tt.norm)
		}
	}
}
