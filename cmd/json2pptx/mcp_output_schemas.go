// mcp_output_schemas.go defines JSON Schema output schemas for every MCP tool.
// These allow MCP clients to validate tool responses deterministically
// without prose-parsing the description field.
package main

import "encoding/json"

// Each schema variable is a json.RawMessage containing a valid JSON Schema
// that describes the tool's success response shape.

// --- generate_presentation ---
var outputSchemaGenerate = json.RawMessage(`{
  "type": "object",
  "properties": {
    "success":           {"type": "boolean", "description": "Compatibility alias of ok."},
    "ok":                {"type": "boolean"},
    "pptx_path":         {"type": "string", "description": "Canonical path, also available as output_path during the compatibility cycle."},
    "quality_summary":   {"$ref": "#/$defs/quality_score"},
    "diagnostics":       {"type": "array", "items": {"$ref": "#/$defs/fit_finding"}},
    "deck_id":           {"type": "string", "description": "Per-process raw presentation handle for revision calls; expires after one hour."},
    "output_path":       {"type": "string"},
    "slide_count":       {"type": "integer"},
    "duration_ms":       {"type": "integer"},
    "warnings":          {"type": "array", "items": {"type": "string"}},
    "quality":           {"$ref": "#/$defs/quality_score"},
    "validation_errors": {"type": "array", "items": {"$ref": "#/$defs/validation_error"}},
    "fit_findings":      {"type": "array", "items": {"$ref": "#/$defs/fit_finding"}},
    "idempotent_replay": {"type": "boolean", "description": "True when this response was served from the idempotency cache (the caller passed an idempotency_key that matched a prior successful call)."},
    "content_hash":      {"type": "string", "description": "SHA-256 of the written file; pass it as submit_visual_review pptx_revision."},
    "deterministic_ready": {"type": "boolean", "description": "No refuse-class finding, the quality gate passed, and output validation ran clean. success only means the file was written."},
    "publishable":       {"type": "boolean", "description": "deterministic_ready AND an approved all-slide submit_visual_review of this exact file. False on a fresh render."},
    "blocking_reasons":  {"type": "array", "items": {"type": "string"}, "description": "Every reason publishable is false, including the missing visual verdict."},
    "deterministic_blocking_reasons": {"type": "array", "items": {"type": "string"}, "description": "Each blocking diagnostic as \"CODE at path\" (JSON Pointer), led by \"exemplar_content\" when the deck still carries the product's own placeholder copy; excludes the visual verdict."},
    "next_tool_call":    {"type": "object", "properties": {"tool": {"type": "string"}, "args_template": {"type": "object"}}, "required": ["tool", "args_template"], "description": "The first blocking finding's fix when not deterministic_ready, else render_deck_thumbnails for this file."},
    "review_contract":   {"type": "string", "description": "The submit_visual_review argument shape, present when the render is deterministically ready."},
    "output_validation_findings": {
      "type": "array",
      "items": ` + outputValidationFindingSchema + `
    }
  },
  "required": ["success", "ok", "diagnostics"],
  "$defs": {
    "quality_score": ` + qualityScoreSchema + `,
    "validation_error": {
      "type": "object",
      "properties": {
        "path":    {"type": "string"},
        "code":    {"type": "string"},
        "message": {"type": "string"}
      }
    },
    "fit_finding": {
      "type": "object",
      "properties": {
        "code":        {"type": "string"},
        "slide_index": {"type": "integer", "description": "Absent on deck-level findings (e.g. DECK_MONOTONY)."},
        "path":        {"type": "string", "description": "JSON Pointer into the deck that was sent; it resolves there, or names a field to add."},
        "slide_number": {"type": "integer", "description": "1-based number of the rendered slide; a tool's slide_index is this minus one."},
        "debug":       {"type": "object", "description": "debug.locator: the engine's own path when it differs from path."},
        "message":     {"type": "string"},
        "action":      {"type": "string"},
        "severity":    {"type": "string", "enum": ["error", "warning", "info"], "description": "Derived from action (refuse=error, shrink_or_split=warning, everything else=info). Always present, and the same value the findings envelope reports for this finding."},
        "fix":         {"type": "object"},
        "next_tool_call": ` + nextToolCallSchema + `
      },
      "required": ["code", "message", "action", "severity"]
    }
  }
}`)

// --- validate_input ---
// The diagnostic-bearing fields (warnings/errors/validation_warnings/
// diagnostics/fit_findings) are collapsed into the single findings envelope.
var outputSchemaValidate = json.RawMessage(`{
  "type": "object",
  "allOf": [` + findingEnvelopeSchema + `],
  "properties": {
    "valid":               {"type": "boolean"},
    "slide_count":         {"type": "integer"},
    "chart_count":         {"type": "integer"},
    "diagram_count":       {"type": "integer"},
    "table_count":         {"type": "integer"},
    "shape_count":         {"type": "integer"},
    "slides":              {"type": "array", "items": {"type": "object"}},
    "legacy_findings":     ` + findingEnvelopeSchema + `,
    "response_fingerprint": {"type": "string", "description": "Lowercase sha256 hex (64 chars) over the canonical JSON of this response (with the field zeroed). Use as cache key / drift detector."}
  },
  "required": ["valid", "findings"]
}`)

// --- list_templates ---
var outputSchemaListTemplates = json.RawMessage(`{
  "type": "object",
  "properties": {
    "tool":            {"type": "object", "properties": {"name": {"type": "string"}, "version": {"type": "string"}}},
    "templates":       {"type": "array", "items": {"type": "object", "properties": {
      "canonical_layout_availability": {"type": "object", "description": "Template-specific canonical aliases in every projection; unavailable names must not be pinned as layout_id.", "properties": {
        "available": {"type": "array", "items": {"type": "string"}},
        "unavailable": {"type": "array", "items": {"type": "string"}}
      }, "required": ["available", "unavailable"]},
      "layout_index": {"type": "array", "description": "fields=index: one row per layout {id, name, tags, canonical_type, placeholders as id:type:idx strings}.", "items": {"type": "object"}},
      "previews": {"type": "object", "description": "Layout-preview outcome: generated count, failed[{layout_id, reason}] for layouts that could not render, error when none did.", "properties": {"generated": {"type": "integer"}, "failed": {"type": "array", "items": {"type": "object", "properties": {"layout_id": {"type": "string"}, "reason": {"type": "string"}}}}, "error": {"type": "string"}}},
      "canonical_layout_ids": {"type": "object", "description": "Available canonical alias to concrete layout ID in every projection, including compact."},
      "corner_style": {"type": "string", "enum": ["sharp", "rounded"], "description": "How the template draws boxes, read from its own shapes; generated cards and panels follow it."},
      "corner_radius_pt": {"type": "number", "description": "Corner radius of generated boxes on a rounded template."},
      "body_font_size_pt": {"type": "number", "description": "Nominal generated body size on the canonical content layout at five paragraphs, before content-specific autofit."},
      "template_body_font_size_pt": {"type": "number", "description": "Original template body size on the canonical content layout before density normalization."},
      "grid": {"type": "object", "description": "Template grid system (go-slide-creator-5ms8c): margin_pct, columns, gutter_pt and title_gap_pt from the template metadata grid block, else engine defaults (declared lists the authored keys), plus the content_frame lines (pt) grid_violation checks rendered content against.", "properties": {
        "margin_pct": {"type": "number"}, "columns": {"type": "integer"}, "gutter_pt": {"type": "number"}, "title_gap_pt": {"type": "number"},
        "declared": {"type": "array", "items": {"type": "string"}},
        "content_frame": {"type": "object", "properties": {"title_bottom_pt": {"type": "number"}, "content_top_pt": {"type": "number"}, "left_pt": {"type": "number"}, "right_pt": {"type": "number"}}}
      }}
    }}},
    "supported_types": {"type": "object", "description": "Omitted from the default compact projection."},
    "input_formats":   {"type": "array", "items": {"type": "string"}},
    "output_formats":  {"type": "array", "items": {"type": "string"}},
    "total_count":     {"type": "integer", "description": "Total number of templates discovered (after filter), irrespective of the current page."},
    "page_size":       {"type": "integer", "description": "Maximum number of template entries in this page."},
    "next_cursor":     {"type": "string", "description": "Opaque continuation token. Pass back as cursor on the next call. Absent on the last page."},
    "warnings":        {"type": "array", "items": {"type": "string"}, "description": "Advisory hints, when applicable; omitted fields alone do not produce a warning."},
    "side_effects":    {"type": "object", "description": "Disk side effects of this call: whether layout-preview PNG cache files were (or could be) written, the cache directory, whether read-only mode was active, and the opt-out (read_only=true).", "properties": {"preview_cache_writes": {"type": "boolean"}, "read_only": {"type": "boolean"}, "preview_cache_dir": {"type": "string"}, "disable_with": {"type": "string"}}}
  },
  "required": ["tool", "templates", "input_formats", "output_formats"]
}`)

// --- get_data_format_hints ---
var outputSchemaGetDataFormatHints = json.RawMessage(`{
  "type": "object",
  "properties": {
    "digest":           {"type": "string"},
    "not_modified":     {"type": "boolean"},
    "data_format_hints": {"type": "object"}
  },
  "required": ["digest"]
}`)

// --- get_chart_capabilities ---
var outputSchemaGetChartCapabilities = json.RawMessage(`{
  "type": "object",
  "properties": {
    "chart_capabilities": {"type": "array", "items": {"type": "object"}}
  },
  "required": ["chart_capabilities"]
}`)

// --- get_diagram_capabilities ---
var outputSchemaGetDiagramCapabilities = json.RawMessage(`{
  "type": "object",
  "properties": {
    "diagram_capabilities": {"type": "array", "items": {"type": "object"}}
  },
  "required": ["diagram_capabilities"]
}`)

// Shared flat properties for full pattern discovery. Compact lists omit them.
const patternSegmentFitProperties = `
    "min_content_width_pt": {"type": "number", "exclusiveMinimum": 0, "description": "Declared hard area minimum; absent means no fixed minimum is declared, not that all content fits."},
    "min_content_height_pt": {"type": "number", "exclusiveMinimum": 0},
    "narrow_fallback": {"type": "string", "enum": ["legend", "stacked", "refused", "none"], "description": "Default narrow-area behavior. none means no automatic alternative declared; use expand_pattern with actual content and bounds."},
    "segment_only": {"type": "boolean", "description": "Supporting band intended for a segment or region, not a standalone refusal."},
    "fallback_below_width_pt": {"type": "number", "exclusiveMinimum": 0, "description": "Default-layout transition below this width, not a hard minimum. See fit_notes for override behavior."},
    "min_label_column_width_pt": {"type": "number", "exclusiveMinimum": 0, "description": "Minimum remaining label column after geometry and gaps; not the whole segment width."},
    "reference_value_digit_budget": {"type": "integer", "minimum": 1, "description": "Full-width default KPI digit budget on the narrowest shipped template; actual glyphs, fonts, icons and widths still require measurement."},
    "fit_notes": {"type": "string"}`

// --- list_patterns ---
var outputSchemaListPatterns = json.RawMessage(`{
  "type": "object",
  "properties": {
    "groups": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "category": {"type": "string"},
          "patterns": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "name":             {"type": "string"},
                "cells":            {"type": "string"},
                "use_when":         {"type": "string"},
                "not_when":         {"type": "string"},
                "category":         {"type": "string"},
                "narrative_role":   {"type": "array", "items": {"type": "string"}},
                "pairs_with":       {"type": "array", "items": {"type": "string"}},
                "composes_with":    {"type": "array", "items": {"type": "string"}},
                "role_on_slide":    {"type": "array", "items": {"type": "string"}},
                "density_class":    {"type": "string"},
                "accent_weight":    {"type": "string"},
                "supports_callout": {"type": "boolean"},
                ` + patternSegmentFitProperties + `
              },
              "required": ["name", "category"]
            }
          }
        },
        "required": ["category", "patterns"]
      }
    },
    "total_count": {"type": "integer", "description": "Total number of patterns across all categories (after filter)."},
    "page_size":   {"type": "integer", "description": "Maximum number of pattern entries per page."},
    "next_cursor": {"type": "string", "description": "Opaque continuation token; absent on the last page."},
    "warnings":    {"type": "array", "items": {"type": "string"}, "description": "Advisory hints, when applicable; omitted fields alone do not produce a warning."}
  },
  "required": ["groups", "total_count", "page_size"]
}`)

// --- show_pattern ---
var outputSchemaShowPattern = json.RawMessage(`{
  "type": "object",
  "properties": {
    ` + patternSegmentFitProperties + `,
    "name":        {"type": "string"},
    "description": {"type": "string"},
    "cells":       {"type": "string"},
    "use_when":    {"type": "string"},
    "not_when":    {"type": "string"},
    "supports_callout": {"type": "boolean"},
    "callout_schema": {
      "type": "object",
      "description": "JSON Schema fragment for the envelope-level callout DTO. Present only when supports_callout=true."
    },
    "version":     {"type": "integer"},
    "schema":      {"type": "object"},
    "composes_with": {"type": "array", "items": {"type": "string"}},
    "role_on_slide": {"type": "array", "items": {"type": "string"}},
    "data_visual": {"type": "boolean", "description": "True when the pattern's job is to argue from data (a chart, a chart drawn as a shape grid, a scored comparison matrix). A slide using one wants a takeaway saying what the data means; without one, validate_input reports takeaway_missing unless the slide title is itself a full-sentence takeaway."},
    "text_budget_guide": {
      "type": "object",
      "properties": {
        "target_density": {
          "type": "object",
          "properties": {
            "min_pct":   {"type": "integer"},
            "ideal_pct": {"type": "integer"},
            "max_pct":   {"type": "integer"}
          },
          "required": ["min_pct", "ideal_pct", "max_pct"]
        },
        "configurations": {
          "type": "array",
          "items": {
            "type": "object",
            "properties": {
              "columns":         {"type": "integer"},
              "rows":            {"type": "integer"},
              "body_max_chars":  {"type": "integer"},
              "header_max_chars": {"type": "integer"}
            },
            "required": ["columns", "rows", "body_max_chars", "header_max_chars"]
          }
        }
      },
      "required": ["target_density", "configurations"]
    },
    "example_values": {
      "description": "Canonical example values for this pattern. Shows the expected shape and realistic content for the values parameter. The TYPE follows the pattern's own values schema: an ARRAY for patterns whose values are a list of cells (kpi-3up, icon-row, exec-summary), an OBJECT for patterns whose values are a keyed envelope (card-grid, waterfall-bridge). Declaring it as object-only made show_pattern's own successful response schema-invalid for the array patterns (go-slide-creator-vtqo)."
    },
    "rendering_capabilities": {
      "type": "object",
      "description": "Describes how this pattern renders icons and visual elements.",
      "properties": {
        "icon_support": {"type": "string", "enum": ["none", "text_only", "svg_only", "svg_and_text"], "description": "What icon rendering modes the pattern supports."}
      },
      "required": ["icon_support"]
    }
  },
  "required": ["name", "description", "use_when", "not_when", "version", "schema"]
}`)

// --- list_assets ---
var outputSchemaListAssets = json.RawMessage(`{
  "type": "object",
  "properties": {
    "packs":  {"type": "array", "items": {"type": "string"}, "description": "Installed pack names; present when no pack was requested."},
    "hint":   {"type": "string", "description": "How to install packs; present when none are installed."},
    "icon_sets": {"type": "array", "items": {"type": "object", "properties": {"name": {"type": "string"}, "count": {"type": "integer"}, "root": {"type": "string"}}, "required": ["name", "count"]}, "description": "Installed icon sets (icon.name \"<set>:<name>\"); only when any."},
    "pack":   {"type": "string", "description": "The requested pack."},
    "count":  {"type": "integer", "description": "Images returned (after the tag filter)."},
    "images": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "ref":         {"type": "string", "description": "pack:name, usable wherever an image path goes."},
          "name":        {"type": "string"},
          "tags":        {"type": "array", "items": {"type": "string"}},
          "aspect":      {"type": "string"},
          "description": {"type": "string"},
          "discard_pct": {"type": "integer"},
          "focal_point": {"type": "object", "properties": {"x": {"type": "number"}, "y": {"type": "number"}}, "description": "Subject position in source-image fractions [0,1]."}
        },
        "required": ["ref", "name"]
      }
    }
  }
}`)

// --- describe_finding ---
var outputSchemaDescribeFinding = json.RawMessage(`{
  "type": "object",
  "properties": {
    "code":         {"type": "string", "description": "Echo of the requested finding code."},
    "summary":      {"type": "string", "description": "One-line description of what the finding means."},
    "severity":     {"type": "string", "enum": ["refuse", "shrink_or_split", "review", "info"], "description": "Action rank — matches fit_findings[].action. Not the finding's error/warning/info severity: see blocks."},
    "blocks":       {"type": "string", "enum": ["always", "sometimes", "never"], "description": "Whether validate_deck_spec / render_deck_spec report this code with severity error and blocking:true."},
    "blocks_when":  {"type": "string", "description": "The condition under which it blocks, or why it never does."},
    "when_emitted": {"type": "string", "description": "The condition under which the engine emits this code."},
    "remediation_steps": {
      "type": "array",
      "items": {"type": "string"},
      "description": "Ordered remediation steps, most direct first. Steps that map to repair_slide fix kinds name the kind explicitly."
    },
    "example_before": {"type": "string", "description": "Illustrative snippet showing the input/finding shape that triggers this code (may be omitted)."},
    "example_after":  {"type": "string", "description": "Illustrative snippet showing the same input after applying remediation (may be omitted)."},
    "related_codes": {
      "type": "array",
      "items": {"type": "string"},
      "description": "Codes that often co-occur or that share a root cause."
    },
    "hidden_tools": {"type": "object", "description": "Tools this entry mentions that the active profile's tools/list does not carry: callable by name, not listed.", "properties": {"names": {"type": "array", "items": {"type": "string"}}, "note": {"type": "string"}}, "required": ["names", "note"]}
  },
  "required": ["code", "summary", "severity", "when_emitted", "remediation_steps"]
}`)

// --- validate_pattern ---
var outputSchemaValidatePattern = json.RawMessage(findingEnvelopeSchema)

// --- expand_pattern ---
var outputSchemaExpandPattern = json.RawMessage(`{
  "type": "object",
  "properties": {
    "pattern":           {"type": "string"},
    "version":           {"type": "integer"},
    "bounds_source":     {"type": "string", "enum": ["template", "default_fallback"]},
    "shape_grid":        {"type": "object"},
    "occupancy": {
      "type": "object",
      "properties": {
        "filled_pct":       {"type": "number"},
        "ink_height_pct":   {"type": "number"},
        "rows_used":        {"type": "integer"},
        "rows_empty":       {"type": "integer"},
        "bounds_height_pct": {"type": "number"}
      },
      "required": ["filled_pct", "ink_height_pct", "rows_used", "rows_empty", "bounds_height_pct"]
    },
    "density_warnings":  {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "field":   {"type": "string"},
          "code":    {"type": "string"},
          "message": {"type": "string"},
          "fix":     {"type": "object"}
        }
      }
    },
    "layout_suggestions": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "pattern":   {"type": "string"},
          "overrides": {"type": "object"},
          "reason":    {"type": "string"}
        },
        "required": ["pattern", "reason"]
      }
    }
  },
  "required": ["pattern", "version", "bounds_source", "shape_grid", "occupancy"]
}`)

// --- expand_patterns (batch) ---
var outputSchemaExpandPatterns = json.RawMessage(`{
  "type": "object",
  "properties": {
    "bounds_source": {"type": "string", "enum": ["template", "default_fallback"]},
    "results": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "pattern":       {"type": "string"},
          "used_exemplar": {"type": "boolean"},
          "error": {
            "type": "object",
            "properties": {
              "field":   {"type": "string"},
              "code":    {"type": "string"},
              "message": {"type": "string"},
              "fix":     {"type": "object"},
              "next_tool_call": {"type": "object"}
            }
          },
          "result": {"type": "object"}
        },
        "required": ["pattern", "used_exemplar"]
      }
    }
  },
  "required": ["bounds_source", "results"]
}`)

