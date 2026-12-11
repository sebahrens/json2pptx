package utils

import (
	"testing"
)

func TestEMUsPerPixel(t *testing.T) {
	// Verify the constant is correct: 914400 EMUs/inch ÷ 96 pixels/inch = 9525 EMUs/pixel
	expected := int64(914400 / 96)
	if EMUsPerPixel != expected {
		t.Errorf("EMUsPerPixel = %d, want %d", EMUsPerPixel, expected)
	}
}
