package generator

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

func TestCheckSVGCompatibility_PowerPoint2016(t *testing.T) {
	t.Parallel()

	pptxData := testutil.MinimalPPTX(t, testutil.MinimalPPTXOptions{Application: "Microsoft Macintosh PowerPoint", AppVersion: "16.0000"})

	reader, err := zip.NewReader(bytes.NewReader(pptxData), int64(len(pptxData)))
	if err != nil {
		t.Fatalf("failed to open zip: %v", err)
	}

	checker, err := CheckSVGCompatibilityFromReader(reader)
	if err != nil {
		t.Fatalf("CheckSVGCompatibilityFromReader failed: %v", err)
	}

	if !checker.IsNativeSupported {
		t.Error("expected IsNativeSupported=true for PowerPoint 16.0")
	}
	if checker.MajorVersion != 16 {
		t.Errorf("expected MajorVersion=16, got %d", checker.MajorVersion)
	}
	if checker.AppVersion != "16.0000" {
		t.Errorf("expected AppVersion='16.0000', got %q", checker.AppVersion)
	}
}

func TestCheckSVGCompatibility_PowerPoint2013(t *testing.T) {
	t.Parallel()

	pptxData := testutil.MinimalPPTX(t, testutil.MinimalPPTXOptions{Application: "Microsoft PowerPoint", AppVersion: "15.0000"})

	reader, err := zip.NewReader(bytes.NewReader(pptxData), int64(len(pptxData)))
	if err != nil {
		t.Fatalf("failed to open zip: %v", err)
	}

	checker, err := CheckSVGCompatibilityFromReader(reader)
	if err != nil {
		t.Fatalf("CheckSVGCompatibilityFromReader failed: %v", err)
	}

	if checker.IsNativeSupported {
		t.Error("expected IsNativeSupported=false for PowerPoint 15.0")
	}
	if checker.MajorVersion != 15 {
		t.Errorf("expected MajorVersion=15, got %d", checker.MajorVersion)
	}
}

func TestCheckSVGCompatibility_NoAppXML(t *testing.T) {
	t.Parallel()

	pptxData := testutil.MinimalPPTX(t, testutil.MinimalPPTXOptions{})

	reader, err := zip.NewReader(bytes.NewReader(pptxData), int64(len(pptxData)))
	if err != nil {
		t.Fatalf("failed to open zip: %v", err)
	}

	checker, err := CheckSVGCompatibilityFromReader(reader)
	if err != nil {
		t.Fatalf("CheckSVGCompatibilityFromReader failed: %v", err)
	}

	// Unknown version - should assume compatible but with warning
	if checker.MajorVersion != 0 {
		t.Errorf("expected MajorVersion=0 (unknown), got %d", checker.MajorVersion)
	}
	if !checker.IsNativeSupported {
		t.Error("expected IsNativeSupported=true when unknown (optimistic)")
	}
}

func TestGenerateWarning_NativeStrategyUnknownVersion(t *testing.T) {
	t.Parallel()

	checker := &SVGCompatibilityChecker{
		MajorVersion:         0,
		IsNativeSupported:    true,
		CompatibilityMessage: "unknown",
	}

	warning := checker.GenerateWarning(SVGStrategyNative)
	if warning == "" {
		t.Error("expected warning for unknown version with native strategy")
	}
	if !strings.Contains(warning, "unknown") {
		t.Errorf("warning should mention unknown compatibility: %s", warning)
	}
}

func TestGenerateWarning_NativeStrategySupported(t *testing.T) {
	t.Parallel()

	checker := &SVGCompatibilityChecker{
		MajorVersion:         16,
		IsNativeSupported:    true,
		CompatibilityMessage: "supported",
	}

	warning := checker.GenerateWarning(SVGStrategyNative)
	if warning != "" {
		t.Errorf("expected no warning for supported version, got: %s", warning)
	}
}

func TestGenerateWarning_PNGStrategy(t *testing.T) {
	t.Parallel()

	checker := &SVGCompatibilityChecker{
		MajorVersion:         15,
		IsNativeSupported:    false,
		CompatibilityMessage: "not supported",
	}

	warning := checker.GenerateWarning(SVGStrategyPNG)
	if warning != "" {
		t.Errorf("expected no warning for PNG strategy, got: %s", warning)
	}
}

func TestShouldFallback_FallbackMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		majorVersion int
		isSupported  bool
		compatMode   SVGNativeCompatibility
		wantFallback bool
	}{
		{
			name:         "fallback mode, unknown version",
			majorVersion: 0,
			isSupported:  true,
			compatMode:   SVGCompatFallback,
			wantFallback: true,
		},
		{
			name:         "fallback mode, unsupported version",
			majorVersion: 15,
			isSupported:  false,
			compatMode:   SVGCompatFallback,
			wantFallback: true,
		},
		{
			name:         "fallback mode, supported version",
			majorVersion: 16,
			isSupported:  true,
			compatMode:   SVGCompatFallback,
			wantFallback: false,
		},
		{
			name:         "warn mode, unknown version",
			majorVersion: 0,
			isSupported:  true,
			compatMode:   SVGCompatWarn,
			wantFallback: false,
		},
		{
			name:         "ignore mode, unsupported version",
			majorVersion: 15,
			isSupported:  false,
			compatMode:   SVGCompatIgnore,
			wantFallback: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checker := &SVGCompatibilityChecker{
				MajorVersion:      tt.majorVersion,
				IsNativeSupported: tt.isSupported,
			}

			got := checker.ShouldFallback(SVGStrategyNative, tt.compatMode)
			if got != tt.wantFallback {
				t.Errorf("ShouldFallback() = %v, want %v", got, tt.wantFallback)
			}
		})
	}
}

func TestCheckStrict_StrictMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		majorVersion int
		isSupported  bool
		wantErr      bool
	}{
		{
			name:         "strict mode, unknown version",
			majorVersion: 0,
			isSupported:  true,
			wantErr:      true,
		},
		{
			name:         "strict mode, unsupported version",
			majorVersion: 15,
			isSupported:  false,
			wantErr:      true,
		},
		{
			name:         "strict mode, supported version",
			majorVersion: 16,
			isSupported:  true,
			wantErr:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checker := &SVGCompatibilityChecker{
				MajorVersion:      tt.majorVersion,
				IsNativeSupported: tt.isSupported,
				AppVersion:        "test",
			}

			err := checker.CheckStrict(SVGStrategyNative, SVGCompatStrict)
			if (err != nil) != tt.wantErr {
				t.Errorf("CheckStrict() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckStrict_WarnMode(t *testing.T) {
	t.Parallel()

	checker := &SVGCompatibilityChecker{
		MajorVersion:      0,
		IsNativeSupported: true,
	}

	// Warn mode should never return error
	err := checker.CheckStrict(SVGStrategyNative, SVGCompatWarn)
	if err != nil {
		t.Errorf("CheckStrict with warn mode should not error, got: %v", err)
	}
}