// --- recommend_pattern ---
var outputSchemaRecommendPattern = json.RawMessage(`{
  "type": "object",
  "properties": {
    "candidates": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "pattern_name":      {"type": "string"},
          "score":             {"type": "number"},
          "rationale":         {"type": "string"},
          "confidence_band":   {"type": "string", "enum": ["high", "medium", "low"]},
          "diversity_bonus":   {"type": "boolean"},
          "expansion_preview": {"type": "object"}
        },
        "required": ["pattern_name", "score", "rationale", "confidence_band"]
      }
    },
    "query_understood_as": {"type": "string"},
    "unsupported_visual":  {"type": "string", "enum": ["sankey"], "description": "Requested visual has no supported renderer; candidates is empty."},
    "suggestion":          {"type": "string"},
    "near_misses": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "pattern_name": {"type": "string"},
          "score":        {"type": "number"},
          "would_tip_if": {"type": "string"}
        },
        "required": ["pattern_name", "score", "would_tip_if"]
      }
    },
    "disambiguating_questions": {
      "type": "array",
      "items": {"type": "string"}
    },
    "beyond_patterns": {
      "type": "object",
      "description": "Present when a chart or diagram scores within 0.08 of the top pattern. This tool ranks patterns only and cannot return it, so the confidence band is capped at medium and next_tool_call points at recommend_visual.",
      "properties": {
        "category": {"type": "string", "enum": ["chart", "diagram"]},
        "name":     {"type": "string"},
        "score":    {"type": "number"}
      },
      "required": ["category", "name", "score"]
    },
    "next_tool_call": {
      "type": "object",
      "properties": {
        "tool":          {"type": "string"},
        "args_template": {"type": "object"}
      },
      "required": ["tool"]
    }
  },
  "required": ["candidates", "query_understood_as"]
}`)

// --- recommend_visual ---
var outputSchemaRecommendVisual = json.RawMessage(`{
  "type": "object",
  "properties": {
    "candidates": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "category":         {"type": "string", "enum": ["placeholder_layout", "named_pattern", "chart", "diagram", "raw_shape_grid", "compose", "deckspec_kind"], "description": "deckspec_kind: a DeckSpec slide kind recommended in its own right (regions, for 2-3 different views on one slide; any kind whose catalogue summary the intent repeats)."},
          "name":             {"type": "string", "description": "Chart types are written in their canonical short spelling (bar, line, stacked_bar); the _chart spellings are accepted in candidates."},
          "score":            {"type": "number"},
          "rationale":        {"type": "string"},
          "confidence_band":  {"type": "string", "enum": ["high", "medium", "low"]},
          "diversity_bonus":  {"type": "boolean"},
          "placement":        {"$ref": "#/$defs/placement_guidance"},
          "segment_fit":      {"$ref": "#/$defs/segment_fit"},
          "template_support": {"$ref": "#/$defs/template_support"},
          "example":          {"$ref": "#/$defs/visual_example"},
          "differs_by":       {"type": "string", "description": "One line saying what sets this candidate apart from the candidate it nearly ties with (scores within 0.02): which of the two can do what. Absent when no other candidate is that close."},
          "deckspec": {
            "type": "object",
            "description": "The DeckSpec slide kind that compiles to this candidate, when one does; next_tool_call then renders one slide of this kind. Absent when no kind reaches the visual (data_contract.form is raw_json2pptx).",
            "properties": {
              "kind":             {"type": "string"},
              "fields":           {"type": "object", "description": "The kind's payload keys under their canonical names.", "properties": {"required": {"type": "array", "items": {"type": "string"}}, "optional": {"type": "array", "items": {"type": "string"}}}, "required": ["required"]},
              "aliases":          {"type": "object", "additionalProperties": {"type": "string"}, "description": "Accepted alternative key -> the canonical field it stands for; write the canonical name."},
              "example_path":     {"type": "string", "description": "Where the copy-ready example slide of this kind sits in the candidate; it validates as it stands."},
              "differs_from_raw": {"type": "string", "description": "Where the kind's field names differ from the raw pattern / chart / diagram form of the same visual."}
            },
            "required": ["kind", "fields", "example_path"]
          },
          "also_as": {
            "type": "array",
            "description": "The other forms of the same visual (the diagram behind a pattern, the pattern behind a diagram, the kind over either) and what each takes or does differently.",
            "items": {
              "type": "object",
              "properties": {
                "form":    {"type": "string", "enum": ["kind", "pattern", "diagram", "chart"]},
                "name":    {"type": "string"},
                "differs": {"type": "string"}
              },
              "required": ["form", "name"]
            }
          },
          "data_contract": {
            "type": "object",
            "description": "The data shape of the candidate as next_tool_call authors it: the fields of its DeckSpec kind, the values of a raw pattern, or the data keys of a chart / diagram (same entry as get_data_format_hints), and field_path, where that data sits in next_tool_call.args_template.spec. Compose candidates carry one per region in composition.",
            "properties": {
              "form":          {"type": "string", "enum": ["deckspec_kind", "raw_json2pptx"], "description": "What the keys belong to: the kind slide at field_path, or (no kind compiles to this visual) pattern values / chart or diagram data inside a raw slide."},
              "required_keys": {"type": "array", "items": {"type": "string"}},
              "optional_keys": {"type": "array", "items": {"type": "string"}},
              "limits": {
                "type": "array",
                "description": "Item counts and character budgets of the keys that have one, by path below field_path ([] marks the items of a list).",
                "items": {
                  "type": "object",
                  "properties": {
                    "path":      {"type": "string"},
                    "min_items": {"type": "integer"},
                    "max_items": {"type": "integer"},
                    "max_chars": {"type": "integer"}
                  },
                  "required": ["path"]
                }
              },
              "description":   {"type": "string"},
              "field_path":    {"type": "string"}
            },
            "required": ["required_keys", "description", "field_path"]
          },
          "next_tool_call": {
            "type": "object",
            "description": "A runnable render_deck_spec call whose args_template.spec is a complete DeckSpec with sample content: one slide of the candidate's DeckSpec kind (see deckspec), else one raw_json2pptx slide hosting the pattern / chart / diagram / layout, or a blank-title slide with compose.segments for a compose candidate. Replace the title and data, keep the shape.",
            "properties": {
              "tool":          {"type": "string"},
              "args_template": {"type": "object"}
            },
            "required": ["tool", "args_template"]
          },
          "composition": {"$ref": "#/$defs/visual_composition"}
        },
        "required": ["category", "name", "score", "rationale", "confidence_band"]
      }
    },
    "query_understood_as": {"type": "string"},
    "unsupported_visual":  {"type": "string", "enum": ["sankey"], "description": "Requested visual has no supported renderer; candidates is empty."},
    "disambiguating_questions": {
      "type": "array",
      "items": {"type": "string"}
    },
    "previews": {"type": "array", "description": "Present with preview:true: one entry per rendered preview, in image order. Each image is the named candidate's next_tool_call rendered through render_deck_spec's pipeline on template.", "items": {"type": "object", "properties": {"name": {"type": "string"}, "template": {"type": "string"}, "image_content_index": {"type": "integer", "description": "Position of the image block in the result's content array (content[0] is this JSON)."}, "content_hash": {"type": "string", "description": "Pixel hash of the rendered PNG; equals render_deck_thumbnails' content_hash for the same spec rendered at density 72."}, "error": {"type": "string", "description": "Why there is no image (render toolchain missing, or the recipe was refused); the rest of the response is unaffected."}}, "required": ["name"]}},
    "preview_call": {"type": "object", "description": "Present without preview:true: the recommend_visual call that returns an image of each leading candidate.", "properties": {"tool": {"type": "string"}, "args_template": {"type": "object"}}, "required": ["tool", "args_template"]},
    "response_fingerprint": {"type": "string", "description": "Lowercase sha256 hex (64 chars) over the canonical JSON of this response (with the field zeroed). Use as cache key / drift detector."}
  },
  "required": ["candidates", "query_understood_as"],
  "$defs": {
    "segment_fit": {
      "type": "object",
      "description": "Named-pattern structural fit metadata, also on composition leaves. Hard minima are distinct from automatic fallback thresholds; omitted minima do not guarantee fit. Check actual content and bounds with expand_pattern.",
      "properties": {` + patternSegmentFitProperties + `},
      "required": ["narrow_fallback", "segment_only"]
    },
    "placement_guidance": {
      "type": "object",
      "description": "Authoring guidance: how and where to place this candidate on a slide.",
      "properties": {
        "preferred_placement": {"type": "string", "enum": ["placeholder", "shape_grid", "either"], "description": "Recommended placement context for best fidelity."},
        "host_strategy":       {"type": "string", "enum": ["placeholder_content", "grid_cell", "pattern_expansion", "standalone_slide"], "description": "How to host this visual in the JSON input."},
        "grid_embeddable":     {"type": "boolean", "description": "Whether this candidate can be placed inside a shape_grid cell."},
        "render_pipeline":     {"type": "string", "enum": ["native_ooxml", "svg", "template_driven"], "description": "Render strategy in the preferred placement."},
        "composable_with":     {"type": "array", "items": {"type": "string"}, "description": "Categories or patterns this composes with on a single slide."}
      },
      "required": ["preferred_placement", "host_strategy", "grid_embeddable", "render_pipeline"]
    },
    "template_support": {
      "type": "object",
      "description": "Per-candidate feasibility for the template passed in the 'template' argument. Present only when template context was supplied. Candidates that are unsupported (or risky) are demoted in the ranking so they no longer appear first.",
      "properties": {
        "status":          {"type": "string", "enum": ["supported", "risky", "unsupported"], "description": "supported = the template natively covers the needed layout/capability; risky = producible only via a synthesised/derived layout or close to a capacity/content-zone limit; unsupported = requires an absent canonical/derivable layout."},
        "reasons":         {"type": "array", "items": {"type": "string"}, "description": "Why the status applies: which layouts cover the candidate, what is synthesised, which capacity/content-zone constraint bites, or what is missing."},
        "required_layout": {"type": "string", "description": "Feasibility label naming the canonical layout or derivable capability the candidate needs (e.g. \"Title Slide\", \"Two Content\", \"full-image\", \"grid base\"). Not necessarily a valid slide.layout_id or semantic meta.required_layouts value. Omitted when no specific requirement exists."}
      },
      "required": ["status"]
    },
    "visual_composition": {
      "type": "object",
      "description": "Compose and regions-kind candidates: the region layout next_tool_call renders — the direction and one region per compose segment (or regions[] entry), in order.",
      "properties": {
        "direction":    {"type": "string", "enum": ["horizontal", "vertical"]},
        "instructions": {"type": "string", "description": "How to adopt the recipe slide in a DeckSpec and where the sample content sits."},
        "regions": {
          "type": "array",
          "items": {
            "type": "object",
            "properties": {
              "category":      {"type": "string", "enum": ["named_pattern", "chart", "diagram", "compose"], "description": "compose = a nested envelope in compose."},
              "name":          {"type": "string", "description": "Pattern / chart / diagram type; absent for a nested region."},
              "size_pct":      {"type": "number", "description": "The segment's share of its envelope (shares of one envelope sum to 100)."},
              "position":      {"type": "string", "description": "Where the region sits: left, right, top, bottom, upper-right, ..."},
              "segment_path":  {"type": "string", "description": "This segment in next_tool_call.args_template.spec."},
              "segment_fit":   {"$ref": "#/$defs/segment_fit"},
              "data_contract": {"type": "object", "description": "Leaf regions: data keys (chart / diagram) or values keys (pattern) and field_path of the sample content to replace."},
              "compose":       {"$ref": "#/$defs/visual_composition", "description": "Nested visual_composition of a compose region."}
            },
            "required": ["category", "size_pct"]
          }
        }
      },
      "required": ["direction", "regions"]
    },
    "visual_example": {
      "type": "object",
      "description": "Compact template-specific example metadata. metadata_only=true means the example names no layout thumbnail; pictures of a candidate come from preview:true as images, never as a path.",
      "properties": {
        "template_hash":   {"type": "string"},
        "preview_png_path": {"type": "string"},
        "capacity":        {"type": "string"},
        "renderer":        {"type": "string", "description": "template-preview (shipped layout thumbnail). A rendered picture of any candidate comes from preview:true."},
        "metadata_only":   {"type": "boolean"},
        "layout_id":       {"type": "string", "description": "Template layout the candidate renders on (matching layout for placeholder candidates, else the One Content layout)."},
        "layout_preview_png_path": {"type": "string", "description": "Absolute path to the shipped 320px thumbnail of layout_id (templates/previews/<template>/<layout_id>.png)."}
      },
      "required": ["template_hash", "metadata_only"]
    }
  }
}`)

// --- list_icons ---
var outputSchemaListIcons = json.RawMessage(`{
  "type": "object",
  "properties": {
    "sets": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "set":   {"type": "string"},
          "count": {"type": "integer", "description": "Number of icons from this set included on the current page."},
          "names": {"type": "array", "items": {"type": "string"}, "description": "Bare-name list (no set prefix). Always present; in fields=compact this is the only payload (qualified_name can be synthesized as set + ':' + name)."},
          "icons": {
            "type": "array",
            "description": "Per-icon entries with the canonical authoring identifier. Omitted when fields=compact.",
            "items": {
              "type": "object",
              "properties": {
                "name":           {"type": "string", "description": "Bare icon name without the set prefix."},
                "qualified_name": {"type": "string", "description": "Canonical authoring identifier in '<set>:<name>' form (e.g. 'filled:chart-pie', 'outline:chart-pie'). Drop directly into icon.name."}
              },
              "required": ["name", "qualified_name"]
            }
          }
        },
        "required": ["set", "count", "names"]
      }
    },
    "total_count": {"type": "integer", "description": "Total number of icons across all requested sets (after the search filter)."},
    "page_size":   {"type": "integer", "description": "Maximum number of icons per page."},
    "next_cursor": {"type": "string", "description": "Opaque continuation token; absent on the last page."},
    "warnings":    {"type": "array", "items": {"type": "string"}, "description": "Advisory hints, when applicable; omitted fields alone do not produce a warning."}
  },
  "required": ["sets", "total_count", "page_size"]
}`)

// --- get_shape_catalog ---
var outputSchemaGetShapeCatalog = json.RawMessage(`{
  "type": "object",
  "properties": {
    "categories": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "category":    {"type": "string"},
          "description": {"type": "string"},
          "shapes": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "name":           {"type": "string"},
                "adjust_handles": {"type": "array", "items": {"type": "string"}}
              },
              "required": ["name"]
            }
          }
        },
        "required": ["category", "description", "shapes"]
      }
    }
  },
  "required": ["categories"]
}`)

// --- preview_icon ---
var outputSchemaPreviewIcon = json.RawMessage(`{
  "type": "object",
  "properties": {
    "svg_data":       {"type": "string", "description": "SVG markup for the resolved icon (Fill applied for non-inline sources)."},
    "png_base64":     {"type": "string", "description": "Base64-encoded PNG rasterization of the SVG. Absent when rasterization fails."},
    "alt":            {"type": "string", "description": "Alt text — IconInput.alt when set, otherwise derived from name/path/url."},
    "source_kind":    {"type": "string", "enum": ["bundled", "path", "url", "inline"], "description": "Which IconInput field was set."},
    "qualified_name": {"type": "string", "description": "Canonical '<set>:<name>' identifier for bundled icons. Drop directly into icon.name in deck JSON."},
    "width":          {"type": "integer", "description": "PNG width in pixels."},
    "height":         {"type": "integer", "description": "PNG height in pixels."},
    "warnings":       {"type": "array", "items": {"type": "string"}}
  },
  "required": ["svg_data", "alt", "source_kind"]
}`)

// qualityScoreSchema describes QualityScore (generate_presentation.quality,
// render_deck_spec.quality_summary): an input-heuristic score on the shared
// 0-100 scale with basis "input" (go-slide-creator-n1t7).
const qualityScoreSchema = `{
      "type": "object",
      "description": "Input-heuristic quality estimate over the input JSON (title length, bullet counts, chart data shape). NOT a rendered or structural verdict — use score_deck for the structural score and render tools for pixels.",
      "properties": {
        "score":        {"type": "number", "minimum": 0, "maximum": 100, "description": "0-100 (shared score scale)."},
        "basis":        {"type": "string", "enum": ["input"], "description": "What the score measured: input = static heuristics over the input JSON."},
        "scope":        {"type": "string", "enum": ["input_heuristic"]},
        "slide_scores": {"type": "array", "items": {"type": "object", "properties": {"slide_number": {"type": "integer"}, "score": {"type": "number", "minimum": 0, "maximum": 100}, "issues": {"type": "array", "items": {"type": "string"}}}}},
        "issues":       {"type": "array", "items": {"type": "string"}},
        "evidence":     {"type": "object"}
      }
    }`

// --- render_slide_image ---
var outputSchemaRenderSlideImage = json.RawMessage(`{
  "type": "object",
  "properties": {
    "index":        {"type": "integer"},
    "id":           {"type": "string", "description": "The slide's stable DeckSpec id, when this file was written by render_deck_spec (image_content mode)."},
    "png_base64":   {"type": "string"},
    "path":         {"type": "string", "description": "Content-addressed artifact path, returned instead of png_base64 when the image exceeds the inline cap (~200KB). The filename embeds the pixel content hash, so the path is collision-free across decks and never overwritten with different content."},
    "width":        {"type": "integer"},
    "height":       {"type": "integer"},
    "size_error":   {"type": "string"},
    "content_hash": {"type": "string", "description": "Rendered image's pixel hash: SHA-256 over the decoded dimensions + RGBA pixels, ignoring PNG metadata (timestamps, XMP), so a re-render of an unchanged slide keeps the same content_hash. Stable identity of this image regardless of delivery (inline or path)."},
    "source_hash":  {"type": "string", "description": "Identity of the upstream artifact this image was rendered from: the PPTX file content hash, or the caller-supplied cache key for keyed renders."},
    "cleanup":      {"type": "string", "description": "Lifetime/cleanup semantics of the on-disk path artifact. Set only when path is returned; empty for inline png_base64."},
    "delivery":     {"type": "string", "enum": ["image_content"], "description": "Set to image_content (the default) when the pixels are delivered as an MCP image content block after this JSON (no png_base64). Absent in the legacy include_base64_json=true envelope."},
    "image_content_index": {"type": "integer", "description": "Position of this slide's image block in the result content array (content[0] is this JSON)."},
    "image_mime_type":     {"type": "string", "description": "MIME type of the delivered image block (image/jpeg)."},
    "image_width":         {"type": "integer", "description": "Pixel width of the delivered (downscaled) image block."},
    "image_height":        {"type": "integer", "description": "Pixel height of the delivered (downscaled) image block."}
  },
  "required": ["index"]
}`)

// --- preview_slide_wireframe ---
var outputSchemaPreviewSlideWireframe = json.RawMessage(`{
  "type": "object",
  "properties": {
    "index":             {"type": "integer"},
    "inspection_kind":   {"type": "string", "enum": ["wireframe_structural"], "description": "Always \"wireframe_structural\". Marks this output as a LibreOffice-free structural geometry preview, NOT a rendered-pixel inspection. Do NOT treat the SVG/PNG as visual-QA evidence — it proves layout geometry only."},
    "contract":          {"type": "string", "enum": ["structural_only"], "description": "Always \"structural_only\". The wireframe emits no visual-QA categories, severities, or quality verdicts. Rendered visual inspection (render_deck_thumbnails + inspect_slide_images) is still required before a deck counts as visually verified."},
    "not_text_flow_safe": {"type": "boolean", "description": "Always true. The wireframe does NOT model PowerPoint text wrapping / font metrics, so it cannot prove that text fits or flows correctly. A passing wireframe is not proof of text fit."},
    "limitations":       {"type": "array", "items": {"type": "string"}, "description": "Human-readable list of checks this structural preview cannot perform (rendered text flow, icon/text collisions, SVG readability, font metrics, image fidelity, visual polish). Use rendered visual QA to cover these."},
    "svg":               {"type": "string", "description": "SVG document (omitted when format=\"png\")."},
    "png_base64":        {"type": "string", "description": "Base64-encoded PNG (omitted when format=\"svg\"). Structural geometry only — NOT a rendered-pixel image suitable for visual QA."},
    "width":             {"type": "integer", "description": "Canvas width in pixels."},
    "height":            {"type": "integer", "description": "Canvas height in pixels."},
    "cell_count":        {"type": "integer", "description": "Number of resolved grid cells drawn."},
    "placeholder_count": {"type": "integer", "description": "Number of layout placeholders drawn."},
    "finding_count":     {"type": "integer", "description": "Number of fit findings overlaid (cell-attached + footer)."},
    "layout_id":         {"type": "string"},
    "layout_name":       {"type": "string"},
    "slide_type":        {"type": "string"},
    "warnings":          {"type": "array", "items": {"type": "string"}},
    "errors":            {"type": "array", "items": {"type": "string"}}
  },
  "required": ["index", "inspection_kind", "contract", "not_text_flow_safe", "limitations", "cell_count", "placeholder_count", "finding_count"]
}`)

