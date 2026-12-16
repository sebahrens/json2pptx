package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/layoutpreview"
	"github.com/sebahrens/json2pptx/internal/onboard"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// onboardSidecarName is the reviewable draft written under --out.
const onboardSidecarName = "layout_hints.draft.json"

// onboardOptions configures one onboard-template run.
type onboardOptions struct {
	TemplatePath string
	OutDir       string
	Apply        bool
	// Output is where --apply writes the template with the catalog embedded
	// (default: TemplatePath, in place), so the designer's original stays
	// untouched (go-slide-creator-v5y2n).
	Output string
	// AcceptUnreviewed lets --apply embed entries a person has not reviewed
	// (go-slide-creator-xw59c).
	AcceptUnreviewed bool
	// Sidecar makes --apply write <template>.metadata.json beside the template
	// instead of embedding, so the designer's file is used unmodified.
	Sidecar   bool
	Check     bool
	NoPreview bool
	DPI       int
	JSON      bool
	// LayoutMap is the file --layout-map verifies and stores beside the
	// template; LayoutMapDraft is where --layout-map-draft writes the draft
	// (go-slide-creator-bmuwc).
	LayoutMap      string
	LayoutMapDraft string
	// DeriveBrand harvests the typefaces, palette and grounds a deck carries on
	// its slides into a derived theme written to Output
	// (go-slide-creator-2lzcn).
	DeriveBrand bool
}

// onboardResult is the JSON shape of a run.
type onboardResult struct {
	Template     string               `json:"template"`
	Layouts      int                  `json:"layouts"`
	Proposed     int                  `json:"proposed"`
	Merged       int                  `json:"merged"`
	KeptReviewed int                  `json:"kept_reviewed"`
	NeedsReview  int                  `json:"needs_review"`
	Unclassified []onboard.ReviewItem `json:"unclassified,omitempty"`
	Review       []onboard.ReviewItem `json:"review,omitempty"`
	Drift        onboard.Drift        `json:"drift"`
	Sidecar      string               `json:"sidecar,omitempty"`
	ContactSheet string               `json:"contact_sheet,omitempty"`
	SheetPages   []string             `json:"contact_sheet_pages,omitempty"`
	Previews     int                  `json:"previews_rendered"`
	PreviewNote  string               `json:"preview_note,omitempty"`
	Applied      bool                 `json:"applied"`
	Output       string               `json:"output,omitempty"`
	Unreviewed   []string             `json:"unreviewed_embedded,omitempty"`
	// KindsUnbound lists the DeckSpec kinds no layout of the draft is bound to:
	// they still draw (or use the template's plain layouts) instead of binding.
	KindsUnbound []string             `json:"kinds_unbound,omitempty"`
	Check        *onboard.CheckResult `json:"check,omitempty"`
	// NameTags are the tags each layout's display name alone earns (the shared
	// layout vocabulary, any language); a wrong one is fixed with layout_keywords
	// or layout_hints (go-slide-creator-d6d1i).
	NameTags []onboardNameTags `json:"name_tags,omitempty"`
	// BrandOnSlides is set when the template's fonts, colours and grounds live
	// on its slides under a stock theme: --derive-brand harvests them.
	BrandOnSlides string `json:"brand_on_slides,omitempty"`
}

// onboardNameTags is one layout's name-inferred tags.
type onboardNameTags struct {
	LayoutID string   `json:"layout_id"`
	Name     string   `json:"name"`
	Tags     []string `json:"tags"`
}

// nameTagsOf lists the layouts whose display name earns tags.
func nameTagsOf(layouts []types.LayoutMetadata) []onboardNameTags {
	var out []onboardNameTags
	for i := range layouts {
		if tags := template.NameTags(&layouts[i]); len(tags) > 0 {
			out = append(out, onboardNameTags{LayoutID: layouts[i].ID, Name: layouts[i].Name, Tags: tags})
		}
	}
	return out
}

