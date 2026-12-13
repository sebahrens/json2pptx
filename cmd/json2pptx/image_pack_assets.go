package main

import (
	"errors"
	"fmt"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/imagepack"
	"github.com/sebahrens/json2pptx/internal/types"
)

// applyImageAsset resolves one image path field like applyLocalAssetPath and
// additionally lets a "<pack>:<name>" reference supply the manifest's focal
// point when the deck sets none. focal may be nil.
func applyImageAsset(dst *string, focal **types.ImageFocalPoint, baseDir string, slideIdx int, jsonPath string, allowList ...string) []diagnostics.Diagnostic {
	const assetKind = "image"
	if imagepack.IsRef(*dst) {
		return applyImagePackRef(dst, focal, diagnostics.CodeImagePath, assetKind, slideIdx, jsonPath)
	}
	return applyLocalAssetPath(dst, baseDir, diagnostics.CodeImagePath, assetKind, slideIdx, jsonPath, allowList...)
}

// applyImagePackRef resolves *dst ("<pack>:<name>") to the pack's image file.
// Unknown packs / names report code with a did_you_mean detail; the file then
// passes the same size caps as any local image.
func applyImagePackRef(dst *string, focal **types.ImageFocalPoint, code diagnostics.Code, assetKind string, slideIdx int, jsonPath string) []diagnostics.Diagnostic {
	raw := *dst
	res, err := imagepack.Resolve(raw, imagepack.Roots())
	if err != nil {
		details := map[string]any{
			"slide_index": slideIdx,
			"asset_kind":  assetKind,
			"input_value": raw,
			"remediation": "use <pack>:<name> from an installed image pack (json2pptx list-assets), or a file path",
		}
		var pe *imagepack.Error
		if errors.As(err, &pe) && len(pe.DidYouMean) > 0 {
			details["did_you_mean"] = pe.DidYouMean
		}
		return []diagnostics.Diagnostic{{
			Code:     code,
			Message:  fmt.Sprintf("%s %v", assetKind, err),
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details:  details,
		}}
	}
	*dst = res.Path
	if focal != nil && *focal == nil {
		*focal = res.FocalPoint
	}
	// A soft-cap warning keeps the resolved path; a hard cap refuses it.
	if d := checkAssetSize(res.Path, raw, assetKind, slideIdx, jsonPath); d != nil {
		if d.Severity == diagnostics.SeverityError {
			*dst = raw
		}
		return []diagnostics.Diagnostic{*d}
	}
	return nil
}