// --- render_deck_thumbnails ---
var outputSchemaRenderDeckThumbnails = json.RawMessage(`{
  "type": "object",
  "properties": {
    "slides": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "index":        {"type": "integer"},
          "id":           {"type": "string", "description": "The slide's stable DeckSpec id, when this file was written by render_deck_spec (image_content mode)."},
          "png_base64":   {"type": "string"},
          "path":         {"type": "string", "description": "Full-resolution PNG on disk (content-addressed; the filename embeds its hash). In image_content mode the image block is a downscaled JPEG of it (top-level image_mime_type); submit this path or content_hash to submit_visual_review. In the legacy envelope it replaces png_base64 when a thumbnail exceeds the inline cap (~200KB)."},
          "output_path":  {"type": "string", "description": "copy_to_output: PNG copy under --output."},
          "width":        {"type": "integer"},
          "height":       {"type": "integer"},
          "size_error":   {"type": "string"},
          "content_hash": {"type": "string", "description": "Thumbnail's pixel hash: SHA-256 over the decoded dimensions + RGBA pixels, ignoring PNG metadata (timestamps, XMP), so a re-render of an unchanged slide keeps the same content_hash; submit it as submit_visual_review image_sha256."},
          "source_hash":  {"type": "string", "description": "PPTX file content hash this thumbnail was rendered from."},
          "cleanup":      {"type": "string", "description": "Lifetime/cleanup semantics of the on-disk path artifact. Set only when path is returned."},
          "image_content_index": {"type": "integer", "description": "Position of this slide's image block in the result content array (content[0] is this JSON)."},
          "image_mime_type":     {"type": "string", "description": "Per-slide MIME type; omitted when it equals the top-level image_mime_type."},
          "image_width":         {"type": "integer"},
          "image_height":        {"type": "integer"},
          "unchanged":           {"type": "boolean", "description": "true when content_hash was named in known_hashes: the entry carries index, id, path and content_hash, with no image block. The image you already hold is still this slide."}
        },
        "required": ["index"]
      }
    },
    "truncated": {"type": "boolean"},
    "remaining": {"type": "array", "items": {"type": "integer"}, "description": "Slide indices whose individual thumbnails are still needed for review. A continuation also covers slides left out by the response image limit."},
    "page_note": {"type": "string", "description": "Guidance for fetching missing slide images or inspecting the complete revision before review."},
    "slide_count": {"type": "integer", "description": "Slides in the deck, whatever this call returned."},
    "selected": {"type": "array", "items": {"type": "integer"}, "description": "0-based slide indices this call returned, ascending. Present only when slide_indices narrowed the render."},
    "delivery":  {"type": "string", "enum": ["image_content"], "description": "image_content (the default): thumbnails follow this JSON as MCP image blocks, one per slide. Absent with include_base64_json=true."},
    "source_hash": {"type": "string", "description": "image_content mode: PPTX content hash shared by every slide (hoisted from slides[])."},
    "cleanup":     {"type": "string", "description": "image_content mode: lifetime/cleanup semantics shared by every slides[].path artifact."},
    "image_mime_type": {"type": "string", "description": "image_content mode: encoding of every image block (image/jpeg), hoisted from slides[]. slides[].path is the full-resolution PNG, not the block."},
    "next_tool_call": {"type": "object", "properties": {"tool": {"type": "string"}, "args_template": {"type": "object"}}, "required": ["tool", "args_template"], "description": "submit_visual_review bound to this PPTX's current sha256 (pptx_revision)."},
    "larger_render": {"type": "object", "properties": {"when": {"type": "string"}, "tool": {"type": "string"}, "args_template": {"type": "object"}}, "description": "Present when the image blocks are narrower than 1280px: the render_deck_thumbnails call (slide_indices + density 100) that returns one slide at about twice the size, for reading 12pt text."}
  },
  "required": ["slides", "truncated"]
}`)

// --- inspect_slide_images ---
var outputSchemaInspectSlideImages = json.RawMessage(`{
  "type": "object",
  "properties": {
    "template":    {"type": "string"},
    "mode":        {"type": "string", "enum": ["vision", "heuristic"], "description": "Which backend produced the report. 'vision' = Claude vision API; 'heuristic' = pure-Go fallback when ANTHROPIC_API_KEY is unset."},
    "slide_count": {"type": "integer"},
    "results": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "slide_index": {"type": "integer"},
          "slide_type":  {"type": "string"},
          "raw_output":  {"type": "string"},
          "error":       {"type": "string"},
          "findings": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "slide_index": {"type": "integer"},
                "slide_type":  {"type": "string"},
                "severity":    {"type": "string", "description": "P0 (catastrophic) | P1 (major) | P2 (minor) | P3 (nitpick). Heuristic findings are always P3."},
                "category":    {"type": "string", "description": "text_overflow | text_truncation | contrast | alignment | spacing | overlap | missing_content | font_size | visual_hierarchy | chart_readability | table_readability | image_quality | layout_balance | color_consistency | border_style | footer_clearance | aspect_ratio"},
                "description": {"type": "string"},
                "location":    {"type": "string"},
                "bbox":        {"type": "object", "description": "Optional defect region as fractions (0-1) of the slide; propose_repairs hit-tests it against generated cell bounds to target an element path.", "properties": {"x": {"type": "number"}, "y": {"type": "number"}, "w": {"type": "number"}, "h": {"type": "number"}}, "required": ["x", "y", "w", "h"]},
                "source":      {"type": "string", "enum": ["vision", "heuristic", "deterministic"], "description": "Which checker produced this finding. Deterministic checks measure rendered geometry or pixels; heuristic findings are advisory and may have higher false-positive rates."},
                "suggested_fixes": {
                  "type": "array",
                  "description": "repair_slide fix kinds pre-mapped from category (via SuggestedFixesForCategory). Empty for review-only categories (image_quality, aspect_ratio, border_style).",
                  "items": {
                    "type": "object",
                    "properties": {
                      "kind":   {"type": "string"},
                      "params": {"type": "object"}
                    },
                    "required": ["kind"]
                  }
                }
              },
              "required": ["slide_index", "severity", "category", "description"]
            }
          }
        },
        "required": ["slide_index", "findings"]
      }
    },
    "total_p0":     {"type": "integer"},
    "total_p1":     {"type": "integer"},
    "total_p2":     {"type": "integer"},
    "total_p3":     {"type": "integer"},
    "total_issues": {"type": "integer"},
    "failed_slide_count": {"type": "integer", "description": "Number of slides whose inspection FAILED (an API/transport/decode error in vision mode, or an undecodable image in heuristic mode) rather than completing. >0 means an empty findings list does NOT prove a clean deck."},
    "inspection_status": {"type": "string", "enum": ["complete", "partial", "failed"], "description": "complete = every slide inspected without error; partial = some slides failed; failed = every slide failed. Each failed slide also emits an error-severity finding (VISION_INSPECTION_FAILED / VISION_TIMEOUT / HEURISTIC_INSPECTION_FAILED) so findings.ok is false — distinguishing a backend failure from a clean inspection even when no visual defects were returned."},
    "findings": ` + findingEnvelopeSchema + `
  },
  "required": ["slide_count", "results", "total_issues", "failed_slide_count", "inspection_status", "findings"]
}`)

// --- score_deck ---
var outputSchemaScoreDeck = json.RawMessage(`{
  "type": "object",
  "properties": {
    "overall_score": {"type": "integer", "minimum": 0, "maximum": 100, "description": "0-100 (shared score scale)."},
    "basis":         {"type": "string", "enum": ["structural"], "description": "What the score measured: structural = deterministic rules over the generated deck (fit findings, pagination, autofit, contrast swaps, rhythm). Never inspects rendered pixels."},
    "per_slide": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "index":    {"type": "integer", "description": "0-based slide index."},
          "score":    {"type": "integer"},
          "findings": {"type": "array", "items": {"type": "object"}}
        }
      }
    },
    "deck_findings": {
      "type": "array",
      "description": "Findings no slide owns: the path is not under /slides/N (CHROME_TRUNCATED at /chrome, template synthesis, RENDER_EVIDENCE_INCOMPLETE). Each is listed once, costs points once on overall_score and is counted in summary.top_codes. A finding that names exactly one slide in fix.params.slides is in that slide's per_slide entry instead. Omitted when there are none. With slide_indices, a finding that names slides is kept only when it names a scored one.",
      "items": {
        "type": "object",
        "properties": {
          "code":     {"type": "string"},
          "severity": {"type": "string"},
          "message":  {"type": "string"},
          "fix":      {"type": "object"},
          "class":    {"type": "string"},
          "path":     {"type": "string", "description": "JSON Pointer of the finding (\"/chrome\"); omitted when it has none."},
          "slides":   {"type": "array", "items": {"type": "integer"}, "description": "0-based slides the finding names (the per_slide indices); omitted when it names none."},
          "points":   {"type": "integer", "description": "What the finding costs overall_score."}
        },
        "required": ["code", "severity", "message", "points"]
      }
    },
    "composition": {
      "type": "object",
      "description": "Deck-level composition score (rhythm, variety, accent balance). Separate axis from per-slide correctness.",
      "properties": {
        "score":       {"type": "integer", "description": "0-100 composition quality score"},
        "diagnostics": {
          "type": "array",
          "items": {
            "type": "object",
            "properties": {
              "code":     {"type": "string"},
              "severity": {"type": "string"},
              "message":  {"type": "string"}
            }
          }
        }
      }
    },
    "summary": {
      "type": "object",
      "properties": {
        "top_codes":            {"type": "array", "items": {"type": "object"}},
        "slide_count":          {"type": "integer"},
        "problem_slides_count": {"type": "integer"}
      }
    },
    "quality_gate": {
      "type": "object",
      "description": "Machine-readable definition of done. passed=true iff every criterion is satisfied; reasons enumerates the unmet ones. Agents (and the visual-QA loop) should stop calling repair tools when passed=true.",
      "properties": {
        "passed":  {"type": "boolean", "description": "True iff the deck meets ship-quality thresholds. When true, the agent should stop iterating."},
        "reasons": {"type": "array", "items": {"type": "string"}, "description": "Human-readable list of unmet criteria. Empty when passed=true."},
        "criteria": {
          "type": "object",
          "description": "Thresholds applied. Echoed in every response so agents can pin a known gate version in their own tests.",
          "properties": {
            "min_score":                  {"type": "integer", "description": "Minimum overall_score (default 80)."},
            "max_p0_findings":            {"type": "integer", "description": "Maximum refuse-action findings tolerated (default 0)."},
            "max_p1_findings":            {"type": "integer", "description": "Maximum shrink_or_split-action findings tolerated (default 0)."},
            "require_takeaway_on_charts": {"type": "boolean", "description": "Whether takeaway_missing findings fail the gate (default true)."},
            "max_topic_title_pct":        {"type": "integer", "description": "Maximum share (percent) of scored slides whose title is not an action title (TITLE_NOT_ACTION); at least two such titles are needed to trip it (default 0: advice only)."},
            "require_storyline":          {"type": "boolean", "description": "Whether the deck-structure findings NO_EXECUTIVE_SUMMARY and CLOSING_WITHOUT_NEXT_STEPS fail the gate (default true)."},
            "allow_accent_overload":      {"type": "boolean", "description": "Whether accent_overload findings are permitted (default false)."},
            "max_problem_slides_pct":     {"type": "integer", "description": "Maximum share (percent) of slides carrying a non-advisory finding (default 40)."},
            "min_composition_score":      {"type": "integer", "description": "Floor for the composition (deck rhythm) score on a whole-deck score (default 65)."}
          },
          "required": ["min_score", "max_p0_findings", "max_p1_findings", "require_takeaway_on_charts", "allow_accent_overload"]
        }
      },
      "required": ["passed", "reasons", "criteria"]
    },
    "mode_used": {"type": "string"},
    "render_evidence": ` + renderEvidenceSchema + `
  },
  "required": ["overall_score", "per_slide", "summary", "mode_used"]
}`)

// --- score_candidates ---
var outputSchemaScoreCandidates = json.RawMessage(`{
  "type": "object",
  "properties": {
    "slide_index": {"type": "integer", "description": "0-based slide position the candidates were scored against."},
    "candidates": {
      "type": "array",
      "description": "Candidates ranked best→worst by score; rank is 1-based.",
      "items": {
        "type": "object",
        "properties": {
          "index":          {"type": "integer", "description": "0-based position of this candidate in the request candidates array."},
          "rank":           {"type": "integer", "description": "1-based rank after sorting (1 = best)."},
          "score":          {"type": "integer", "description": "Ranking score 0-100. slide_score - rhythm_penalty, except that a candidate with any refuse-action finding starts from 50 instead of 100: a slide the engine would refuse is not a choice."},
          "slide_score":    {"type": "integer", "description": "100 - sum(severity weights) of fit findings scoped to the target slide. This is the number score_deck reports for the same slide; score is the ranking number."},
          "rhythm_penalty": {"type": "integer", "description": "Penalty subtracted for pattern repetition. 0, 5, or 15."},
          "blocking_findings": {"type": "integer", "description": "Count of refuse-action findings. Any at all means the engine would refuse to render this candidate."},
          "axes": {
            "type": "object",
            "description": "The score split into what it measures, so two candidates with the same total can still be told apart.",
            "properties": {
              "fit":     {"type": "integer", "description": "Geometry: overflow, density, occupancy, contrast, chart render."},
              "content": {"type": "integer", "description": "What the slide says: placeholder copy, emptiness, missing/over-long titles and bodies, dropped content."},
              "rhythm":  {"type": "integer", "description": "How the candidate sits in the deck around it."}
            },
            "required": ["fit", "content", "rhythm"]
          },
          "findings":       {"type": "array", "items": {"type": "object"}, "description": "Deterministic findings (overflow, contrast, occupancy, etc.) scoped to the target slide for this candidate."},
          "notes":          {"type": "array", "items": {"type": "string"}, "description": "Human-readable notes explaining the rhythm penalty and any refusal ceiling."},
          "parse_error":    {"type": "string", "description": "Set when the candidate JSON failed to decode; score will be 0 and the candidate ranks last."}
        },
        "required": ["index", "rank", "score", "slide_score", "rhythm_penalty", "axes", "blocking_findings"]
      }
    },
    "mode_used": {"type": "string"},
    "tie": {"type": "string", "description": "Set when the top candidates score identically: rank 1 is then input order, not a verdict. Names what this tool cannot judge and what to do instead."}
  },
  "required": ["slide_index", "candidates", "mode_used"]
}`)

// --- preview_presentation_plan ---
var outputSchemaPreviewPlan = json.RawMessage(`{
  "type": "object",
  "properties": {
    "resolved_slides": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "slide_index":           {"type": "integer"},
          "layout_id":             {"type": "string"},
          "layout_id_source":      {"type": "string"},
          "layout_name":           {"type": "string"},
          "slide_type":            {"type": "string"},
          "placeholders":          {"type": "array", "items": {"type": "object"}},
          "expanded_pattern":      {"type": "object"},
          "expanded_compose": {
            "type": "object",
            "description": "Per-segment expansion of a compose envelope. Lets agents attribute findings (segment_index) and inspect each child's bounds_pct + row/col ranges in the merged grid.",
            "properties": {
              "direction": {"type": "string", "enum": ["vertical", "horizontal"]},
              "segments": {
                "type": "array",
                "items": {
                  "type": "object",
                  "properties": {
                    "index":                 {"type": "integer"},
                    "pattern":               {"type": "string"},
                    "cells_after_expansion": {"type": "integer"},
                    "bounds_pct": {
                      "type": "object",
                      "properties": {
                        "x_pct":      {"type": "number"},
                        "y_pct":      {"type": "number"},
                        "width_pct":  {"type": "number"},
                        "height_pct": {"type": "number"}
                      },
                      "required": ["x_pct", "y_pct", "width_pct", "height_pct"]
                    },
                    "row_range": {"type": "array", "items": {"type": "integer"}, "minItems": 2, "maxItems": 2},
                    "col_range": {"type": "array", "items": {"type": "integer"}, "minItems": 2, "maxItems": 2}
                  },
                  "required": ["index", "pattern", "cells_after_expansion", "bounds_pct"]
                }
              }
            },
            "required": ["direction", "segments"]
          },
          "shape_grid_resolution": {
            "type": "object",
            "properties": {
              "virtual_layout_used": {"type": "boolean"},
              "layout_id":           {"type": "string"},
              "geometry":            {"type": "object"},
              "cells": {
                "type": "array",
                "description": "Per-cell wireframe rectangles in EMU (914400 EMU = 1 inch). Resolved from the shape_grid (including patterns/compose) without rendering.",
                "items": {
                  "type": "object",
                  "properties": {
                    "row":  {"type": "integer"},
                    "col":  {"type": "integer"},
                    "x":    {"type": "integer"},
                    "y":    {"type": "integer"},
                    "w":    {"type": "integer"},
                    "h":    {"type": "integer"},
                    "kind": {"type": "string", "enum": ["shape", "table", "icon", "image", "diagram"]}
                  },
                  "required": ["row", "col", "x", "y", "w", "h", "kind"]
                }
              }
            }
          },
          "applied_defaults":      {"type": "object"}
        },
        "required": ["slide_index", "layout_id", "layout_id_source", "placeholders"]
      }
    },
    "warnings":    {"type": "array", "items": {"type": "string"}},
    "errors":      {"type": "array", "items": {"type": "string"}},
    "fit_findings": {"type": "array", "items": {"type": "object"}},
    "response_fingerprint": {"type": "string", "description": "Lowercase sha256 hex (64 chars) over the canonical JSON of this response (with the field zeroed). Use as cache key / drift detector."}
  },
  "required": ["resolved_slides"]
}`)