func runOnboardTemplate() error {
	fs := flag.NewFlagSet("onboard-template", flag.ContinueOnError)
	metadataFlag(fs)
	var o onboardOptions
	fs.StringVar(&o.OutDir, "out", "./onboarding", "Output directory for the draft sidecar and the contact sheet")
	fs.BoolVar(&o.Apply, "apply", false, "Embed the reviewed draft into the template's metadata part (ppt/go-slide-creator-metadata.json), in place or into --output; refuses while entries still need review unless --accept-unreviewed")
	apply2 := fs.Bool("write", false, "Alias of --apply")
	fs.BoolVar(&o.Sidecar, "sidecar", false, "With --apply: write layout_hints to <template>.metadata.json beside the template instead of embedding them; the template file is not modified")
	fs.StringVar(&o.Output, "output", "", "With --apply: write the template with the catalog embedded to this file instead of replacing the input (the original stays untouched)")
	fs.BoolVar(&o.AcceptUnreviewed, "accept-unreviewed", false, "With --apply: embed entries that still need review (low confidence, unclassified) instead of refusing; they are not marked reviewed")
	fs.BoolVar(&o.Check, "check", false, "Write nothing; exit non-zero when the template has layouts its embedded catalog does not describe")
	fs.BoolVar(&o.NoPreview, "no-preview", false, "Skip the LibreOffice render; the contact sheet is wireframes only")
	fs.IntVar(&o.DPI, "dpi", 72, "DPI of the preview render")
	fs.BoolVar(&o.JSON, "json", false, "Output the run summary as JSON")
	fs.StringVar(&o.LayoutMap, "layout-map", "", "Verify the kind-to-layout entries of this JSON file with one probe slide each and store the clean ones beside the template (<template>.layoutmap.json)")
	fs.StringVar(&o.LayoutMapDraft, "layout-map-draft", "", "Write the drafted layout map (what examine_template drafts) to this file as a starting point for --layout-map")
	fs.BoolVar(&o.DeriveBrand, "derive-brand", false, "For a template whose brand lives on its slides (stock theme, blank layouts): harvest the slides' typefaces, palette and page colours into a derived theme and write the template to --output; nothing else is drafted")
	fs.Usage = cliDefaultUsage(fs, "onboard-template [options] <template.pptx>",
		"Draft the layout_hints catalog of a template (aliases, families, variants, slot labels, selection) and render a labelled contact sheet for review. "+
			"Nothing in the template changes unless --apply is given; entries marked \"reviewed\": true in <out>/"+onboardSidecarName+" are kept on every re-run.")
	if err := cliParse(fs, os.Args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return cliMissingArg("onboard-template: exactly one <template.pptx> argument is required")
	}
	o.TemplatePath = fs.Arg(0)
	o.Apply = o.Apply || *apply2
	return dispatchOnboard(o)
}

// dispatchOnboard checks the flag combination and runs the mode it selects.
func dispatchOnboard(o onboardOptions) error {
	if o.Check && o.Apply {
		return cliInvalidArg("onboard-template: --check writes nothing and cannot be combined with --apply")
	}
	if o.DeriveBrand {
		if o.Apply || o.Check || o.Sidecar || o.AcceptUnreviewed || o.LayoutMap != "" || o.LayoutMapDraft != "" {
			return cliInvalidArg("onboard-template: --derive-brand stands alone; it combines with --output and --json only")
		}
		if o.Output == "" {
			return cliInvalidArg("onboard-template: --derive-brand writes the derived template to --output (the original stays untouched)")
		}
		return runOnboardBrand(o, os.Stdout)
	}
	if (o.Output != "" || o.AcceptUnreviewed || o.Sidecar) && !o.Apply {
		return cliInvalidArg("onboard-template: --output, --accept-unreviewed and --sidecar apply to --apply only")
	}
	if o.Sidecar && o.Output != "" {
		return cliInvalidArg("onboard-template: --sidecar writes beside the template and cannot be combined with --output")
	}
	if o.LayoutMap != "" || o.LayoutMapDraft != "" {
		if o.Check || o.Apply || (o.LayoutMap != "" && o.LayoutMapDraft != "") {
			return cliInvalidArg("%s", errLayoutMapFlags.Error())
		}
		return runOnboardLayoutMap(o, os.Stdout)
	}
	return runOnboard(o, os.Stdout)
}