// --- examine_template ---
// Mirrors examine.Report (internal/examine/examine.go), the same shape the CLI
// writes to report.json. The findings field embeds the shared FindingEnvelope.
var outputSchemaExamineTemplate = json.RawMessage(`{
  "type": "object",
  "properties": {
    "template":     {"type": "string", "description": "Template display name (base file name)."},
    "sha256":       {"type": "string", "description": "SHA-256 of the template bytes."},
    "aspect_ratio": {"type": "string", "description": "Slide aspect ratio (e.g. 16:9)."},
    "grid": {"type": "object", "description": "Template grid system (go-slide-creator-5ms8c): margin_pct, columns, gutter_pt and title_gap_pt from the template metadata grid block, else engine defaults (declared lists the authored keys), plus the content_frame lines (pt) grid_violation checks rendered content against.", "properties": {
        "margin_pct": {"type": "number"}, "columns": {"type": "integer"}, "gutter_pt": {"type": "number"}, "title_gap_pt": {"type": "number"},
        "declared": {"type": "array", "items": {"type": "string"}},
        "content_frame": {"type": "object", "properties": {"title_bottom_pt": {"type": "number"}, "content_top_pt": {"type": "number"}, "left_pt": {"type": "number"}, "right_pt": {"type": "number"}}}
      }},
    "slide": {
      "type": "object",
      "properties": {
        "width_emu":  {"type": "integer"},
        "height_emu": {"type": "integer"},
        "width_in":   {"type": "number"},
        "height_in":  {"type": "number"}
      },
      "required": ["width_emu", "height_emu", "width_in", "height_in"]
    },
    "theme": {
      "type": "object",
      "properties": {
        "name":       {"type": "string"},
        "title_font": {"type": "string"},
        "body_font":  {"type": "string"},
        "corner_style": {"type": "string", "enum": ["sharp", "rounded"]},
        "corner_radius_pt": {"type": "number"},
        "colors":     {"type": "object", "additionalProperties": {"type": "string"}, "description": "Scheme color name → hex (e.g. {\"accent1\":\"#336699\"})."}
      },
      "required": ["name", "title_font", "body_font", "colors"]
    },
    "masters": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "name":     {"type": "string"},
          "xml_path": {"type": "string", "description": "Path of the master XML within the PPTX package."}
        },
        "required": ["name", "xml_path"]
      }
    },
    "canonical_coverage": {
      "type": "object",
      "description": "Per-family coverage of the four content-bearing canonical layout families. Keyed by family name.",
      "additionalProperties": {
        "type": "object",
        "properties": {
          "family":  {"type": "string"},
          "present": {"type": "boolean"},
          "layouts": {"type": "array", "items": {"type": "string"}, "description": "Names of the layouts providing this family."}
        },
        "required": ["family", "present", "layouts"]
      }
    },
    "derivable_layouts": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "name":    {"type": "string"},
          "ready":   {"type": "boolean"},
          "missing": {"type": "array", "items": {"type": "string"}},
          "addressable_as": {"anyOf": [{"type": "string"}, {"type": "null"}], "description": "Exact layout_id to use when this capability is directly addressable; null when it requires a different authoring surface."},
          "request_via": {"type": "string", "description": "Authoring surface: layout_id, type:two-column, type:comparison, type:image, shape_grid, or shape_grid_or_pattern."}
        },
        "required": ["name", "ready", "addressable_as", "request_via"]
      }
    },
    "layouts": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "index":                {"type": "integer"},
          "id":                   {"type": "string"},
          "name":                 {"type": "string"},
          "tags":                 {"type": "array", "items": {"type": "string"}},
          "canonical_type":       {"type": "string"},
          "canonical_family":     {"type": "string"},
          "canonical_confidence": {"type": "number"},
          "asset_base":           {"type": "string", "description": "Shared base name the CLI uses for this layout's artifacts."},
          "xml_path":             {"type": "string"},
          "content_zone": {
            "type": "object",
            "description": "Derived safe content area in EMU (title-bottom, footer-top, side margins).",
            "properties": {
              "left_emu":   {"type": "integer"},
              "top_emu":    {"type": "integer"},
              "right_emu":  {"type": "integer"},
              "bottom_emu": {"type": "integer"}
            },
            "required": ["left_emu", "top_emu", "right_emu", "bottom_emu"]
          },
          "content_example": {"type": "array", "items": {"type": "object"}, "description": "Ready content[] for a raw slide on this layout."},
          "placeholders": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "id":              {"type": "string", "description": "The placeholder_id a slide uses."},
                "type":            {"type": "string"},
                "role":            {"type": "string"},
                "role_confidence": {"type": "number"},
                "index":           {"type": "integer"},
                "z_index":         {"type": "integer", "description": "Document order in the layout shape tree (later = drawn on top)."},
                "font_pt":         {"type": "number", "description": "Font-aware point size the engine uses for fit decisions."},
                "max_chars":       {"type": "integer", "description": "Font-aware character budget."},
                "max_chars_per_line": {"type": "integer", "description": "Conservative single-line title width budget; omitted for non-title placeholders."},
                "aspect_ratio": {"type": "number", "description": "Picture placeholders only: box width / height. A picture of another aspect is cover-cropped (IMAGE_HEAVY_CROP)."},
                "image_px": {"type": "string", "description": "Picture placeholders only: WxH pixels of an image that fills the box at 150 dpi, e.g. 1650x900."},
                "bounds": {
                  "type": "object",
                  "properties": {
                    "x_emu": {"type": "integer"},
                    "y_emu": {"type": "integer"},
                    "w_emu": {"type": "integer"},
                    "h_emu": {"type": "integer"},
                    "x_in":  {"type": "number"},
                    "y_in":  {"type": "number"},
                    "w_in":  {"type": "number"},
                    "h_in":  {"type": "number"}
                  },
                  "required": ["x_emu", "y_emu", "w_emu", "h_emu", "x_in", "y_in", "w_in", "h_in"]
                }
              },
              "required": ["id", "type", "role", "index", "z_index", "font_pt", "max_chars", "bounds"]
            }
          },
          "profile_geometry": {
            "type": "object",
            "description": "Chrome geometry from the template profile — the same frame the generator renders the takeaway/source bands into. footer_regions are the resolved dt/ftr/sldNum rectangles (layout, else master); frame is resolved with both bands reserved.",
            "properties": {
              "layout_id": {"type": "string"},
              "footer_regions": {
                "type": "array",
                "items": {
                  "type": "object",
                  "properties": {
                    "type":  {"type": "string", "enum": ["dt", "ftr", "sldNum"]},
                    "x_emu": {"type": "integer"},
                    "y_emu": {"type": "integer"},
                    "w_emu": {"type": "integer"},
                    "h_emu": {"type": "integer"}
                  },
                  "required": ["type", "x_emu", "y_emu", "w_emu", "h_emu"]
                }
              },
              "frame": {
                "type": "object",
                "properties": {
                  "canvas":         {"$ref": "#/$defs/chromeRect"},
                  "content":        {"$ref": "#/$defs/chromeRect"},
                  "takeaway_band":  {"$ref": "#/$defs/chromeRect"},
                  "source_band":    {"$ref": "#/$defs/chromeRect"},
                  "footer_top_emu": {"type": "integer", "description": "Top of the footer chrome (min Y of visible dt/ftr/sldNum), or the bottom margin line when the layout has none."},
                  "has_footer":     {"type": "boolean"},
                  "basis":          {"type": "string", "enum": ["layout", "layout_title", "reference_layout", "slide_fallback"], "description": "Band x-range basis: own body placeholders, own title column, One Content reference, or slide margins."},
                  "fits":           {"type": "boolean", "description": "False when the band stack would overlap the title or starve the layout's content; the band is skipped at render and preflight emits chrome_band_no_fit."}
                },
                "required": ["canvas", "content", "takeaway_band", "source_band", "footer_top_emu", "has_footer", "basis", "fits"]
              }
            },
            "required": ["layout_id", "footer_regions", "frame"]
          }
        },
        "required": ["index", "id", "name", "canonical_type", "canonical_family", "asset_base", "xml_path", "content_zone", "placeholders"]
      }
    },
    "layout_index": {"type": "array", "description": "fields=index: one row per layout {id, name, tags, canonical_type, placeholders as id:type:idx strings}.", "items": {"type": "object"}},
    "layout_page": {"type": "object", "description": "Present when layouts were filtered, indexed or paged: total matches and next_cursor.", "properties": {"total": {"type": "integer"}, "next_cursor": {"type": "string"}}},
    "profile": {
      "type": "object",
      "description": "Template profile summary (cache identity = template_hash + parser_version).",
      "properties": {
        "template_hash":  {"type": "string"},
        "parser_version": {"type": "string"},
        "role_bindings":  {"type": "object", "additionalProperties": {"type": "string"}, "description": "Canonical layout role → bound layout ID."},
        "diagnostics": {
          "type": "array",
          "items": {
            "type": "object",
            "properties": {
              "code":     {"type": "string"},
              "severity": {"type": "string"},
              "message":  {"type": "string"}
            },
            "required": ["code", "severity", "message"]
          }
        }
      },
      "required": ["template_hash", "parser_version", "role_bindings"]
    },
    "findings": ` + findingEnvelopeSchema + `
  },
  "required": ["template", "aspect_ratio", "slide", "theme", "canonical_coverage", "layouts", "findings"],
  "$defs": {
    "chromeRect": {
      "type": "object",
      "properties": {
        "x_emu": {"type": "integer"},
        "y_emu": {"type": "integer"},
        "w_emu": {"type": "integer"},
        "h_emu": {"type": "integer"}
      },
      "required": ["x_emu", "y_emu", "w_emu", "h_emu"]
    }
  }
}`)

// --- apply_deck_patch ---
var outputSchemaApplyDeckPatch = json.RawMessage(`{
  "type": "object",
  "properties": {
    "patched_deck": {"type": "object", "description": "The deck after applying every operation. Same schema as generate_presentation's presentation input — feed it straight into validate_input / generate_presentation / repair_slide. Present only on success; a rejected (atomic) patch returns an error envelope instead, with no patched_deck."},
    "applied_ops": {
      "type": "array",
      "description": "One entry per operation, in request order. On a success response every entry has applied=true (the patch is atomic).",
      "items": {
        "type": "object",
        "properties": {
          "op":      {"type": "string", "enum": ["insert_slide", "remove_slide", "replace_slide", "move_slide", "duplicate_slide", "replace_field"]},
          "applied": {"type": "boolean"},
          "message": {"type": "string"}
        },
        "required": ["op", "applied"]
      }
    },
    "findings": ` + findingEnvelopeSchema + `
  },
  "required": ["patched_deck", "applied_ops", "findings"]
}`)

// outputValidationFindingSchema is one output_validation finding, shared by the
// generate-time validation list and validate_output.
const outputValidationFindingSchema = `{
        "type": "object",
        "properties": {
          "code":        {"type": "string"},
          "severity":    {"type": "string", "enum": ["blocking", "warning"]},
          "path":        {"type": "string"},
          "message":     {"type": "string"},
          "phase":       {"type": "string"},
          "validator":   {"type": "string"},
          "slide_index": {"type": "integer"},
          "source_path": {"type": "string"},
          "scope":       {"type": "string", "enum": ["source", "template", "generator"]}
        },
        "required": ["code", "severity", "message", "phase", "validator", "slide_index", "scope"]
      }`

// nextToolCallSchema is the plain next_tool_call object: a tool name and its
// args_template. Sites with their own description or a narrower required list
// keep an inline object.
const nextToolCallSchema = `{"type": "object", "properties": {"tool": {"type": "string"}, "args_template": {"type": "object"}}, "required": ["tool", "args_template"]}`

// semanticDiagnosticSchema is the semantic_diagnostic $def shared by
// compile_deck_spec and render_deck_spec.
const semanticDiagnosticSchema = `{
      "type": "object",
      "properties": {
        "code":          {"type": "string"},
        "severity":      {"type": "string", "enum": ["error", "warning", "info"]},
        "blocking":      {"type": "boolean", "description": "True exactly when severity is error."},
        "waived":        {"type": "string"},
        "symptoms":      {"type": "array", "items": {"type": "object"}, "description": "Findings this one is the cause of: {code, path?, message?}."},
        "message":       {"type": "string"},
        "path":          {"type": "string", "description": "JSON Pointer (0-based) into the spec that was sent; always resolves there and is usable in a patch."},
        "missing_path":  {"type": "string", "description": "The field the finding is about when the spec does not have it; path is then its nearest existing parent."},
        "slide_number":  {"type": "integer", "description": "1-based position in the rendered deck; absent on a deck-level finding and on one that spans slides."},
        "occurrences":   {"type": "integer", "description": "Findings with this code and cause folded into this entry, when more than one."},
        "paths":         {"type": "array", "items": {"type": "string"}, "description": "The path of each folded finding; evidence facts that differ per item are lists in this order."},
        "debug":         {"type": "object", "description": "Compiled-deck locators (raw_path); not addresses in the spec."},
        "slide_id":      {"type": "string", "description": "Stable id of that slide in a stored deck; usable in a patch path."},
        "action":        {"type": "string"},
        "recommended_edit": {"type": "object"},
        "next_tool_call": ` + nextToolCallSchema + `,
        "patch_verified": {"type": "boolean", "description": "True when next_tool_call's patch is complete as written and was applied and validated by the server: this finding is gone and nothing new blocks."},
        "evidence":      {"type": "object", "description": "A generation refusal's measurement: measured.font_pt against allowed.min_font_pt, role, viewing_mode, measurement_source and the refused paragraph text."}
      },
      "required": ["code", "message"]
    }`

// findingEnvelopeSchema is the JSON Schema fragment for a diagnostics.
// FindingEnvelope (docs/api/finding-envelope.schema.json). Surfaces that embed
// the envelope concatenate this fragment so the shape stays in one place.
const findingEnvelopeSchema = `{
      "type": "object",
      "properties": {
        "schema_version": {"type": "string"},
        "tool":           {"type": "string"},
        "subcommand":     {"type": "string"},
        "input_sha256":   {"type": "string"},
        "template":       {"type": "string"},
        "ok":             {"type": "boolean"},
        "summary":        {"type": "string"},
        "findings":       {"type": "array", "items": {"type": "object"}}
      },
      "required": ["schema_version", "tool", "subcommand", "ok", "summary", "findings"]
    }`

// --- repair_slide ---
var outputSchemaRepairSlide = json.RawMessage(`{
  "type": "object",
  "properties": {
    "patched_deck": {"type": "object"},
    "deck_id": {"type": "string", "description": "Raw presentation handle updated by this repair."},
    "changed_slides": {"type": "array", "items": {"type": "integer"}, "description": "Zero-based slide indices changed in the stored raw deck."},
    "source_deck_id": {"type": "string", "description": "Handle used as source, when supplied."},
    "semantic_source_unchanged": {"type": "boolean", "description": "True when the raw repair left the stored DeckSpec unchanged."},
    "revision": {"type": "string"},
    "applied_fixes": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "kind":            {"type": "string"},
          "applied":         {"type": "boolean"},
          "message":         {"type": "string"},
          "code":            {"type": "string"},
          "supported_kinds": {"type": "array", "items": {"type": "string"}},
          "next_tool_call": ` + nextToolCallSchema + `
        },
        "required": ["kind", "applied"]
      }
    },
    "findings": ` + findingEnvelopeSchema + `
  },
  "required": ["applied_fixes", "revision", "findings"],
  "anyOf": [{"required": ["patched_deck"]}, {"required": ["deck_id", "changed_slides"]}]
}`)

// --- repair_slides_batch ---
var outputSchemaRepairSlidesBatch = json.RawMessage(`{
  "type": "object",
  "properties": {
    "patched_deck": {"type": "object"},
    "applied_fixes": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "slide_index":     {"type": "integer"},
          "kind":            {"type": "string"},
          "applied":         {"type": "boolean"},
          "message":         {"type": "string"},
          "code":            {"type": "string"},
          "supported_kinds": {"type": "array", "items": {"type": "string"}},
          "next_tool_call": ` + nextToolCallSchema + `
        },
        "required": ["slide_index", "kind", "applied"]
      }
    },
    "findings": ` + findingEnvelopeSchema + `
  },
  "required": ["patched_deck", "applied_fixes", "findings"]
}`)

// --- auto_repair ---
// visualQAQualityModeSchema, qualityReportSchema, and visualQAResultSchema are
// shared by the auto_repair and make_deck output schemas so the two stay in
// lockstep. They describe the truth-labeled quality_mode, the requested-vs-actual
// quality report, and the opt-in visual_qa phase report.
const visualQAQualityModeSchema = `{"type": "string", "enum": ["deterministic", "deterministic+visual_qa"], "description": "Truth-label for which inspection regime ACTUALLY ran (alias of quality.actual). \"deterministic\" (default) = static + render-fit findings only, no rendering or API key. \"deterministic+visual_qa\" = the deterministic loop followed by a visual refinement phase that actually inspected slides. A requested visual-QA phase that was skipped (e.g. render tools unavailable) reports \"deterministic\" here — see quality.requested / quality.fallback_reasons for what was asked for and why it degraded."}`

const qualityEvidenceSchema = `{
  "type":"object",
  "properties":{
    "artifact_sha256":{"type":"string"}, "revision":{"type":"string"},
    "schema_valid":{"type":"boolean"}, "generated":{"type":"boolean"},
    "fit_checked":{"type":"boolean"}, "structural_valid":{"type":"boolean"},
    "pixels_rendered":{"type":"boolean"}, "visually_inspected":{"type":"boolean"},
    "inspection_backend":{"type":"string"},
    "reviewed_slide_ids":{"type":"array","items":{"type":"string"}},
    "total_slides":{"type":"integer"}, "visual_verdict":{"type":"string"},
    "approved":{"type":"boolean"}, "needs_review":{"type":"boolean"},
    "reasons":{"type":"array","items":{"type":"string"}}
  },
  "required":["schema_valid","generated","fit_checked","structural_valid","pixels_rendered","visually_inspected","reviewed_slide_ids","total_slides","approved","needs_review"]
}`

const qualityReportSchema = `{
      "type": "object",
      "description": "Requested-vs-actual quality report. Separates the inspection regime the caller asked for from the one that actually ran, so an agent never assumes vision/heuristic inspection happened when it was skipped.",
      "properties": {
        "requested":       {"type": "string", "enum": ["deterministic", "deterministic+visual_qa"], "description": "The quality mode requested, derived purely from the request (visual_qa.enabled)."},
        "actual":          {"type": "string", "enum": ["deterministic", "deterministic+visual_qa"], "description": "The quality mode that actually ran. \"deterministic+visual_qa\" only when a visual inspection (vision or heuristic) actually executed; degrades to \"deterministic\" when a requested visual-QA phase inspected no slide (e.g. render tools unavailable). quality_mode is an alias of this field."},
        "inspection_mode": {"type": "string", "enum": ["vision", "heuristic", "skipped"], "description": "Which visual-QA backend ran: vision (Claude API), heuristic (pure-Go fallback, no API key), or skipped (render tools unavailable). Omitted when visual QA was not requested."},
        "fallback_reasons": {"type": "array", "items": {"type": "string"}, "description": "Explains any divergence between requested and actual (render tools unavailable, render failure, or missing-API-key heuristic fallback). Present only when a fallback occurred."},
        "evidence": ` + qualityEvidenceSchema + `
      },
      "required": ["requested", "actual"]
}`

const visualQAResultSchema = `{
      "type": "object",
      "description": "Visual-QA phase report. Present only when visual_qa mode was requested. Records the inspection backend, per-pass thumbnail paths/findings/repairs, and optional palette audit. Any repairs applied here are also reflected in final_presentation.",
      "properties": {
        "requested":       {"type": "boolean"},
        "artifact_consistent": {"type": "boolean", "description": "True when final_presentation matches the PPTX at the response path. Each visual-repair pass is staged: applied, re-rendered, and rolled back in memory if its re-render fails, so JSON and PPTX always advance together. False ONLY in the defensive case where a re-render failed AND the in-memory repairs could not be reverted — final_presentation then reflects changes the PPTX does not, a blocking notes[] entry explains it, and the artifact must not be shipped."},
        "inspection_mode": {"type": "string", "enum": ["vision", "heuristic", "skipped"], "description": "vision = Claude vision API (ANTHROPIC_API_KEY set); heuristic = pure-Go fallback (no key); skipped = render tools unavailable, no inspection ran."},
        "inspection_complete": {"type": "boolean", "description": "False when any inspected pass had per-slide inspection failures (an API/transport/decode error in vision mode, or an undecodable thumbnail in heuristic mode). When false, an empty visual_findings list does NOT mean the deck is clean — visual QA is inconclusive and a notes[] entry explains it."},
        "failed_slide_count": {"type": "integer", "description": "Slides whose inspection failed in the last inspected pass. 0 on a fully successful or skipped inspection."},
        "model":           {"type": "string", "description": "Resolved vision model (empty in heuristic/skipped modes)."},
        "requirements": {
          "type": "object",
          "description": "Preconditions and cost of vision-backed inspection.",
          "properties": {
            "api_key_env":         {"type": "string"},
            "api_key_present":     {"type": "boolean"},
            "default_model":       {"type": "string"},
            "render_dependencies": {"type": "array", "items": {"type": "string"}},
            "render_available":    {"type": "boolean"},
            "render_missing":      {"type": "array", "items": {"type": "string"}},
            "cost_note":           {"type": "string"}
          },
          "required": ["api_key_env", "api_key_present", "default_model", "render_dependencies", "render_available", "cost_note"]
        },
        "passes": {
          "type": "array",
          "description": "Per-pass record of the render→inspect→repair iterations.",
          "items": {
            "type": "object",
            "properties": {
              "pass":            {"type": "integer"},
              "inspection_mode": {"type": "string"},
              "failed_slide_count": {"type": "integer", "description": "Slides whose inspection failed during this pass (SlideResult.Error set)."},
              "inspection_status": {"type": "string", "enum": ["complete", "partial", "failed"], "description": "complete = every slide inspected without error; partial = some failed; failed = every slide failed. When not complete, an empty visual_findings list reflects failed inspection, not a clean deck."},
              "thumbnail_paths": {"type": "array", "items": {"type": "string"}, "description": "Stable on-disk paths to the inspected thumbnails."},
              "visual_findings": {"type": "array", "items": {"type": "object"}, "description": "All visualqa.Finding objects (every severity), in slide order."},
              "proposed_repairs": {
                "type": "array",
                "items": {"type": "object", "properties": {"slide_index": {"type": "integer"}, "kind": {"type": "string"}, "category": {"type": "string"}}}
              },
              "repairs_applied": {"type": "array", "items": {"type": "string"}}
            },
            "required": ["pass", "inspection_mode", "failed_slide_count", "inspection_status", "thumbnail_paths", "visual_findings", "proposed_repairs", "repairs_applied"]
          }
        },
        "palette_audit": {
          "type": "object",
          "description": "Deterministic palette ΔE audit. Present only when visual_qa.audit_palette=true.",
          "properties": {
            "available":  {"type": "boolean"},
            "violations": {"type": "integer"},
            "findings":   {"type": "object", "description": "FindingEnvelope of RENDER.palette_drift findings."},
            "note":       {"type": "string"}
          },
          "required": ["available", "violations", "findings"]
        },
        "notes": {"type": "array", "items": {"type": "string"}, "description": "Human-readable explanations for transparent fallbacks (missing render tools, missing API key, re-render failures, rolled-back repairs, inconclusive inspections)."}
      },
      "required": ["requested", "artifact_consistent", "inspection_mode", "inspection_complete", "failed_slide_count", "requirements", "passes"]
    }`

// renderEvidenceSchema documents the render_evidence block emitted by
// score_deck / auto_repair / make_deck when the render pass that backs the
// score did not complete. Its presence is the unambiguous "not a clean pass"
// signal.
const renderEvidenceSchema = `{
      "type": "object",
      "description": "Present only when the render pass that backs the score did NOT complete (slide conversion, temp-dir creation, or generation failed). Its presence means the score and gate reflect static analysis only; an explicit RENDER_EVIDENCE_INCOMPLETE finding accompanies it.",
      "properties": {
        "complete": {"type": "boolean", "description": "False when render-time evidence is incomplete (the block is only emitted in that case)."},
        "stage":    {"type": "string", "enum": ["convert", "tempdir", "generate"], "description": "Which render stage failed."},
        "detail":   {"type": "string", "description": "Underlying error text for the failed stage."},
        "degraded": {"type": "boolean", "description": "True when the caller passed allow_degraded_scoring=true, so the incompleteness is advisory rather than blocking. The score is still labeled degraded and must not be treated as a clean pass."}
      },
      "required": ["complete"]
    }`

// outputValidationSchema documents the final structural/output validation block
// emitted by auto_repair / make_deck. A publishable / gate-passed result
// requires ran=true and valid=true.
const outputValidationSchema = `{
      "type": "object",
      "description": "Final structural/output validation of the rendered PPTX (pptx.ValidateOutputFile), run after any visual-QA re-render and regardless of degraded scoring. A gate-passed / publishable result requires ran=true and valid=true.",
      "properties": {
        "ran":      {"type": "boolean", "description": "Whether the validation suite ran."},
        "valid":    {"type": "boolean", "description": "True when the rendered PPTX has no blocking structural findings."},
        "blocking": {"type": "array", "items": {"type": "string"}, "description": "Formatted blocking findings that forced the gate open. Present only when valid=false."}
      },
      "required": ["ran", "valid"]
    }`

// loopNextStateSchema documents the resumable per-pass state block returned by
// auto_repair / make_deck (go-slide-creator-yope). Always present. completion
// labels how the convergence loop terminated so a partial/degraded result is
// never mistaken for a converged one; resume_token continues the session from
// the saved post-repair deck without repeating completed passes.
const loopNextStateSchema = `{
      "type": "object",
      "description": "Resumable per-pass state snapshot. Always present. Pass resume_token back as the resume_token argument to continue the convergence loop from the saved post-repair deck WITHOUT repeating completed passes; gate and max_passes may be overridden on that call.",
      "properties": {
        "completion":  {"type": "string", "enum": ["converged", "converged_degraded", "max_passes_exhausted", "no_progress", "render_incomplete"], "description": "How the loop terminated: 'converged' (gate met on complete evidence; not resumable), 'converged_degraded' (gate met on degraded/static-only evidence), 'max_passes_exhausted' (budget ran out with the gate unmet), 'no_progress' (a pass applied no repairs), or 'render_incomplete' (the backing render did not complete)."},
        "resumable":   {"type": "boolean", "description": "True when calling the tool again with resume_token can make further progress (every status except a clean 'converged' run)."},
        "resume_token":{"type": "string", "description": "Opaque handle to continue this session. Present whenever a checkpoint was stored (per-process, expires after 1 hour)."},
        "next_action": {"type": "string", "description": "One-line suggested next move given completion."},
        "passes_run":  {"type": "integer", "description": "Total passes run across the whole session (equals trace length)."},
        "next_pass":   {"type": "integer", "description": "Global pass index a resume would start at. Present only when resumable."},
        "max_passes":  {"type": "integer", "description": "Per-call pass budget that produced this result."},
        "artifact_path": {"type": "string", "description": "On-disk PPTX written for this checkpoint (mirrors top-level path)."},
        "remaining_findings": {
          "type": "array",
          "description": "Findings still open after the last pass, capped at 25. Empty on a converged run.",
          "items": {
            "type": "object",
            "properties": {
              "code":    {"type": "string"},
              "path":    {"type": "string"},
              "message": {"type": "string"},
              "action":  {"type": "string"}
            },
            "required": ["code"]
          }
        }
      },
      "required": ["completion", "resumable", "next_action", "passes_run", "max_passes"]
    }`

var outputSchemaAutoRepair = json.RawMessage(`{
  "type": "object",
  "properties": {
    "path":        {"type": "string", "description": "Absolute path to the final rendered PPTX. Written regardless of whether the gate ultimately passed."},
    "final_score": {"type": "integer", "description": "Overall_score of the last (post-repair) pass, in [0, 100]."},
    "score_basis": {"type": "string", "enum": ["structural"], "description": "What final_score / trace[].score measured: structural = score_deck rules over the generated deck, no pixels."},
    "gate_passed": {"type": "boolean", "description": "True iff the gate criteria were met within max_passes iterations."},
    "gate": {
      "type": "object",
      "description": "The criteria gate_passed was judged against. The defaults are score_deck's ship gate, so an unrelaxed gate_passed means the same as quality_gate.passed there; a relaxed gate makes it a loop stop signal instead.",
      "properties": {
        "min_score":                  {"type": "integer"},
        "max_p0_findings":            {"type": "integer"},
        "max_p1_findings":            {"type": "integer"},
        "require_takeaway_on_charts": {"type": "boolean"}
      }
    },
    "passes":      {"type": "integer", "description": "Number of iterations actually run (≤ max_passes)."},
    "trace": {
      "type": "array",
      "description": "Per-pass record of score, finding count, and the repairs applied DURING that pass (empty on the final converged pass).",
      "items": {
        "type": "object",
        "properties": {
          "pass":            {"type": "integer"},
          "score":           {"type": "integer"},
          "findings_count":  {"type": "integer"},
          "directives_proposed": {"type": "integer", "description": "Repair directives propose_repairs produced from this pass's findings."},
          "directives_advisory": {"type": "integer", "description": "Findings whose remedy is an authoring decision (advisory fix kinds), which no directive can execute."},
          "directives_applied":  {"type": "integer"},
          "directives_failed": {
            "type": "array",
            "description": "Directives that were submitted and refused, with the reason each gave.",
            "items": {
              "type": "object",
              "properties": {
                "kind":        {"type": "string"},
                "slide_index": {"type": "integer"},
                "code":        {"type": "string"},
                "reason":      {"type": "string"}
              },
              "required": ["kind", "slide_index", "reason"]
            }
          },
          "repairs_applied": {"type": "array", "items": {"type": "string"}}
        },
        "required": ["pass", "score", "findings_count", "directives_proposed", "directives_advisory", "directives_applied", "repairs_applied"]
      }
    },
    "gate_reasons": {
      "type": "array",
      "description": "Human-readable list of unmet gate criteria. Present only when gate_passed=false.",
      "items": {"type": "string"}
    },
    "final_presentation": {"type": "object", "description": "The full repaired deck JSON after the convergence loop (same schema as generate_presentation's presentation input). Always present on success, including zero-repair runs. Reflects any visual_qa repairs. Feed it straight back into validate_input / generate_presentation / repair_slide to continue editing without reconstructing state from the trace."},
    "next_state": ` + loopNextStateSchema + `,
    "quality_mode": ` + visualQAQualityModeSchema + `,
    "quality": ` + qualityReportSchema + `,
    "visual_qa": ` + visualQAResultSchema + `,
    "evidence_complete": {"type": "boolean", "description": "True only when the render pass that backed the score completed AND final structural output validation passed. gate_passed cannot be true on incomplete evidence unless allow_degraded_scoring was set, in which case render_evidence.degraded labels the result and evidence_complete stays false."},
    "render_evidence": ` + renderEvidenceSchema + `,
    "output_validation": ` + outputValidationSchema + `,
    "artifact_status": {"type": "string", "enum": ["generated", "generated_invalid"], "description": "State of the rendered PPTX at path: 'generated' (written and structurally valid) or 'generated_invalid' (written but failed final structural output validation). Artifact existence alone never implies publishability."},
    "content_status": {"type": "string", "enum": ["author_supplied", "exemplar_skeleton"], "description": "Content provenance. auto_repair always reports 'author_supplied' (caller-authored slides)."},
    "uses_exemplar_content": {"type": "boolean", "description": "True when slide content is pattern exemplar placeholder values rather than caller content. Always false for auto_repair."},
    "validation_status": {"type": "string", "enum": ["passed", "passed_degraded", "failed"], "description": "Folds the deterministic gate and evidence completeness: 'passed' (gate met on complete evidence), 'passed_degraded' (gate met but evidence_complete=false), or 'failed'."},
    "deterministic_ready": {"type": "boolean", "description": "Everything the engine can decide on its own: the deterministic gate and structural checks passed on complete evidence and the content is author-supplied. This is the flag the DEFAULT path can reach — publishable additionally needs a visual verdict the default path never produces. Equivalent to deterministic_blocking_reasons being empty."},
    "publishable": {"type": "boolean", "description": "Full ship-as-is flag: deterministic_ready AND a current all-slide vision inspection with an explicit approved verdict. UNREACHABLE on the default path, which renders no pixels: call render_deck_thumbnails, look at every slide, then submit_visual_review. Equivalent to blocking_reasons being empty. Gate on deterministic_ready when deciding whether the deck still needs editing."},
    "manual_review_required": {"type": "boolean", "description": "Affirmative inverse of publishable: true whenever a human or agent must review before shipping (gate failed, evidence incomplete, structurally invalid, or exemplar content)."},
    "blocking_reasons": {"type": "array", "items": {"type": "string"}, "description": "Every reason the deck is not publishable — unmet gate criteria (incl. final output validation), incomplete evidence, exemplar provenance, and the missing visual verdict. Present only when publishable=false. Superset of gate_reasons and of deterministic_blocking_reasons."},
    "deterministic_blocking_reasons": {"type": "array", "items": {"type": "string"}, "description": "blocking_reasons minus the visual-review entry: everything an agent can still fix by editing the deck. Present only when deterministic_ready=false."},
    "idempotent_replay": {"type": "boolean", "description": "True when this response was served from the idempotency cache (the caller passed an idempotency_key that matched a prior successful call)."}
  },
  "required": ["final_score", "gate_passed", "passes", "trace", "quality_mode", "quality", "final_presentation", "next_state", "evidence_complete", "artifact_status", "content_status", "uses_exemplar_content", "validation_status", "publishable", "manual_review_required"]
}`)

// --- make_deck ---
var outputSchemaMakeDeck = json.RawMessage(`{
  "type": "object",
  "properties": {
    "path":        {"type": "string", "description": "Absolute path to the final rendered PPTX. Written regardless of whether the gate passed."},
    "final_score": {"type": "integer", "description": "Headline score in [0, 100]. Forced to 0 when uses_exemplar_content=true (always, for make_deck) so placeholder copy never reads as a finished deck; the loop's deterministic score is in structural_score."},
    "score_basis": {"type": "string", "enum": ["structural"], "description": "What structural_score / trace[].score measured: structural = score_deck rules over the generated deck, no pixels."},
    "structural_score": {"type": "integer", "description": "overall_score of the last (post-repair) pass, in [0, 100]: layout / fit / structure only — it never judges the copy."},
    "content_score": {"type": "integer", "description": "Content score. 0 when the slides carry pattern exemplar placeholder content (always, for make_deck)."},
    "gate_passed": {"type": "boolean", "description": "True iff the gate criteria were met within max_repair_passes iterations AND the deck carries no exemplar content. Always false for make_deck output (gate_reasons / blocking_reasons lead with 'exemplar_content')."},
    "passes":      {"type": "integer", "description": "Number of auto_repair iterations actually run (≤ max_repair_passes)."},
    "trace": {
      "type": "array",
      "description": "Per-pass record of score, finding count, and repairs applied DURING that pass. Same shape as auto_repair.trace.",
      "items": {
        "type": "object",
        "properties": {
          "pass":            {"type": "integer"},
          "score":           {"type": "integer"},
          "findings_count":  {"type": "integer"},
          "repairs_applied": {"type": "array", "items": {"type": "string"}}
        },
        "required": ["pass", "score", "findings_count", "repairs_applied"]
      }
    },
    "gate_reasons": {
      "type": "array",
      "description": "Human-readable list of unmet gate criteria. Present only when gate_passed=false.",
      "items": {"type": "string"}
    },
    "plan": {
      "type": "object",
      "description": "Snapshot of the planner's decisions for this deck. Use slides[].slide_index to target follow-up repair_slide calls.",
      "properties": {
        "template":     {"type": "string"},
        "slide_budget": {"type": "integer"},
        "slides": {
          "type": "array",
          "items": {
            "type": "object",
            "properties": {
              "slide_index":         {"type": "integer"},
              "narrative_role":      {"type": "string", "enum": ["opening", "evidence", "comparison", "emphasis", "framework", "closing"]},
              "recommended_pattern": {"type": "string"},
              "title":               {"type": "string"}
            },
            "required": ["slide_index", "narrative_role", "recommended_pattern", "title"]
          }
        }
      },
      "required": ["template", "slide_budget", "slides"]
    },
    "final_presentation": {"type": "object", "description": "The full deck JSON the engine authored and repaired (same schema as generate_presentation's presentation input). Always present on success. Reflects any visual_qa repairs. Feed it straight back into validate_input / generate_presentation / repair_slide to continue editing without rebuilding it from the plan summary or trace."},
    "next_state": ` + loopNextStateSchema + `,
    "quality_mode": ` + visualQAQualityModeSchema + `,
    "quality": ` + qualityReportSchema + `,
    "visual_qa": ` + visualQAResultSchema + `,
    "evidence_complete": {"type": "boolean", "description": "True only when the render pass that backed the score completed AND final structural output validation passed. Mirrors auto_repair.evidence_complete."},
    "render_evidence": ` + renderEvidenceSchema + `,
    "output_validation": ` + outputValidationSchema + `,
    "artifact_status": {"type": "string", "enum": ["generated", "generated_invalid"], "description": "State of the rendered PPTX at path: 'generated' (written and structurally valid) or 'generated_invalid' (written but failed final structural output validation)."},
    "content_status": {"type": "string", "enum": ["author_supplied", "exemplar_skeleton"], "description": "Content provenance. make_deck ALWAYS reports 'exemplar_skeleton' — slides are filled with pattern exemplar placeholder values, not caller content."},
    "uses_exemplar_content": {"type": "boolean", "description": "Always true for make_deck: slide content is pattern exemplar placeholders the caller must replace before publishing."},
    "validation_status": {"type": "string", "enum": ["passed", "passed_degraded", "failed"], "description": "Folds the deterministic gate and evidence completeness: 'passed', 'passed_degraded', or 'failed'. Independent of publishability — an exemplar skeleton can have validation_status='passed' yet publishable=false."},
    "publishable": {"type": "boolean", "description": "Single authoritative ship-as-is flag. ALWAYS false for make_deck output because the content is an exemplar skeleton; replace the exemplar content (via repair_slide) before treating the deck as publishable."},
    "manual_review_required": {"type": "boolean", "description": "Affirmative inverse of publishable: always true for make_deck output (exemplar content requires review/replacement)."},
    "blocking_reasons": {"type": "array", "items": {"type": "string"}, "description": "Every reason the deck is not publishable — for make_deck this always includes the exemplar-content reason, plus any unmet gate criteria. Present only when publishable=false (always, for make_deck). Superset of gate_reasons."},
    "idempotent_replay": {"type": "boolean", "description": "True when this response was served from the idempotency cache (the caller passed an idempotency_key that matched a prior successful call)."}
  },
  "required": ["final_score", "structural_score", "gate_passed", "passes", "trace", "quality_mode", "quality", "plan", "final_presentation", "next_state", "evidence_complete", "artifact_status", "content_status", "uses_exemplar_content", "validation_status", "publishable", "manual_review_required"]
}`)

// --- table_density_guide ---
var outputSchemaTableDensityGuide = json.RawMessage(`{
  "type": "object",
  "properties": {
    "tiers": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "data_rows":    {"type": "string"},
          "font_size":    {"type": "string"},
          "max_columns":  {"type": "integer"},
          "tdr_ceiling":  {"type": "integer"},
          "notes":        {"type": "string"}
        },
        "required": ["data_rows", "font_size", "max_columns", "tdr_ceiling"]
      }
    },
    "limits": {
      "type": "object",
      "properties": {
        "max_rows":     {"type": "integer"},
        "max_columns":  {"type": "integer"},
        "min_font_pt":  {"type": "integer"},
        "split_advice": {"type": "string"}
      }
    },
    "multiline_note": {"type": "string"},
    "table_styles":   {"type": "array", "items": {"type": "object"}},
    "template":       {"type": "string"}
  },
  "required": ["tiers", "limits", "multiline_note"]
}`)

// --- resolve_theme ---
var outputSchemaResolveTheme = json.RawMessage(`{
  "type": "object",
  "properties": {
    "template":     {"type": "string"},
    "colors":       {"type": "object", "additionalProperties": {"type": "string"}, "description": "Map of scheme name → hex (e.g., {\"accent1\":\"#336699\"}). Convenient for lookups."},
    "theme_colors": {
      "type": "array",
      "description": "Same palette as colors, but in the [{name,rgb}] shape svggen-mcp's StyleSpec.theme_colors expects. Copy this array straight into render_diagram's style.theme_colors to keep native OOXML and SVG renders on the same palette.",
      "items": {
        "type": "object",
        "properties": {
          "name": {"type": "string", "description": "Scheme color name (accent1..accent6, dk1, dk2, lt1, lt2, hlink, folHlink)."},
          "rgb":  {"type": "string", "description": "Hex value with leading '#' (e.g., \"#336699\")."}
        },
        "required": ["name", "rgb"]
      }
    },
    "color_roles":  {"type": "object"},
    "fonts": {
      "type": "object",
      "properties": {
        "major": {"type": "object", "properties": {"latin": {"type": "string"}}},
        "minor": {"type": "object", "properties": {"latin": {"type": "string"}}}
      }
    },
    "resolved_for": {"type": "array", "items": {"type": "string"}},
    "unknown":      {"type": "array", "items": {"type": "object"}},
    "applied_theme_override": {
      "type": "object",
      "properties": {
        "colors":     {"type": "object", "additionalProperties": {"type": "string"}},
        "title_font": {"type": "string"},
        "body_font":  {"type": "string"}
      }
    },
    "warnings": {"type": "array", "items": {"type": "string"}}
  },
  "required": ["template", "colors", "theme_colors", "fonts"]
}`)

// --- list_template_settings ---
var outputSchemaListTemplateSettings = json.RawMessage(`{
  "type": "object",
  "properties": {
    "template":     {"type": "string"},
    "table_styles": {"type": "object"},
    "cell_styles":  {"type": "object"}
  },
  "required": ["template", "table_styles", "cell_styles"]
}`)

// --- register_template_setting ---
var outputSchemaRegisterTemplateSetting = json.RawMessage(`{
  "type": "object",
  "properties": {
    "written":  {"type": "boolean"},
    "path":     {"type": "string"},
    "template": {"type": "string"},
    "kind":     {"type": "string"},
    "name":     {"type": "string"}
  },
  "required": ["written", "path", "template", "kind", "name"]
}`)

// --- delete_template_setting ---
var outputSchemaDeleteTemplateSetting = json.RawMessage(`{
  "type": "object",
  "properties": {
    "removed":  {"type": "boolean"},
    "template": {"type": "string"},
    "kind":     {"type": "string"},
    "name":     {"type": "string"}
  },
  "required": ["removed", "template", "kind", "name"]
}`)