// runOnboard is the testable core of the command.
func runOnboard(o onboardOptions, stdout io.Writer) error {
	reader, err := template.OpenTemplate(o.TemplatePath)
	if err != nil {
		return fmt.Errorf("failed to open template: %w", err)
	}
	defer func() { _ = reader.Close() }()
	layouts, err := template.ParseLayouts(reader)
	if err != nil {
		return fmt.Errorf("parse template layouts: %w", err)
	}
	// The authored shape names label the slots; the normalizer then renames
	// the layouts' placeholders to their canonical ids in place.
	authored := map[string][]string{}
	for _, l := range layouts {
		for _, p := range l.Placeholders {
			authored[l.ID] = append(authored[l.ID], p.ID)
		}
	}
	if _, err := template.NormalizeLayoutFiles(reader, layouts); err != nil {
		return fmt.Errorf("normalize layouts: %w", err)
	}
	md, mdErr := template.ParseMetadata(reader)
	if mdErr != nil {
		fmt.Fprintf(os.Stderr, "warning: existing metadata is unreadable and ignored: %v\n", mdErr)
		md = nil
	}

	res := onboardResult{Template: o.TemplatePath, Layouts: len(layouts), NameTags: nameTagsOf(layouts)}
	if brand, err := onboard.DeriveBrand(o.TemplatePath); err == nil && brand.Eligible {
		res.BrandOnSlides = brand.Reason
	}
	if o.Check {
		c := onboard.Check(layouts, md)
		res.Check = &c
		if err := printOnboard(stdout, o, &res, nil); err != nil {
			return err
		}
		if !c.OK() {
			return fmt.Errorf("onboard-template --check: the catalog describes %d of %d layouts (%d undescribed, %d stale keys); run onboard-template and review the draft",
				len(layouts)-len(c.Undescribed), len(layouts), len(c.Undescribed), len(c.StaleKeys))
		}
		return nil
	}

	if err := os.MkdirAll(o.OutDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", o.OutDir, err)
	}
	sidecar := filepath.Join(o.OutDir, onboardSidecarName)
	prev, err := onboard.ReadSidecar(sidecar)
	if err != nil {
		return err
	}
	draft := onboard.Build(onboard.Input{
		Template: filepath.Base(o.TemplatePath), Layouts: layouts, AuthoredNames: authored, Embedded: md, Previous: prev,
	})
	if err := onboard.WriteSidecar(sidecar, draft); err != nil {
		return fmt.Errorf("write %s: %w", sidecar, err)
	}
	res.Sidecar = sidecar
	for _, e := range draft.Entries {
		switch e.Status {
		case onboard.StatusKept:
			res.KeptReviewed++
		case onboard.StatusMerged:
			res.Merged++
		default:
			res.Proposed++
		}
	}
	res.Drift, res.Unclassified, res.Review = draft.Drift, draft.Unclassified, draft.Review
	res.NeedsReview = len(draft.Review) + len(draft.Unclassified)
	res.KindsUnbound = unboundKinds(draft)

	w, h := template.ParseSlideDimensions(reader)
	sheet := onboard.Sheet{Draft: draft, Layouts: layouts, SlideW: w, SlideH: h, Previews: map[string]string{}, PreviewFailed: map[string]string{}}
	sheetDir := filepath.Join(o.OutDir, "contact-sheet")
	if err := os.MkdirAll(filepath.Join(sheetDir, "previews"), 0o755); err != nil {
		return err
	}
	res.Previews, res.PreviewNote = renderOnboardPreviews(reader, o, w, h, sheetDir, &sheet)
	sheet.Note = res.PreviewNote
	pages, perr := sheet.RenderPages(sheetDir, onboard.PageOptions{BaseDir: sheetDir})
	if perr != nil {
		sheet.Note = strings.TrimSpace(sheet.Note + " The PNG pages could not be written (" + perr.Error() + "); use index.html or index.md.")
		res.PreviewNote = sheet.Note
	}
	sheet.Pages = pages
	for _, p := range pages {
		res.SheetPages = append(res.SheetPages, filepath.Join(sheetDir, p))
	}
	for _, f := range []struct{ name, body string }{{"index.html", sheet.HTML()}, {"index.md", sheet.Markdown()}} {
		if err := os.WriteFile(filepath.Join(sheetDir, f.name), []byte(f.body), 0o644); err != nil {
			return err
		}
	}
	res.ContactSheet = filepath.Join(sheetDir, "index.html")

	if o.Apply {
		if err := applyOnboard(o, draft, sidecar, &res, stdout); err != nil {
			return err
		}
	}
	return printOnboard(stdout, o, &res, draft)
}