// --- get_capabilities ---
var outputSchemaGetCapabilities = json.RawMessage(`{
  "type": "object",
  "properties": {
    "tool":               {"type": "string", "description": "Present with output_schema: the tool asked about."},
    "output_schema":      {"description": "Present with output_schema: that tool's result schema (null when it declares none)."},
    "schema_version":     {"type": "string"},
    "skill_schema_version": {"type": "string"},
    "tool_version":       {"type": "string"},
    "changelog_url":      {"type": "string"},
    "sections_included": {"type": "array", "items": {"type": "string"}},
    "mcp_tools_available": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "name":     {"type": "string"},
          "added_in": {"type": "string"},
          "kind":     {"type": "string", "enum": ["primitive", "workflow_facade", "diagnostic"]},
          "phase":    {"type": "string", "enum": ["discovery", "plan", "vary", "render", "repair", "settings"]},
          "mutates_state":     {"type": "boolean"},
          "writes_files":      {"type": "boolean"},
          "render_dependency": {"type": "boolean"},
          "api_key_dependency": {"type": "boolean"},
          "cli_counterpart":   {"type": "string"},
          "mcp_only_reason":   {"type": "string"},
          "primitive_alternatives": {"type": "array", "items": {"type": "string"}},
          "in_core_profile":   {"type": "boolean", "description": "True when the core tool profile (--tools core) advertises this tool in tools/list. The default deckspec profile lists a subset; --tools all lists every unfolded tool. Hidden tools stay callable by name."}
        },
        "required": ["name", "added_in", "kind", "phase"]
      }
    },
    "tool_list": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "name":        {"type": "string"},
          "description": {"type": "string"}
        },
        "required": ["name", "description"]
      }
    },
    "registry": {
      "type": "object",
      "properties": {
        "charts":   {"type": "array", "items": {"type": "string"}},
        "diagrams": {"type": "array", "items": {"type": "string"}},
        "patterns": {"type": "array", "items": {"type": "string"}}
      },
      "required": ["charts", "diagrams", "patterns"]
    },
    "deprecated_fields": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "path":        {"type": "string"},
          "replacement": {"type": "string"},
          "removed_in":  {"type": "string"}
        },
        "required": ["path", "replacement", "removed_in"]
      }
    },
    "deprecations": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "path":        {"type": "string"},
          "replacement": {"type": "string"},
          "removed_in":  {"type": "string"}
        },
        "required": ["path", "replacement", "removed_in"]
      }
    },
    "features": {
      "type": "object",
      "properties": {
        "strict_fit":             {"type": "array", "items": {"type": "string"}},
        "compact_responses":      {"type": "boolean"},
        "fit_report": {
          "type": "object",
          "properties": {
            "supported":  {"type": "boolean"},
            "default_in": {"type": "object", "additionalProperties": {"type": "boolean"}}
          },
          "required": ["supported", "default_in"]
        },
        "strict_unknown_keys":    {"type": "boolean"},
        "output_validation":      {"type": "array", "items": {"type": "string"}},
        "named_patterns":         {"type": "boolean"},
        "template_settings":      {"type": "boolean"},
        "supports_inline_markup": {"type": "array", "items": {"type": "string"}},
        "supports_speaker_notes": {"type": "boolean"},
        "compose": {
          "type": "object",
          "properties": {
            "max_segments":              {"type": "integer"},
            "max_nesting_depth":         {"type": "integer"},
            "max_leaf_patterns":         {"type": "integer"},
            "directions":                {"type": "array", "items": {"type": "string"}},
            "supports_smart_compose":    {"type": "boolean"},
            "supports_nested_compose":   {"type": "boolean"},
            "supports_diagram_segments": {"type": "boolean"}
          },
          "required": ["max_segments", "max_nesting_depth", "max_leaf_patterns", "directions", "supports_smart_compose", "supports_nested_compose", "supports_diagram_segments"]
        },
        "base_dir":              {"type": "array", "items": {"type": "string"}},
        "deck_chrome": {
          "type": "object",
          "properties": {
            "supported":  {"type": "boolean"},
            "version":    {"type": "string"},
            "usage_hint": {"type": "string"}
          },
          "required": ["supported", "version", "usage_hint"]
        },
        "page_numbers": {
          "type": "object",
          "properties": {
            "supported":  {"type": "boolean"},
            "version":    {"type": "string"},
            "usage_hint": {"type": "string"}
          },
          "required": ["supported", "version", "usage_hint"]
        },
        "section_structure": {
          "type": "object",
          "properties": {
            "supported":  {"type": "boolean"},
            "version":    {"type": "string"},
            "usage_hint": {"type": "string"}
          },
          "required": ["supported", "version", "usage_hint"]
        },
        "section_crumb": {
          "type": "object",
          "properties": {
            "supported":  {"type": "boolean"},
            "version":    {"type": "string"},
            "usage_hint": {"type": "string"}
          },
          "required": ["supported", "version", "usage_hint"]
        },
        "quality_modes": {
          "type": "object",
          "description": "auto_repair / make_deck inspection regimes. default is the deterministic loop; visual_qa_opt_in marks the opt-in vision/heuristic phase.",
          "properties": {
            "default":          {"type": "string"},
            "modes":            {"type": "array", "items": {"type": "string"}},
            "visual_qa_opt_in": {"type": "boolean"},
            "version":          {"type": "string"},
            "usage_hint":       {"type": "string"}
          },
          "required": ["default", "modes", "visual_qa_opt_in", "version", "usage_hint"]
        },
        "feature_versions":       {"type": "object", "additionalProperties": {"type": "string"}}
      },
      "required": ["deck_chrome", "page_numbers", "section_structure", "section_crumb", "quality_modes"]
    },
    "runtime": {
      "type": "object",
      "properties": {
        "settings_write_enabled":  {"type": "boolean"},
        "render_available":        {"type": "boolean"},
        "render_missing_commands": {"type": "array", "items": {"type": "string"}},
        "templates_dir":           {"type": "string"},
        "output_dir":              {"type": "string"},
        "schema_fingerprint":      {"type": "string"},
        "render_cache_bytes":      {"type": "integer", "description": "Bytes the on-disk render cache currently occupies."},
        "render_cache_policy":     {"type": "string", "description": "How render artifacts are evicted: age and size bounds, swept on render."}
      },
      "required": ["settings_write_enabled", "render_available", "render_missing_commands", "templates_dir", "output_dir", "schema_fingerprint", "render_cache_bytes", "render_cache_policy"]
    },
    "vocabularies": {
      "type": "object",
      "properties": {
        "repair_fix_kinds":     {"type": "array", "items": {"type": "string"}, "description": "Fix kinds repair_slide executes."},
        "repair_fix_kind_params": {"type": "object", "additionalProperties": {"type": "string"}, "description": "Per executable fix kind: what it does and the params it takes."},
        "advisory_fix_kinds":   {"type": "array", "items": {"type": "string"}, "description": "Fix kinds a finding may name whose remedy is an authoring decision; repair_slide answers code advisory_fix_kind with guidance and executable alternatives."},
        "fit_finding_codes":    {"type": "array", "items": {"type": "string"}},
        "content_types":        {"type": "array", "items": {"type": "string"}},
        "slide_transitions":    {"type": "array", "items": {"type": "string"}},
        "transition_speeds":    {"type": "array", "items": {"type": "string"}},
        "build_animations":     {"type": "array", "items": {"type": "string"}},
        "chart_types":          {"type": "array", "items": {"type": "string"}},
        "diagram_types":        {"type": "array", "items": {"type": "string"}},
        "placeholder_aliases":  {"type": "object", "additionalProperties": {"type": "array", "items": {"type": "string"}}},
        "pattern_names":        {"type": "array", "items": {"type": "string"}},
        "pattern_aliases":      {"type": "object", "additionalProperties": {"type": "string"}}
      }
    },
    "error_codes": {"type": "array", "items": {"type": "string"}},
    "cli_only_commands": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "name":            {"type": "string"},
          "cli_only_reason": {"type": "string"}
        },
        "required": ["name", "cli_only_reason"]
      }
    }
  },
  "required": ["schema_version", "skill_schema_version", "tool_version", "changelog_url", "sections_included"]
}`)

// --- analyze_deck_rhythm ---
var outputSchemaAnalyzeDeckRhythm = json.RawMessage(`{
  "type": "object",
  "properties": {
    "per_slide": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "layout_id": {"type": "string"},
          "pane_count": {"type": "integer"},
          "visual_side": {"type": "string", "enum": ["left", "right", "top", "bottom", "full"]},
          "split_pct": {"type": "number"},
          "visual_area_share": {"type": "number", "description": "Known visual area as a fraction of content; omitted when geometry is unknown."},
          "slide_index":     {"type": "integer"},
          "pattern":         {"type": "string"},
          "density_class":   {"type": "string", "enum": ["low", "med", "high", "unknown"]},
          "density_source":  {"type": "string", "enum": ["measured", "estimated", "unknown"]},
          "density_occupancy": {"type": "number", "description": "Content load divided by available area; estimated text uses a shared reference frame."},
          "accent_role":     {"type": "string"},
          "dominant_visual": {"type": "string"},
          "motif":           {"type": "string", "description": "What the slide looks like at a glance, whatever pattern drew it: tiles, open-columns, open-list, table, chart, diagram, flow, hero-number, quote, split, text, image — or none (structural slide, hand-built shape_grid, compose)."},
          "within_slide_accent_variety": {"type": "integer"}
        },
        "required": ["slide_index", "pattern", "density_class", "dominant_visual", "motif", "within_slide_accent_variety"]
      }
    },
    "aggregates": {
      "type": "object",
      "properties": {
        "pattern_runs": {
          "type": "array",
          "items": {
            "type": "object",
            "properties": {
              "name":  {"type": "string"},
              "start": {"type": "integer"},
              "end":   {"type": "integer", "description": "Last slide index of the run (inclusive)."},
              "len":   {"type": "integer", "description": "Exhibits in the run: the parts of a continued slide (titles ending (1/2), (2/2) or (cont.)) count once."}
            },
            "required": ["name", "start", "end", "len"]
          }
        },
        "motif_runs": {
          "type": "array",
          "description": "Runs of 3+ consecutive content slides drawn in one motif, whatever patterns drew them. For chart and diagram the motif names the type (chart: bar): different charts are not a run.",
          "items": {
            "type": "object",
            "properties": {
              "motif": {"type": "string"},
              "start": {"type": "integer"},
              "end":   {"type": "integer"},
              "len":   {"type": "integer"}
            },
            "required": ["motif", "start", "end", "len"]
          }
        },
        "motif_share":    {"type": "object", "additionalProperties": {"type": "number"}, "description": "Each motif's share of the content slides (structural slides and appendix excluded)."},
        "dominant_motif": {"type": "string", "description": "Present when one motif covers more than half of a deck's content slides (4+ content slides)."},
        "longest_run":      {"type": "integer"},
        "repetition_index": {"type": "number"},
        "accent_balance":   {"type": "object", "additionalProperties": {"type": "number"}},
        "density_cv":       {"type": "number"},
        "density_distribution": {
          "type": "object",
          "properties": {
            "underfilled_cells": {"type": "integer"},
            "optimal_cells":    {"type": "integer"},
            "overflow_cells":   {"type": "integer"}
          },
          "required": ["underfilled_cells", "optimal_cells", "overflow_cells"]
        }
      },
      "required": ["pattern_runs", "motif_runs", "motif_share", "longest_run", "repetition_index", "accent_balance", "density_cv", "density_distribution"]
    },
    "recommendations": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "code":                      {"type": "string", "enum": ["break_run", "underfilled_cells", "missing_executive_summary", "missing_next_steps", "missing_sections", "evidence_missing_takeaway_or_source", "bullets_heavy", "accent_heavy_slide", "strong_accent_run", "break_motif_run", "motif_dominant", "continuation_interrupted", "component_repeated", "same_side_run", "low_visual_share_run", "takeaway_restates_title", "takeaway_heavy_deck", "layout_variety_high"], "description": "What it is about; slide_index: where to start. break_motif_run / motif_dominant / component_repeated: look-alike slides drawn by different patterns; recommended_break_patterns are of a different motif. continuation_interrupted: a slide splits a continued exhibit."},
          "slide_index":               {"type": "integer"},
          "message":                   {"type": "string"},
          "recommended_break_patterns": {"type": "array", "items": {"type": "string"}},
          "severity": {"type": "string", "enum": ["info", "review"]}
        },
        "required": ["slide_index", "message", "recommended_break_patterns"]
      }
    },
    "composition_score": {"type": "integer"}
  },
  "required": ["per_slide", "aggregates", "recommendations", "composition_score"]
}`)

// --- export_deck ---
var outputSchemaExportDeck = json.RawMessage(`{
  "type": "object",
  "properties": {
    "format": {"type": "string", "enum": ["pdf", "notes"]},
    "output_path": {"type": "string"},
    "bytes": {"type": "integer", "minimum": 0},
    "slide_count": {"type": "integer", "minimum": 0}
  },
  "required": ["format", "output_path", "bytes"]
}`)

// --- read_presentation ---
var outputSchemaReadPresentation = json.RawMessage(`{
  "type": "object",
  "properties": {
    "slide_count": {"type": "integer"},
    "slides": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "index":          {"type": "integer"},
          "layout_id":      {"type": "string"},
          "placeholders":   {"type": "array", "items": {"type": "object"}},
          "shapes":         {"type": "array", "items": {"type": "object"}},
          "pictures":       {"type": "array", "items": {"type": "object", "properties": {
            "name":         {"type": "string"},
            "alt_text":     {"type": "string"},
            "media":        {"type": "string"},
            "content_type": {"type": "string"},
            "svg_media":    {"type": "string"},
            "hyperlinks":   {"type": "array", "items": {"type": "string"}},
            "bounds":       {"type": "object"}
          }}},
          "tables":         {"type": "array", "items": {"type": "object"}},
          "speaker_notes":  {"type": "string"}
        }
      }
    }
  },
  "required": ["slide_count", "slides"]
}`)

// --- plan_deck ---
var outputSchemaPlanDeck = json.RawMessage(`{
  "type": "object",
  "properties": {
    "slides": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "slide_index":          {"type": "integer"},
          "narrative_role":       {"type": "string", "enum": ["opening", "evidence", "comparison", "emphasis", "framework", "composition", "closing"], "description": "composition: the slide the brief laid out in regions (see regions)."},
          "recommended_pattern":  {"type": "string", "description": "Pattern for this slide; empty string for the title (opening) and closing slides, which use a structural layout with no pattern, and for a composition slide, whose skeleton is a shape_grid of regions."},
          "regions":              {"type": "array", "description": "composition slides only: one entry per region of the skeleton's shape_grid, in regions order (main first).", "items": {"type": "object", "properties": {"path": {"type": "string", "description": "Where the region lives: deck_spec slides[i].regions[k] (format:\"deckspec\") or the raw skeleton's shape_grid cell path."}, "position": {"type": "string", "description": "The brief's placement: left, right, top, bottom, upper/lower left/right, centre."}, "role": {"type": "string", "enum": ["main", "supporting"]}, "kind": {"type": "string", "enum": ["chart", "stat", "kpis", "table", "timeline", "image", "text"]}, "visual": {"type": "string", "description": "The brief's own words for the visual."}, "size_pct": {"type": "number", "description": "The share the brief gave the region, when it gave one."}, "facts": {"type": "array", "items": {"type": "string"}, "description": "The brief clause that placed this region, verbatim."}}, "required": ["path", "position", "role", "kind", "visual", "facts"]}},
          "layout":               {"type": "string", "description": "Canonical layout_id for the slide: \"title\" (opening), \"closing\" (closing), \"blank-title\" (every pattern slide). Always equals skeleton.layout_id."},
          "content_seed":         {"type": "string", "description": "Hint of what belongs on the slide. When brief facts were routed here they are prefixed verbatim, joined by '; ', before an em dash and the role hint."},
          "facts":                {"type": "array", "items": {"type": "string"}, "description": "Brief facts (clauses, verbatim) routed to this slide. Quantities go to KPI / stat / chart patterns first; the options listed under one header stay on one comparison slide. Omitted when none; never set on title/closing slides. For an outline, facts[0] is the outline item."},
          "rationale":            {"type": "string"},
          "suggested_pattern":    {"type": "string", "description": "First-choice pattern (same value as recommended_pattern; kept as a separate field for the suggested_pattern / suggested_pattern_fallback / skeleton agent-facing triplet)."},
          "suggested_pattern_fallback": {"type": "string", "description": "Second-choice pattern when the suggested pattern's content shape does not fit. Drawn from alternatives[0] when available."},
          "skeleton":             {"type": "object", "description": "Partial SlideInput JSON, when available. Copy this field (not the enclosing plan record) into presentation.slides[], replace __FILL__ tokens and validate_input before generation. Some pattern fields have non-text constraints, so an unfilled skeleton is not promised to validate."},
          "predicted_cell_budgets": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "columns":          {"type": "integer"},
                "rows":             {"type": "integer"},
                "body_max_chars":   {"type": "integer"},
                "header_max_chars": {"type": "integer"}
              },
              "required": ["columns", "rows", "body_max_chars", "header_max_chars"]
            }
          },
          "predicted_findings": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "code":           {"type": "string"},
                "path":           {"type": "string"},
                "message":        {"type": "string"},
                "action":         {"type": "string"},
                "next_tool_call": {"type": "string"}
              },
              "required": ["code", "message"]
            }
          },
          "alternatives": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "pattern_name": {"type": "string"},
                "score":        {"type": "number"},
                "rationale":    {"type": "string"},
                "template_support": {"$ref": "#/$defs/template_support"}
              },
              "required": ["pattern_name", "score", "rationale"]
            }
          },
          "template_support": {"$ref": "#/$defs/template_support"}
        },
        "required": ["slide_index", "narrative_role", "recommended_pattern", "layout", "suggested_pattern", "content_seed", "rationale"]
      }
    },
    "format":       {"type": "string", "enum": ["deckspec"], "description": "Present only for format:\"deckspec\", whose response carries deck_spec and slots instead of slides and rhythm_check."},
    "deck_spec": {
      "type": "object",
      "description": "format:\"deckspec\" only: a DeckSpec draft in storyline order — {meta, slides:[{kind, title:\"__FILL__\"}]} for a flat deck, or {meta, structure:{cover, auto_agenda:true, sections:[{title, slides}], closing}} when the deck is drafted in chapters (budgets of 12+ slides, or any budget when the brief asks for an agenda or dividers; the generated agenda and one divider per section count toward the budget and are added only from room the content left, unless the brief asks for them). A brief that enumerates its slides (\"7-slide pitch: problem, solution, market size chart, …\", \"Slides: …\", numbered lines) is drafted flat, one slide per listed item in the brief's order. When the brief has backup material (asks for backup / detail, names a methodology or assumptions, has facts the body could not hold, or 3+ figures) and the budget has room after the body, the draft ends with an appendix: a last section with appendix:true (the next_steps close then ends the last body chapter instead of structure.closing) or, in a flat draft, a {kind:\"section\", title:\"Appendix\", appendix:true} divider after the close followed by the backup slides; back matter is unnumbered, left out of the agenda and exempt from the deck-rhythm run checks. meta.chrome turns page numbers on (and the section tracker for a chaptered draft); meta.date is __FILL__. Fill every slide's fields from list_slide_kinds, write action titles, then validate_deck_spec.",
      "properties": {
        "meta":      {"type": "object"},
        "slides":    {"type": "array", "items": {"type": "object", "properties": {"kind": {"type": "string"}, "title": {"type": "string"}}, "required": ["kind"]}},
        "structure": {"type": "object", "properties": {"cover": {"type": "object"}, "auto_agenda": {"type": "boolean"}, "sections": {"type": "array", "items": {"type": "object", "properties": {"title": {"type": "string"}, "slides": {"type": "array", "items": {"type": "object"}}, "appendix": {"type": "boolean", "description": "true on the back-matter section only."}}, "required": ["title", "slides"]}}, "closing": {"type": "object"}}, "required": ["sections"]}
      },
      "required": ["meta"]
    },
    "slots": {
      "type": "array",
      "description": "format:\"deckspec\" only: one entry per deck_spec slide.",
      "items": {
        "type": "object",
        "properties": {
          "slide_index": {"type": "integer"},
          "path":        {"type": "string", "description": "Where the slide lives in deck_spec: slides[i], structure.cover, structure.sections[s].slides[i] or structure.closing."},
          "slot":        {"type": "string", "enum": ["cover", "answer", "context", "problem", "highlights", "evidence", "regions", "cause", "options", "risks", "plan", "roadmap", "ask", "closing", "appendix", "backup", "methodology", "topic", "agenda"], "description": "appendix is a flat draft's appendix divider; backup and methodology are back-matter slides; regions is the one slide the brief laid out in regions (kind regions); risks is the slide for the risks the brief names; topic and agenda occur only when the brief enumerates its slides — an outline item that is none of the narrative slots, and an agenda the outline lists."},
          "kind":        {"type": "string"},
          "template_support": {"anyOf": [{"$ref": "#/$defs/template_support"}, {"type": "object", "properties": {"status": {"const": "unknown"}, "reasons": {"type": "array", "items": {"type": "string"}}}, "required": ["status", "reasons"]}], "description": "Feasibility for this DeckSpec slot's current composition, or unknown when it depends on authoring. Included for named and private templates."},
          "section":     {"type": "string", "description": "The chapter the slide belongs to, for a chaptered draft."},
          "guidance":    {"type": "string", "description": "What the slide must argue."},
          "facts":       {"type": "array", "items": {"type": "string"}, "description": "Brief facts (verbatim) routed to this slot. Every clause of the brief after its topic is in one slot's facts or in unplaced_facts; the cover slot carries the topic and the source the brief names (also set as meta.source). A list the brief itemises under a header (\"three options: a, b, c\") stays on one slot, and a series written as a list of values on one chart slot. For an outline, facts[0] is the outline item."},
          "appendix":    {"type": "boolean", "description": "true for back-matter slots (appendix divider, backup slides): reference pages after the close, outside the deck-rhythm checks."},
          "regions":     {"type": "array", "description": "regions slot only: each drafted region's path, position, role, kind and facts.", "items": {"type": "object", "properties": {"path": {"type": "string", "description": "Where the region lives: deck_spec slides[i].regions[k] (format:\"deckspec\") or the raw skeleton's shape_grid cell path."}, "position": {"type": "string", "description": "The brief's placement: left, right, top, bottom, upper/lower left/right, centre."}, "role": {"type": "string", "enum": ["main", "supporting"]}, "kind": {"type": "string", "enum": ["chart", "stat", "kpis", "table", "timeline", "image", "text"]}, "visual": {"type": "string", "description": "The brief's own words for the visual."}, "size_pct": {"type": "number", "description": "The share the brief gave the region, when it gave one."}, "facts": {"type": "array", "items": {"type": "string"}, "description": "The brief clause that placed this region, verbatim."}}, "required": ["path", "position", "role", "kind", "visual", "facts"]}}
        },
        "required": ["slide_index", "path", "slot", "kind", "guidance"]
      }
    },
    "budget_note":  {"type": "string", "description": "Always present. One line on how the budget was spent (\"Planned 8 of 8 slides: 7 content, 1 structural (cover). Nothing was cut.\"), then why the plan is shorter or longer than slide_budget when it is, and how many facts are unplaced."},
    "budget": {
      "type": "object",
      "description": "Always present: how the plan spent the slide budget. Content slides are counted first: an agenda and section dividers are planned only at 12+ slides or when the brief asks for them. An enumerated outline is kept whole, so planned can exceed requested.",
      "properties": {
        "requested":         {"type": "integer", "description": "The budget planned to (same as slide_budget)."},
        "planned":           {"type": "integer", "description": "Rendered length of the plan, generated agenda and dividers included."},
        "content":           {"type": "integer", "description": "Slides that carry the brief's argument."},
        "structural":        {"type": "integer", "description": "Slides that only frame it."},
        "structural_slides": {"type": "array", "items": {"type": "string"}, "description": "Each structural slide: cover / title, agenda, \"divider: <section>\", appendix divider, closing (the raw plan's pattern-less closing page)."},
        "cut":               {"type": "array", "description": "What the budget left out, [] when nothing.", "items": {"type": "object", "properties": {"what": {"type": "string"}, "reason": {"type": "string"}}, "required": ["what", "reason"]}}
      },
      "required": ["requested", "planned", "content", "structural", "structural_slides", "cut"]
    },
    "constraints": {
      "type": "array",
      "description": "Instructions about the deck itself that the brief states, lifted out before facts are read so they reach no slide. Present only when the brief states one. slide_count sets the budget when slide_budget is not passed; audience fills meta.audience when the audience argument is not passed; structure permits (or rules out) an agenda and dividers; template and duration are reported only — pass the template as the template argument.",
      "items": {
        "type": "object",
        "properties": {
          "kind":  {"type": "string", "enum": ["slide_count", "template", "audience", "duration", "structure"]},
          "text":  {"type": "string", "description": "The brief's own words."},
          "value": {"type": "string", "description": "slide_count: \"8\" or \"9-10\"; template: the name; audience: who; duration: minutes; structure: agenda, dividers, no agenda, no dividers (comma-separated)."}
        },
        "required": ["kind", "text"]
      }
    },
    "unsupported_regions": {"type": "array", "description": "Same-slide region requirements the plan could not draft as asked — a visual no region kind draws (drafted as a text region) or positions outside the supported arrangements (no regions slide; the clauses stay in the brief's facts) — with the reason. Present only when there is one.", "items": {"type": "object", "properties": {"text": {"type": "string"}, "reason": {"type": "string"}}, "required": ["text", "reason"]}},
    "brief":        {"type": "string"},
    "slide_budget":  {"type": "integer", "description": "The budget planned to: the slide_budget argument, else the slide count the brief states (the upper end of a range), else 10."},
    "unplaced_facts": {"type": "array", "items": {"type": "string"}, "description": "Brief clauses no slide had room for (always present; [] when all placed). Every clause of the brief after its topic — amounts, dates, names, risks, asks — is on a slide's facts or here; deck instructions are in constraints instead. Add slides or fold these into existing slides — they are not on any content seed."},
    "template":      {"type": "string", "description": "Echo of the template name the plan was vetted against (the 'template' argument). Present only when template context was supplied."},
    "rhythm_check": {
      "type": "object",
      "properties": {
        "longest_pattern_run": {"type": "integer"},
        "has_emphasis":        {"type": "boolean"},
        "emphasis_count":      {"type": "integer"},
        "pattern_variety":     {"type": "integer"},
        "repeated_families":   {"type": "array", "items": {"type": "string"}, "description": "Pattern families the plan still uses more than twice, with their counts (\"comparison-2col x3\"). The planner caps repeats, but a role with few candidate patterns — four comparison slots in a 20-slide deck — cannot always be given something else. Present only when a family is over the cap: treat each as a slide to re-think or a slide to cut."}
      },
      "required": ["longest_pattern_run", "has_emphasis", "emphasis_count", "pattern_variety"]
    },
    "response_fingerprint": {"type": "string", "description": "Lowercase sha256 hex (64 chars) over the canonical JSON of this response (with the field zeroed). Use as cache key / drift detector."}
  },
  "required": ["brief", "slide_budget", "unplaced_facts", "budget", "budget_note"],
  "$defs": {
    "template_support": {
      "type": "object",
      "description": "Per-pattern feasibility for the template passed in the 'template' argument. Present only when template context was supplied. The recommended pattern is never left unsupported when a supported alternative exists — it is swapped during planning. Computed by the same shared helper recommend_visual uses, so the two tools agree for identical template constraints.",
      "properties": {
        "status":          {"type": "string", "enum": ["supported", "risky", "unsupported"], "description": "supported = the template natively covers the needed layout/capability; risky = producible only via a synthesised/derived layout or close to a capacity/content-zone limit; unsupported = requires an absent canonical/derivable layout."},
        "reasons":         {"type": "array", "items": {"type": "string"}, "description": "Why the status applies: which layouts cover the candidate, what is synthesised, which capacity/content-zone constraint bites, or what is missing."},
        "required_layout": {"type": "string", "description": "Feasibility label for the canonical layout or derivable capability the pattern needs (e.g. \"grid base\"); not necessarily a valid slide.layout_id or semantic meta.required_layouts value. Omitted when there is no specific requirement."}
      },
      "required": ["status"]
    }
  }
}`)