// applyOnboard embeds the drafted catalog into the template (or into
// --output), refusing while entries still need review.
func applyOnboard(o onboardOptions, draft *onboard.Draft, sidecar string, res *onboardResult, stdout io.Writer) error {
	dst := o.TemplatePath
	if o.Output != "" {
		dst = o.Output
	}
	if pending := unreviewedForApply(draft); len(pending) > 0 && !o.AcceptUnreviewed {
		_ = printOnboard(stdout, o, res, draft)
		return cliInvalidArg("onboard-template --apply: %d layout(s) still need review and nothing was embedded: %s. "+
			"Review %s (mark entries \"reviewed\": true) and re-run, or pass --accept-unreviewed to embed the draft as it stands",
			len(pending), strings.Join(pending, ", "), sidecar)
	}
	if o.Sidecar {
		return applyOnboardSidecar(o, draft, res)
	}
	if err := onboard.EmbedHints(o.TemplatePath, dst, draft.LayoutHints); err != nil {
		return fmt.Errorf("apply: %w", err)
	}
	res.Output = dst
	rr, err := template.OpenTemplate(dst)
	if err != nil {
		return fmt.Errorf("apply: reopen template: %w", err)
	}
	v := template.ValidateTemplateMetadata(rr, false)
	_ = rr.Close()
	if !v.Valid {
		return fmt.Errorf("apply: the embedded catalog fails metadata validation: %s", strings.Join(v.AllIssues(), "; "))
	}
	res.Applied = true
	if o.AcceptUnreviewed {
		res.Unreviewed = unreviewedForApply(draft)
	}
	return nil
}

// onboardSidecarPath is the metadata sidecar beside a template:
// <dir>/<name without .pptx>.metadata.json, the file the metadata loader merges
// over the embedded part.
func onboardSidecarPath(templatePath string) string {
	base := filepath.Base(templatePath)
	if strings.EqualFold(filepath.Ext(base), ".pptx") {
		base = base[:len(base)-len(filepath.Ext(base))]
	}
	return filepath.Join(filepath.Dir(templatePath), base+template.MetadataSidecarSuffix)
}

// applyOnboardSidecar writes the drafted catalog into the template's metadata
// sidecar and reads it back through the metadata loader, so a sidecar the
// engine would not accept fails here.
func applyOnboardSidecar(o onboardOptions, draft *onboard.Draft, res *onboardResult) error {
	path := onboardSidecarPath(o.TemplatePath)
	if err := onboard.WriteMetadataSidecar(path, draft.LayoutHints); err != nil {
		return fmt.Errorf("apply: write %s: %w", path, err)
	}
	rr, err := template.OpenTemplate(o.TemplatePath)
	if err != nil {
		return fmt.Errorf("apply: reopen template: %w", err)
	}
	defer func() { _ = rr.Close() }()
	md, err := template.ParseMetadata(rr)
	if err != nil {
		return fmt.Errorf("apply: the sidecar %s is not readable metadata: %w", path, err)
	}
	if md == nil || len(md.LayoutHints) != len(draft.LayoutHints) {
		return fmt.Errorf("apply: the sidecar %s does not load back as the drafted catalog", path)
	}
	res.Output = path
	res.Applied = true
	if o.AcceptUnreviewed {
		res.Unreviewed = unreviewedForApply(draft)
	}
	return nil
}

// unboundKinds lists the DeckSpec kinds the draft binds no layout to, sorted:
// slides of those kinds draw (or take the template's plain layouts) instead of
// binding to a layout of the template.
func unboundKinds(d *onboard.Draft) []string {
	bound := map[string]bool{}
	for _, h := range d.LayoutHints {
		if h.Deprecated || h.Selection == types.LayoutSelectionNever {
			continue
		}
		for _, k := range slides.HintKinds(h.Kind) {
			bound[k] = true
		}
	}
	var out []string
	for _, k := range slides.BindableKinds() {
		if !bound[k] {
			out = append(out, k)
		}
	}
	return out
}

// unreviewedForApply lists the layouts --apply must not embed silently: those
// the draft flags for review or as unclassified. Entries marked "reviewed":
// true never appear in either list.
func unreviewedForApply(d *onboard.Draft) []string {
	seen := map[string]bool{}
	var ids []string
	for _, list := range [][]onboard.ReviewItem{d.Unclassified, d.Review} {
		for _, it := range list {
			if it.LayoutID != "" && !seen[it.LayoutID] {
				seen[it.LayoutID] = true
				ids = append(ids, it.LayoutID)
			}
		}
	}
	return ids
}

// renderOnboardPreviews renders every layout through the layout preview
// renderer and copies the PNGs next to the sheet. It never fails the run: a
// missing renderer or a layout that cannot render only changes the sheet.
func renderOnboardPreviews(reader *template.Reader, o onboardOptions, w, h int64, sheetDir string, sheet *onboard.Sheet) (int, string) {
	if o.NoPreview {
		return 0, "Previews were skipped (--no-preview): the sheet shows slot wireframes only."
	}
	layouts, err := layoutpreview.ParseLayouts(reader)
	if err != nil {
		return 0, "Previews skipped: " + err.Error()
	}
	analysis := &types.TemplateAnalysis{
		TemplatePath: o.TemplatePath, Hash: reader.Hash(), Layouts: layouts, Theme: template.ParseTheme(reader),
		SlideWidth: w, SlideHeight: h, AspectRatio: template.AspectRatio(w, h),
	}
	res, err := layoutpreview.Generate(o.TemplatePath, analysis, &layoutpreview.Options{DPI: o.DPI})
	switch {
	case err != nil:
		return 0, "Previews could not be rendered (" + err.Error() + "): the sheet shows slot wireframes only."
	case res == nil:
		return 0, "LibreOffice and ImageMagick are required for rendered previews and were not found: the sheet shows slot wireframes only."
	}
	n := 0
	for id, src := range res.Paths {
		data, rerr := os.ReadFile(src)
		if rerr != nil {
			continue
		}
		rel := filepath.Join("previews", id+".png")
		if werr := os.WriteFile(filepath.Join(sheetDir, rel), data, 0o644); werr == nil { //nolint:gosec // review artefact
			sheet.Previews[id] = filepath.ToSlash(rel)
			n++
		}
	}
	for _, f := range res.Failed {
		sheet.PreviewFailed[f.LayoutID] = f.Reason
	}
	note := ""
	if len(res.Failed) > 0 {
		note = fmt.Sprintf("%d layout(s) could not be rendered; they show slot wireframes only.", len(res.Failed))
	}
	return n, note
}