// --- submit_visual_review ---
var outputSchemaSubmitVisualReview = json.RawMessage(`{
  "type": "object",
  "properties": {
    "ok":               {"type": "boolean"},
    "status":           {"type": "string", "enum": ["visually_reviewed_current_revision", "visually_reviewed_preview_only", "reviewed_unverified_images", "reviewed_deterministic_blockers", "draft_needs_visual_review"], "description": "visually_reviewed_current_revision only when evidence.approved (every slide approved, no P0/P1 finding, structurally valid artifact) AND image_verification.status is verified AND the deterministic gate of the render that wrote this artifact (when this server rendered it) passed. reviewed_unverified_images: the review approves the deck but its images could not be matched against this artifact's own render — not a completion status. reviewed_deterministic_blockers: the review would complete, but render_deck_spec reported deterministic blockers for this artifact (see blocking_reasons) — not a completion status."},
    "publishable":      {"type": "boolean", "description": "False for dry-run previews. For saved artifacts with a known deterministic gate, true only when that gate passed and status is visually_reviewed_current_revision."},
    "preview_only":     {"type": "boolean", "description": "True when the reviewed artifact is a dry-run preview."},
    "delivery_advice":   {"type": "object", "properties": {"code": {"enum": ["save_preview", "chart_data_not_editable"]}, "message": {"type": "string"}, "slide_indices": {"type": "array", "items": {"type": "integer"}, "description": "Affected 0-based slide indices."}}, "required": ["code", "message"]},
    "next_tool_call":   ` + nextToolCallSchema + `,
    "blocking_reasons": {"type": "array", "items": {"type": "string"}, "description": "The artifact's deterministic blocking reasons from render_deck_spec, when any. Fix them, re-render and review the new revision."},
    "verdict":          {"type": "string", "enum": ["approved", "changes_requested", "inconclusive"]},
    "reviewer":         {"type": "string", "enum": ["host", "manual"]},
    "pptx_path":        {"type": "string"},
    "artifact_sha256":  {"type": "string"},
    "revision":         {"type": "string", "description": "Current revision the review is bound to: the authoring-manifest revision when one exists for this artifact, else the artifact sha256."},
    "total_slides":     {"type": "integer"},
    "evidence":         {"type": "object", "description": "Quality evidence (schema_valid, generated, fit_checked, structural_valid, pixels_rendered, visually_inspected, inspection_backend=host|manual, reviewed_slide_ids, total_slides, visual_verdict, approved, needs_review, reasons)."},
    "review":           {"type": "object", "description": "The validated ReviewRecord (artifact_sha256, revision, backend, slides[{index, role, image_path, image_sha256}], findings[], verdict)."},
    "manifest_path":    {"type": "string"},
    "manifest_updated": {"type": "boolean", "description": "True when <pptx_path>.authoring.json existed for this artifact and its visual_evidence was updated."},
    "notes":            {"type": "array", "items": {"type": "string"}},
    "image_verification": {
      "type": "object",
      "description": "Whether the submitted images are this artifact's own rendered pixels. Each slide's pixel hash is compared against the renders this server produced for this exact PPTX (every cached density counts).",
      "properties": {
        "status":          {"type": "string", "enum": ["verified", "unverifiable"], "description": "verified: every slide matched this artifact's render for that index. unverifiable: this server has no render of the artifact to compare against — render it with render_deck_thumbnails and resubmit."},
        "method":          {"type": "string"},
        "verified_slides": {"type": "integer"},
        "total_slides":    {"type": "integer"},
        "reasons":         {"type": "array", "items": {"type": "string"}},
        "how_to_verify":   {"type": "string"}
      },
      "required": ["status", "method", "verified_slides", "total_slides"]
    }
  },
  "required": ["ok", "status", "verdict", "reviewer", "artifact_sha256", "revision", "total_slides", "evidence", "review", "manifest_updated", "image_verification"]
}`)

// --- validate_presentation_output ---
var outputSchemaValidateOutput = json.RawMessage(`{
  "type": "object",
  "properties": {
    "is_valid":  {"type": "boolean"},
    "file_path": {"type": "string"},
    "summary":   {"type": "string"},
    "findings": {
      "type": "array",
      "items": ` + outputValidationFindingSchema + `
    }
  },
  "required": ["is_valid", "file_path", "summary"]
}`)

// --- get_started ---
var outputSchemaGetStarted = json.RawMessage(`{
  "type": "object",
  "properties": {
    "tool_detail": {"type": "object", "description": "The whole response when tool was given: that tool's full description and input schema, which the default profile's tools/list abridges.", "properties": {"tool": {"type": "string"}, "description": {"type": "string"}, "input_schema": {"type": "object"}, "listed": {"type": "boolean", "description": "Whether this server's tools/list carries the tool."}, "note": {"type": "string"}}, "required": ["tool", "description", "input_schema", "listed"]},
    "task":            {"type": "string"},
    "task_warning":    {"type": "string", "description": "Present when the requested task was not recognised: the response still carries the brief workflow, and this names the task asked for and the valid ones."},
    "skill_schema_version": {"type": "string"},
    "skill_warning": {"type": "string", "description": "Present when skill_version supplied by the caller is older than the server's skill_schema_version."},
    "available_tasks": {"type": "array", "items": {"type": "string"}},
    "fast_path": {
      "type": "object",
      "description": "The recommended path for this task (brief: the DeckSpec path ending in render_deck_spec; revise: auto_repair). Present only for tasks that have one; omitted for validate-only. Reach for this before the manual sequence.",
      "properties": {
        "tool":          {"type": "string", "description": "The key tool of the fast path (render_deck_spec for brief, auto_repair for revise)."},
        "when_to_call":  {"type": "string", "description": "When to use the fast path versus dropping to the manual sequence."},
        "steps": {
          "type": "array",
          "description": "Ordered call chain around tool (brief: list_slide_kinds → validate_deck_spec → render_deck_spec → render_deck_thumbnails). Omitted when the fast path is a single call.",
          "items": {
            "type": "object",
            "properties": {
              "tool":          {"type": "string"},
              "when_to_call":  {"type": "string"},
              "args_template": {"type": "object", "description": "Arguments worth sending with this step: token-relevant projections (fields:\"compact\"), the flags a gate is weak without (fit_report), and \"<…>\" placeholders naming where a path or hash comes from."}
            },
            "required": ["tool", "when_to_call"]
          }
        },
        "falls_back_to": {"type": "array", "items": {"type": "string"}, "description": "The manual primitive tool names (this response's sequence) the facade collapses into one call."}
      },
      "required": ["tool", "when_to_call", "falls_back_to"]
    },
    "sequence": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "tool":         {"type": "string"},
          "when_to_call": {"type": "string"}
        },
        "required": ["tool", "when_to_call"]
      }
    },
    "raw_sequence": {
      "type": "array",
      "description": "task=brief only: the raw PresentationInput chain (recommend_visual → validate_input → generate_presentation → render/inspect), for features the DeckSpec path cannot express. For brief, sequence is the DeckSpec path and fast_path.falls_back_to mirrors this list.",
      "items": {
        "type": "object",
        "properties": {
          "tool":         {"type": "string"},
          "when_to_call": {"type": "string"}
        },
        "required": ["tool", "when_to_call"]
      }
    },
    "notes": {"type": "array", "items": {"type": "string"}},
    "template": {"type": "object", "description": "brief with template: layout_map (paste as meta.layout_map), brand_risks."},
    "hidden_tools": {"type": "object", "description": "Tools this response mentions that the active profile's tools/list does not carry: callable by name, not listed.", "properties": {"names": {"type": "array", "items": {"type": "string"}}, "note": {"type": "string"}}, "required": ["names", "note"]},
    "quality_workflow": {"type": "string", "description": "The server's MCP instructions text (5-step quality workflow), echoed when verbose=true."},
    "runtime": {"type": "object", "properties": {
      "render_available": {"type": "boolean"},
      "missing_commands": {"type": "array", "items": {"type": "string"}},
      "templates_dir": {"type": "string"},
      "output_dir": {"type": "string"},
      "settings_write_enabled": {"type": "boolean"}
    }, "required": ["render_available", "templates_dir", "output_dir", "settings_write_enabled"]},
    "completion_protocol": {
      "type": "object",
      "properties": {
        "draft_status": {"type": "string"},
        "complete_status": {"type": "string"},
        "rule": {"type": "string"}
      },
      "required": ["draft_status", "complete_status", "rule"]
    }
  },
  "anyOf": [
    {"required": ["task", "skill_schema_version", "sequence", "available_tasks", "completion_protocol", "runtime"]},
    {"required": ["tool_detail"]}
  ]
}`)