func printOnboard(w io.Writer, o onboardOptions, res *onboardResult, _ *onboard.Draft) error {
	if o.JSON {
		return fprintJSONIndent(w, res)
	}
	var b strings.Builder
	if res.Check != nil {
		fmt.Fprintf(&b, "%s: %d layouts, %d undescribed, %d stale catalog keys\n", res.Template, res.Layouts, len(res.Check.Undescribed), len(res.Check.StaleKeys))
		for _, u := range res.Check.Undescribed {
			fmt.Fprintf(&b, "  undescribed: %s\n", u)
		}
		for _, k := range res.Check.StaleKeys {
			fmt.Fprintf(&b, "  stale key: %s\n", k)
		}
		_, err := io.WriteString(w, b.String())
		return err
	}
	fmt.Fprintf(&b, "%s: %d layouts drafted (%d proposed, %d merged, %d kept as reviewed)\n", res.Template, res.Layouts, res.Proposed, res.Merged, res.KeptReviewed)
	fmt.Fprintf(&b, "  draft:         %s\n  contact sheet: %s (%d previews rendered, %d PNG pages)\n", res.Sidecar, res.ContactSheet, res.Previews, len(res.SheetPages))
	for _, p := range res.SheetPages {
		fmt.Fprintf(&b, "    page: %s\n", p)
	}
	if res.PreviewNote != "" {
		fmt.Fprintf(&b, "  note: %s\n", res.PreviewNote)
	}
	if res.BrandOnSlides != "" {
		fmt.Fprintf(&b, "  brand on the slides: %s. Run onboard-template --derive-brand --output <derived.pptx> to carry it into the theme.\n", res.BrandOnSlides)
	}
	if !res.Drift.Empty() {
		fmt.Fprintf(&b, "  drift since the last run: %d added, %d removed, %d changed\n", len(res.Drift.Added), len(res.Drift.Removed), len(res.Drift.Changed))
		for _, kv := range []struct {
			n string
			v []string
		}{{"added", res.Drift.Added}, {"removed", res.Drift.Removed}, {"changed", res.Drift.Changed}} {
			sort.Strings(kv.v)
			for _, v := range kv.v {
				fmt.Fprintf(&b, "    %s: %s\n", kv.n, v)
			}
		}
	}
	if len(res.Unclassified) > 0 {
		fmt.Fprintf(&b, "  unclassified (%d):\n", len(res.Unclassified))
		for _, u := range res.Unclassified {
			fmt.Fprintf(&b, "    %s %q\n", u.LayoutID, u.Name)
		}
	}
	if len(res.Review) > 0 {
		fmt.Fprintf(&b, "  to review (%d); see the sheet and %s\n", len(res.Review), onboardSidecarName)
	}
	if len(res.KindsUnbound) > 0 {
		fmt.Fprintf(&b, "  kinds no layout is bound to (they draw or use plain layouts): %s\n", strings.Join(res.KindsUnbound, ", "))
	}
	if len(res.NameTags) > 0 {
		fmt.Fprintf(&b, "  tags inferred from layout names (fix a wrong one with layout_keywords or layout_hints):\n")
		for _, nt := range res.NameTags {
			fmt.Fprintf(&b, "    %s %q: %s\n", nt.LayoutID, nt.Name, strings.Join(nt.Tags, ", "))
		}
	}
	if res.Applied {
		dst := res.Template
		if res.Output != "" {
			dst = res.Output
		}
		if o.Sidecar {
			fmt.Fprintf(&b, "  applied: layout_hints written to the sidecar %s (the template is unchanged)\n", dst)
		} else {
			fmt.Fprintf(&b, "  applied: layout_hints embedded in %s and validated\n", dst)
		}
		if len(res.Unreviewed) > 0 {
			fmt.Fprintf(&b, "  warning: %d embedded layout(s) were not reviewed (--accept-unreviewed): %s\n", len(res.Unreviewed), strings.Join(res.Unreviewed, ", "))
		}
	} else {
		fmt.Fprintf(&b, "  review the sheet, mark entries \"reviewed\": true, then re-run with --apply\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}