// --- get_input_schema ---
var outputSchemaGetInputSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "digest":       {"type": "string"},
    "not_modified": {"type": "boolean"},
    "schema":       {"type": "object"}
  },
  "required": ["digest"]
}`)

// --- propose_repairs ---
var outputSchemaProposeRepairs = json.RawMessage(`{
  "type": "object",
  "properties": {
    "slides": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "slide_index":   {"type": "integer"},
          "finding_count": {"type": "integer"},
          "directives": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "kind":   {"type": "string"},
                "params": {"type": "object"},
                "rank":   {"type": "integer"},
                "target": {"type": "object"},
                "preconditions": {"type": "object"},
                "expected_improvement": {"type": "string"},
                "semantic_impact": {"type": "string"},
                "source": {
                  "type": "object",
                  "properties": {
                    "type":     {"type": "string", "enum": ["fit", "visual"]},
                    "code":     {"type": "string"},
                    "category": {"type": "string"},
                    "severity": {"type": "string"},
                    "action":   {"type": "string"},
                    "path":     {"type": "string"},
                    "message":  {"type": "string"}
                  },
                  "required": ["type"]
                },
                "tool_call": {
                  "type": "object",
                  "properties": {
                    "tool":          {"type": "string"},
                    "args_template": {"type": "object"}
                  },
                  "required": ["tool", "args_template"]
                }
              },
              "required": ["kind", "rank", "target", "preconditions", "expected_improvement", "semantic_impact", "source"]
            }
          },
          "batch_tool_call": {
            "type": "object",
            "properties": {
              "tool":          {"type": "string"},
              "args_template": {"type": "object"}
            },
            "required": ["tool", "args_template"]
          }
        },
        "required": ["slide_index", "finding_count", "directives"]
      }
    },
    "advisory": {
      "type": "array",
      "description": "Findings whose fix kind is a registered advisory: repair_slide cannot execute it, but guidance and executable alternatives are supplied. On a clean deck most findings land here.",
      "items": {
        "type": "object",
        "properties": {
          "reason":       {"type": "string", "description": "advisory_fix_kind:<kind>"},
          "kind":         {"type": "string"},
          "guidance":     {"type": "string", "description": "What the agent or author has to decide."},
          "alternatives": {"type": "array", "items": {"type": "string"}, "description": "Executable fix kinds that address the same defect."},
          "code":         {"type": "string"},
          "slide_index":  {"type": "integer"},
          "path":         {"type": "string"},
          "message":      {"type": "string"},
          "params":       {"type": "object", "additionalProperties": true}
        },
        "required": ["reason", "kind", "guidance"]
      }
    },
    "unmapped": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "reason":      {"type": "string"},
          "code":        {"type": "string"},
          "category":    {"type": "string"},
          "slide_index": {"type": "integer"},
          "path":        {"type": "string"},
          "message":     {"type": "string"}
        },
        "required": ["reason"]
      }
    },
    "summary": {
      "type": "object",
      "properties": {
        "total_findings":    {"type": "integer"},
        "mapped_findings":   {"type": "integer"},
        "advisory_findings": {"type": "integer"},
        "unmapped_findings": {"type": "integer"},
        "total_directives": {"type": "integer"},
        "slides_affected":   {"type": "integer"}
      },
      "required": ["total_findings", "mapped_findings", "advisory_findings", "unmapped_findings", "total_directives", "slides_affected"]
    }
  },
  "required": ["slides", "summary"]
}`)

// --- audit_palette ---
// region describes one sampled pic/shape rectangle; theme_matches compare
// material picture chromas against theme accents and tints. Pair comparison is
// opt-in. findings projects every threshold violation into the shared
// FindingEnvelope so agents can branch on findings.ok.
var outputSchemaAuditPalette = json.RawMessage(`{
  "type": "object",
  "properties": {
    "pptx":                {"type": "string"},
    "mode":                {"type": "string", "enum": ["theme", "pair", "both"]},
    "slide_count":         {"type": "integer"},
    "max_delta_e_allowed": {"type": "number", "description": "ΔE threshold a (pic, shape) pair must not exceed."},
    "max_theme_delta_e_allowed": {"type": "number", "description": "ΔE threshold a picture chroma must not exceed from its nearest theme accent or tint."},
    "chroma_min":          {"type": "integer"},
    "density":             {"type": "integer"},
    "violations":          {"type": "integer", "description": "Number of selected comparisons whose ΔE exceeded their threshold across all slides."},
    "pair_violations":     {"type": "integer"},
    "theme_violations":    {"type": "integer"},
    "slides": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "index":       {"type": "integer", "description": "1-based slide index."},
          "pic_count":   {"type": "integer"},
          "shape_count": {"type": "integer"},
          "pair_count":  {"type": "integer"},
          "max_delta_e": {"type": "number", "description": "Largest ΔE among this slide's pairs."},
          "theme_match_count": {"type": "integer"},
          "max_theme_delta_e": {"type": "number"},
          "theme_matches": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "slide": {"type": "integer"},
                "pic": {"$ref": "#/$defs/audit_region"},
                "hex": {"type": "string"},
                "pixel_count": {"type": "integer"},
                "nearest_scheme_color": {"type": "string"},
                "nearest_tint": {"type": "integer"},
                "nearest_hex": {"type": "string"},
                "delta_e": {"type": "number"},
                "pass": {"type": "boolean"}
              },
              "required": ["slide", "pic", "hex", "pixel_count", "nearest_scheme_color", "nearest_tint", "nearest_hex", "delta_e", "pass"]
            }
          },
          "pairs": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "slide":   {"type": "integer"},
                "pic":     {"$ref": "#/$defs/audit_region"},
                "shape":   {"$ref": "#/$defs/audit_region"},
                "delta_e": {"type": "number"},
                "pass":    {"type": "boolean", "description": "True when delta_e <= max_delta_e_allowed."}
              },
              "required": ["slide", "pic", "shape", "delta_e", "pass"]
            }
          }
        },
        "required": ["index", "pic_count", "shape_count", "pair_count"]
      }
    },
    "findings": ` + findingEnvelopeSchema + `
  },
  "required": ["pptx", "slide_count", "violations", "findings"],
  "$defs": {
    "audit_region": {
      "type": "object",
      "properties": {
        "kind":         {"type": "string", "enum": ["pic", "shape"]},
        "name":         {"type": "string"},
        "bounds_emu":   {"type": "array", "items": {"type": "integer"}, "minItems": 4, "maxItems": 4},
        "bounds_px":    {"type": "array", "items": {"type": "integer"}, "minItems": 4, "maxItems": 4},
        "dominant_hex": {"type": "string"},
        "r":            {"type": "integer"},
        "g":            {"type": "integer"},
        "b":            {"type": "integer"},
        "pixel_count":  {"type": "integer"},
        "declared_hex": {"type": "string", "description": "Explicit srgbClr or schemeClr indirection for shape regions; blank for pics."}
      },
      "required": ["kind", "dominant_hex", "pixel_count"]
    }
  }
}`)

// --- semantic compiler tools (compact DeckSpec authoring) ---

// semanticDiagnostic shape, reused across compile/render results.
var outputSchemaValidateDeckSpec = json.RawMessage(`{
  "type": "object",
  "description": "The shared finding envelope produced by validating a semantic DeckSpec.",
  "properties": {
    "schema_version": {"type": "string"},
    "tool":           {"type": "string"},
    "subcommand":     {"type": "string"},
    "input_sha256":   {"type": "string"},
    "template":       {"type": "string", "description": "Template the findings were measured on."},
    "template_source": {"type": "string", "description": "What chose it: template argument (which overrides meta.template for the call), meta.template, deck_id or archetype default."},
    "warnings":       {"type": "array", "items": {"type": "string"}, "description": "Call-level notes, e.g. an unpinned template."},
    "waivers":        {"type": "array", "items": {"type": "object"}, "description": "Waived storyline findings: {code, reason, source, findings}."},
    "template_results": {"type": "array", "description": "templates: the spec's verdict on each listed template. findings are that template's errors and warnings; notes are counted in summary.", "items": {"type": "object", "properties": {"template": {"type": "string"}, "ok": {"type": "boolean"}, "summary": {"type": "string"}, "findings": {"type": "array", "items": {"type": "object", "properties": {"code": {"type": "string"}, "severity": {"type": "string"}, "path": {"type": "string"}, "slide_number": {"type": "integer"}, "occurrences": {"type": "integer"}, "message": {"type": "string"}}, "required": ["code", "severity", "path", "message"]}}}, "required": ["template", "ok", "summary"]}},
    "ok":             {"type": "boolean", "description": "True when no finding blocks."},
    "deck_id":        {"type": "string", "description": "Stored DeckSpec handle for subsequent semantic patch or analysis calls."},
    "stored":         {"type": "boolean", "description": "True when deck_id now holds the spec this call acted on. False for dry_run and an unparseable spec: the stored deck is then unchanged."},
    "revision":       {"type": "integer", "description": "Number of the stored spec revision, starting at 1."},
    "changed_slides": {"type": "array", "items": {"type": "integer"}, "description": "Always present. Zero-based slides that look different from the stored revision the call started from."},
    "slide_changes":  {"type": "array", "description": "Every affected slide with its change class; unchanged slides are not listed.", "items": {"type": "object", "properties": {"id": {"type": "string"}, "index": {"type": "integer"}, "slide_number": {"type": "integer"}, "was_index": {"type": "integer"}, "change": {"type": "string", "enum": ["edited", "inserted", "restyled", "moved", "renumbered", "notes_only", "same_look", "removed"]}}, "required": ["change"]}},
    "spec":           {"type": "object", "description": "read:\"spec\": the stored DeckSpec, slide ids included."},
    "slide":          {"type": "object", "description": "read:<slide id or index>: that stored slide."},
    "slide_ref":      {"type": "object", "description": "Where the read slide sits: id, index, slide_number, kind."},
    "hits":           {"type": "array", "description": "find: occurrences of the query (first 100).", "items": {"type": "object", "properties": {"path": {"type": "string", "description": "JSON Pointer usable in a patch."}, "slide_id": {"type": "string"}, "index": {"type": "integer"}, "excerpt": {"type": "string"}, "skipped": {"type": "string", "description": "Why replace left this hit alone."}}, "required": ["path", "excerpt"]}},
    "hit_count":      {"type": "integer", "description": "find: total occurrences."},
    "diff":           {"type": "object", "description": "read:\"diff:A..B\": how revision to differs from revision from. changes[] rows are slide_changes rows (indices of to; a removed slide has only was_index); an edited slide also lists the top-level fields that differ. changed_slides holds the indices that look different.", "properties": {"from": {"type": "integer"}, "to": {"type": "integer"}, "changes": {"type": "array", "items": {"type": "object"}}}, "required": ["from", "to", "changes"]},
    "revisions":      {"type": "array", "description": "read:\"history\": kept revisions, oldest first.", "items": {"type": "object", "properties": {"revision": {"type": "integer"}, "time": {"type": "string"}, "tool": {"type": "string"}, "note": {"type": "string"}, "changes": {"type": "array", "items": {"type": "object"}}}, "required": ["revision", "time", "changes"]}},
    "slides":         {"type": "array", "description": "read:\"history\": each current slide with the last revision that changed it.", "items": {"type": "object", "properties": {"id": {"type": "string"}, "index": {"type": "integer"}, "slide_number": {"type": "integer"}, "kind": {"type": "string"}, "title": {"type": "string"}, "last_changed": {"type": "integer"}, "last_change": {"type": "string"}}, "required": ["index", "slide_number", "last_changed", "last_change"]}},
    "summary":        {"type": "string"},
    "findings": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "id":       {"type": "string"},
          "code":     {"type": "string", "description": "Namespaced finding code."},
          "severity": {"type": "string", "enum": ["error", "warning", "info"]},
          "blocking": {"type": "boolean", "description": "True exactly when severity is error."},
          "path":     {"type": "string", "description": "JSON Pointer (0-based) into the spec that was sent; always resolves there and is usable in a patch."},
          "missing_path": {"type": "string", "description": "The field the finding is about when the spec does not have it; path is then its nearest existing parent."},
          "slide_number": {"type": "integer", "description": "1-based position in the rendered deck; absent on a deck-level finding and on one that spans slides."},
          "occurrences": {"type": "integer", "description": "Findings with this code and cause folded into this entry, when more than one."},
          "paths":    {"type": "array", "items": {"type": "string"}, "description": "The path of each folded finding; evidence facts that differ per item (measured) are lists in this order."},
          "message":  {"type": "string"},
          "evidence": {"type": "object", "description": "Facts: measured / allowed, slide_id, waived (reason), symptoms[] (findings this one is the cause of), caused_by (the dropped key this finding follows from), placeholder (the registered marker)."},
          "debug":    {"type": "object", "description": "Compiled-deck locators (raw_path, cell_path); not addresses in the spec."},
          "remediation": {"type": "object", "description": "primary {action, params}: what to do and the budgets it must meet (max_chars, max_words, max_boxes, max_items, min_items, max_rows, did_you_mean), a list in the order of paths when they differ per item. Facts only; the patch is in next_tool_call."},
          "next_tool_call": {"type": "object", "description": "The validate_deck_spec patch that resolves the finding, a discovery call, or describe_finding on a blocking finding with no remedy of its own. A patch value written as <instruction> is for the author to write.", "properties": {"tool": {"type": "string"}, "args_template": {"type": "object"}}, "required": ["tool", "args_template"]},
          "patch_verified": {"type": "boolean", "description": "True when next_tool_call's patch is complete as written and the server applied it to the spec and validated the result: this finding is gone and nothing new blocks. Never false: a complete patch that does not do that is not offered."}
        },
        "required": ["id", "code", "severity", "message"]
      }
    }
  },
  "required": ["schema_version", "tool", "subcommand", "ok", "summary", "findings"]
}`)

var outputSchemaCompileDeckSpec = json.RawMessage(`{
  "type": "object",
  "properties": {
    "ok":          {"type": "boolean", "description": "True when the spec compiled without a blocking error."},
    "slide_count": {"type": "integer"},
    "template":    {"type": "string", "description": "The resolved template of the compiled deck."},
    "warnings":    {"type": "array", "items": {"type": "string"}},
    "diagnostics": {"type": "array", "items": {"$ref": "#/$defs/semantic_diagnostic"}},
    "compiled_json": {"type": "object", "description": "Full compiled raw PresentationInput; present only when include_compiled_json=true."},
    "error":       {"type": "string", "description": "Blocking failure reason when ok=false."}
  },
  "required": ["ok"],
  "$defs": {
    "semantic_diagnostic": ` + semanticDiagnosticSchema + `
  }
}`)

var outputSchemaRenderDeckSpec = json.RawMessage(`{
  "type": "object",
  "properties": {
    "ok":              {"type": "boolean"},
    "success":         {"type": "boolean", "description": "True when the .pptx artifact was written (mirrors ok)."},
    "deck_id":         {"type": "string", "description": "Stored DeckSpec handle for subsequent semantic patch or analysis calls."},
    "stored":         {"type": "boolean", "description": "True when deck_id now holds the spec this call acted on. False for dry_run and a patched render that was refused: the stored deck is then unchanged."},
    "revision":       {"type": "integer", "description": "Number of the stored spec revision, starting at 1."},
    "changed_slides": {"type": "array", "items": {"type": "integer"}, "description": "Always present. Zero-based slides that render differently from the last rendered revision, so every slide on a first render."},
    "slide_changes":  {"type": "array", "description": "Every affected slide with its change class; unchanged slides are not listed.", "items": {"type": "object", "properties": {"id": {"type": "string"}, "index": {"type": "integer"}, "slide_number": {"type": "integer"}, "was_index": {"type": "integer"}, "change": {"type": "string", "enum": ["edited", "inserted", "restyled", "moved", "renumbered", "notes_only", "same_look", "removed"]}}, "required": ["change"]}},
    "slides":          {"type": "array", "description": "Table of contents: every slide's id, index and slide_number. Left out of a compact patch render, where slide_changes names every slide whose index moved.", "items": {"type": "object", "properties": {"id": {"type": "string"}, "index": {"type": "integer"}, "slide_number": {"type": "integer"}, "kind": {"type": "string"}}, "required": ["index", "slide_number"]}},
    "chart_exhibits": {"type": "array", "description": "Chart exhibit evidence from the published PowerPoint. slide_index is the zero-based physical slide. edit_data is true when a native chart has a linked embedded Excel workbook.", "items": {"type": "object", "properties": {"slide_index": {"type": "integer", "minimum": 0}, "format": {"type": "string", "enum": ["native_chart", "picture", "composed_shapes", "unknown"]}, "edit_data": {"type": "boolean"}}, "required": ["slide_index", "format", "edit_data"]}},
    "diagnostics_omitted": {"type": "integer", "description": "Compact patch render: non-blocking diagnostics on unchanged slides that were left out; verbose:true returns them."},
    "pptx_path":       {"type": "string", "description": "Path to the rendered .pptx artifact. Defaults to a slug of meta.title plus a short digest of the spec; set output_filename to choose it."},
    "overwrote":       {"type": "boolean", "description": "True when a file already existed at pptx_path and this render replaced it."},
    "deterministic_ready": {"type": "boolean", "description": "No blocking diagnostic remains and structural validation passed. The flag a fresh render can reach."},
    "publishable":     {"type": "boolean", "description": "deterministic_ready AND an approved all-slide visual review of the current artifact. False on a fresh render."},
    "manual_review_required": {"type": "boolean", "description": "Inverse of publishable."},
    "blocking_reasons": {"type": "array", "items": {"type": "string"}, "description": "All reasons publishable is false, including the missing visual verdict."},
    "deterministic_blocking_reasons": {"type": "array", "items": {"type": "string"}, "description": "Each blocking diagnostic as \"CODE at path\"; excludes the visual verdict."},
    "template":        {"type": "string"},
    "slide_count":     {"type": "integer"},
    "content_hash":    {"type": "string", "description": "SHA-256 of the written file. Writes to one path are serialized, so this always matches the bytes on disk."},
    "duration_ms":     {"type": "integer"},
    "quality_summary": ` + qualityScoreSchema + `,
    "warnings":        {"type": "array", "items": {"type": "string"}},
    "diagnostics":     {"type": "array", "items": {"$ref": "#/$defs/semantic_diagnostic"}},
    "waivers":         {"type": "array", "items": {"type": "object"}, "description": "Waived storyline findings: {code, reason, source, findings}."},
    "explanation_summary": {"type": "object", "description": "The compiler's planned decisions (archetype, template, per-slide kind/role/family/density/pattern) and rhythm warnings. A compact patch render carries only the changed slides' rows."},
    "error":           {"type": "string", "description": "Blocking failure reason when success=false."},
    "next_tool_call":  {"type": "object", "properties": {"tool": {"type": "string"}, "args_template": {"type": "object"}}, "required": ["tool", "args_template"], "description": "The first blocking diagnostic's fix when not deterministic_ready, else render_deck_thumbnails for changed_slides (the whole deck when every slide changed). Absent when a re-render changed nothing visible."}
  },
  "required": ["ok", "success"],
  "$defs": {
    "semantic_diagnostic": ` + semanticDiagnosticSchema + `
  }
}`)

var outputSchemaExplainDeckSpec = json.RawMessage(`{
  "type": "object",
  "description": "The compiler's planned decisions for a semantic DeckSpec.",
  "properties": {
    "title":     {"type": "string"},
    "archetype": {"type": "string"},
    "template":  {"type": "string"},
    "warnings":  {"type": "array", "items": {"type": "string"}},
    "rhythm":    {"type": "object"},
    "rhythm_warnings": {"type": "array", "items": {"type": "object", "required": ["code", "message"], "properties": {
      "code": {"type": "string"}, "message": {"type": "string"},
      "path": {"type": "string", "pattern": "^/"}, "slide_number": {"type": "integer", "minimum": 1},
      "run": {"type": "array", "items": {"type": "string", "pattern": "^/"}},
      "insert_before": {"type": "string", "pattern": "^/"}
    }}},
    "slides": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "index":         {"type": "integer"},
          "kind":          {"type": "string"},
          "role":          {"type": "string"},
          "visual_family": {"type": "string"},
          "density":       {"type": "string"},
          "title":         {"type": "string"},
          "takeaway":      {"type": "string"},
          "pattern":       {"type": "string"},
          "layout":        {"type": "string"},
          "alternatives":  {"type": "array", "description": "Supported compositions for this slide's actual payload, with reasons; pattern/layout overrides must match one of these.", "items": {"type": "object", "properties": {"pattern": {"type": "string"}, "layout": {"type": "string"}, "reason": {"type": "string"}}, "required": ["layout", "reason"]}}
        },
        "required": ["index", "kind"]
      }
    }
  },
  "required": ["slides"]
}`)

var outputSchemaListDeckArchetypes = json.RawMessage(`{
  "type": "object",
  "properties": {
    "archetypes": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "archetype":        {"type": "string"},
          "summary":          {"type": "string"},
          "default_template": {"type": "string"},
          "executive":        {"type": "boolean", "description": "True when the archetype expects a synthesis/decision slide."}
        },
        "required": ["archetype", "summary"]
      }
    }
  },
  "required": ["archetypes"]
}`)

var outputSchemaListSlideKinds = json.RawMessage(`{
  "type": "object",
  "properties": {
    "previews": {"type": "array", "description": "Present with preview:true: one entry per rendered preview, in image order. Each image is the named kind's example rendered through render_deck_spec's pipeline on template.", "items": {"type": "object", "properties": {"name": {"type": "string"}, "template": {"type": "string"}, "image_content_index": {"type": "integer", "description": "Position of the image block in the result's content array (content[0] is this JSON)."}, "content_hash": {"type": "string", "description": "Pixel hash of the rendered PNG; equals render_deck_thumbnails' content_hash for the same spec rendered at density 72."}, "error": {"type": "string", "description": "Why there is no image (render toolchain missing, or the recipe was refused); the rest of the response is unaffected."}}, "required": ["name"]}},
    "takeaway_budget": {"type": "object", "description": "Measured fit contract for the universal takeaway chrome band; width depends on the template.", "properties": {"font_pt": {"type": "number"}, "max_lines": {"type": "integer"}, "max_chars": {"type": "integer", "description": "Characters the band holds on one line; present with budgets (template or fields:[\"budgets\"])."}, "note": {"type": "string"}}, "required": ["font_pt", "max_lines", "note"]},
    "budget_basis": {"type": "object", "description": "What the measured budgets were measured on; present with budgets.", "properties": {"template": {"type": "string", "description": "The template named in the call."}, "templates": {"type": "array", "items": {"type": "string"}, "description": "The shipped templates whose tightest budget is reported when no template was named."}, "note": {"type": "string"}}, "required": ["note"]},
    "slide_kinds": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "kind":            {"type": "string"},
          "summary":         {"type": "string"},
          "required_fields": {"type": "array", "items": {"type": "string"}},
          "required_aliases": {"type": "object", "description": "Maps a required field to accepted alias keys (required-one-of: the field or any alias satisfies the requirement).", "additionalProperties": {"type": "array", "items": {"type": "string"}}},
          "typical_fields":  {"type": "array", "items": {"type": "string"}},
          "item_schema":     {"type": "object", "description": "Present when fields includes item_schema: the schema an author reads — every canonical field once, the alternative spellings the compiler accepts named in its aliases annotation (also on list-entry keys). A spec written with an alias is accepted but is not valid against this schema; item_schema_full is."},
          "item_schema_full": {"type": "object", "description": "Present when fields includes item_schema_full: the closed JSON Schema for one slide of this kind, every accepted alias a property of its own. For validators."},
          "brief":           {"type": "object", "description": "Present when fields includes brief: each canonical payload field mapped to a one-line signature (type, entry keys, required). Budgets come with it.", "additionalProperties": {"type": "string"}},
          "example":         {"type": "object", "description": "Minimal copy-ready slide of this kind (includes kind); validates with no error or warning. Present when kinds are named without fields, or fields includes example."},
          "compositions":    {"type": "array", "description": "Supported pattern/layout overrides; present only when fields includes compositions.", "items": {"type": "object", "properties": {"pattern": {"type": "string"}, "layout": {"type": "string"}, "reason": {"type": "string"}}}},
          "budgets":         {"type": "array", "description": "Per-field text budgets; present only when template is given or fields includes budgets. title, subtitle and takeaway are measured (the template's own placeholders and takeaway band, or the tightest across the shipped templates); the rest are fixed on every template.", "items": {"type": "object", "properties": {"field": {"type": "string", "description": "Payload path under the slide; [] marks a list entry and + joins fields sharing one budget."}, "max_chars": {"type": "integer"}, "max_chars_per_line": {"type": "integer", "description": "Approximate one-line writing budget."}, "max_lines": {"type": "integer"}, "editorial_target_chars": {"type": "integer", "description": "Closing-title character target used by the editorial density advisory."}, "min_items": {"type": "integer"}, "max_items": {"type": "integer"}, "basis": {"type": "string", "enum": ["measured", "fixed"]}, "note": {"type": "string"}}, "required": ["field", "basis"]}},
          "layout_slots":    {"type": "string", "description": "Present when kinds are named and the kind can bind to a template layout: the slot names a layout_hints entry declares (N from 1). The template's own layouts are used when they fit, hinted or not; SEMANTIC_LAYOUT_ROUTE says the route."},
          "template_layouts": {"type": "array", "items": {"type": "string"}, "description": "With template and kinds or compositions: the template's own layouts a slide of this kind binds to; name one in the slide's layout."},
          "composed_example": {"type": "object", "description": "raw_json2pptx row only, present when kinds names raw_json2pptx: a copy-ready DeckSpec slide whose compose envelope places several supporting regions (dominant chart, KPI region, timeline footer) that prove one title on one slide."}
        },
        "required": ["kind", "summary"]
      }
    },
    "detail": {"type": "string", "description": "For unscoped discovery: how to fetch a chosen kind's example, fields and budgets."},
    "brief_note": {"type": "string", "description": "Present with fields:[brief]: the fields every kind takes, named once."},
    "kinds_remaining": {"type": "array", "items": {"type": "string"}, "description": "Kind names still to be returned."},
    "page_note": {"type": "string", "description": "How to request the remaining kinds."},
    "next_tool_call": {"type": "object", "description": "Replay this call to continue with the same detail fields and template selector."},
    "title_only_layouts": {"type": "array", "items": {"type": "string"}, "description": "With template and kinds or compositions: the template's title-only layouts; any pattern-drawn slide takes one by name in layout."}
  },
  "required": ["slide_kinds", "takeaway_budget"]
}`)

// --- purge_render_cache ---

var outputSchemaPurgeRenderCache = json.RawMessage(`{
  "type": "object",
  "properties": {
    "bytes_before":    {"type": "integer", "description": "Cache size before the purge."},
    "bytes_reclaimed": {"type": "integer", "description": "Bytes removed."},
    "bytes_after":     {"type": "integer", "description": "Cache size after the purge."},
    "scope":           {"type": "string", "enum": ["bounds", "all"], "description": "\"bounds\" applied the standard age/size eviction; \"all\" removed every cached render."},
    "policy":          {"type": "string", "description": "The eviction policy renders apply automatically."}
  },
  "required": ["bytes_before", "bytes_reclaimed", "bytes_after", "scope", "policy"]
}`)
