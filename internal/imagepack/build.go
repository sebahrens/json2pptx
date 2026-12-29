package imagepack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	// Raster decoders for embedded pictures.
	_ "image/gif"
	_ "image/png"

	xdraw "golang.org/x/image/draw"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// Build limits. The source deck is untrusted: only named members are read,
// each under a size cap, and no archive path is ever used to write.
const (
	DefaultLongEdge = 1920
	DefaultQuality  = 88

	maxSlideXMLBytes = 8 << 20
	maxRelsBytes     = 2 << 20
	maxMediaBytes    = 64 << 20
	maxSourcePixels  = 100_000_000
	maxMetaBytes     = 4 << 20
)

// BuildOptions configures Build.
type BuildOptions struct {
	Source   string // the .pptx to read
	Pack     string // pack name to write
	Meta     string // optional sidecar keyed by sha256 of the source media
	OutRoot  string // asset root; the pack is written to <OutRoot>/<Pack>
	LongEdge int    // long edge of the written JPEG (0 = DefaultLongEdge)
	Quality  int    // JPEG quality 1..100 (0 = DefaultQuality)
	// SkipUnlisted drops media the sidecar does not name instead of giving it
	// a generated name.
	SkipUnlisted bool
}

// BuiltImage is one image written to the pack.
type BuiltImage struct {
	Name   string `json:"name"`
	File   string `json:"file"`
	Slide  int    `json:"slide"`
	SHA256 string `json:"sha256"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Aspect string `json:"aspect"`
}

// BuildResult describes what Build wrote.
type BuildResult struct {
	Pack     string       `json:"pack"`
	Dir      string       `json:"dir"`
	Manifest string       `json:"manifest"`
	Images   []BuiltImage `json:"images"`
	Warnings []string     `json:"warnings,omitempty"`
}

// MetaEntry is one sidecar record: curated name, tags, focal point and
// description of a picture, keyed by the sha256 of its source media.
type MetaEntry struct {
	Name        string                 `json:"name"`
	Tags        []string               `json:"tags,omitempty"`
	FocalPoint  *types.ImageFocalPoint `json:"focal_point,omitempty"`
	Description string                 `json:"description,omitempty"`
}

// picRef is the first raster picture of a slide.
type picRef struct {
	slide  int
	media  string // zip member name
	crop   [4]int // l, t, r, b in 1/100000
	hasCrp bool
}

// Build extracts the first raster picture of every slide of a deck into an
// image pack: the a:srcRect crop applied, resized to the long edge, written as
// JPEG next to a manifest.json in the shape Load reads.
func Build(opts BuildOptions) (*BuildResult, error) {
	if !packRe.MatchString(opts.Pack) {
		return nil, fmt.Errorf("pack name %q: letters, digits, '-' and '_' only, at least 2 characters, lower case", opts.Pack)
	}
	if opts.OutRoot == "" {
		return nil, errors.New("no output root: pass --out or set " + EnvAssets)
	}
	if opts.LongEdge <= 0 {
		opts.LongEdge = DefaultLongEdge
	}
	if opts.Quality <= 0 || opts.Quality > 100 {
		opts.Quality = DefaultQuality
	}
	meta, err := loadMeta(opts.Meta)
	if err != nil {
		return nil, err
	}
	zr, err := zip.OpenReader(opts.Source)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", opts.Source, err)
	}
	defer func() { _ = zr.Close() }()
	members := map[string]*zip.File{}
	for _, f := range zr.File {
		members[f.Name] = f
	}
	pics, warnings, err := firstPicturePerSlide(members)
	if err != nil {
		return nil, err
	}
	res := &BuildResult{Pack: opts.Pack, Warnings: warnings}
	dir := filepath.Join(opts.OutRoot, opts.Pack)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	res.Dir = dir
	used := map[string]bool{}
	seenMedia := map[string]bool{}
	var entries []Entry
	for _, p := range pics {
		raw, err := readMember(members, p.media, maxMediaBytes)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("slide %d: %v", p.slide, err))
			continue
		}
		sum := sha256.Sum256(raw)
		sha := hex.EncodeToString(sum[:])
		if seenMedia[sha] {
			continue
		}
		seenMedia[sha] = true
		m, listed := meta[sha]
		if !listed && opts.SkipUnlisted {
			res.Warnings = append(res.Warnings, fmt.Sprintf("slide %d: media %s not in the sidecar, skipped", p.slide, sha[:12]))
			continue
		}
		name, warn := pickName(m.Name, listed, sha, used)
		if warn != "" {
			res.Warnings = append(res.Warnings, fmt.Sprintf("slide %d: %s", p.slide, warn))
		}
		out, w, h, err := renderPicture(raw, p, opts)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("slide %d: %s: %v", p.slide, p.media, err))
			delete(used, name)
			continue
		}
		file := name + ".jpg"
		if err := os.WriteFile(filepath.Join(dir, file), out, 0o644); err != nil {
			return nil, err
		}
		aspect := aspectString(w, h)
		entries = append(entries, Entry{Name: name, File: file, Tags: m.Tags, FocalPoint: validFocal(m.FocalPoint), Aspect: aspect, Description: m.Description})
		res.Images = append(res.Images, BuiltImage{Name: name, File: file, Slide: p.slide, SHA256: sha, Width: w, Height: h, Aspect: aspect})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	sort.Slice(res.Images, func(i, j int) bool { return res.Images[i].Name < res.Images[j].Name })
	body, err := json.MarshalIndent(Manifest{Images: entries}, "", "  ")
	if err != nil {
		return nil, err
	}
	res.Manifest = filepath.Join(dir, ManifestName)
	if err := os.WriteFile(res.Manifest, append(body, '\n'), 0o644); err != nil {
		return nil, err
	}
	return res, nil
}

func validFocal(f *types.ImageFocalPoint) *types.ImageFocalPoint {
	if f.Valid() {
		return f
	}
	return nil
}

// loadMeta reads the sidecar: {"<sha256>": {name, tags, focal_point, description}}.
func loadMeta(p string) (map[string]MetaEntry, error) {
	if p == "" {
		return map[string]MetaEntry{}, nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, fmt.Errorf("sidecar: %w", err)
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxMetaBytes+1))
	if err != nil {
		return nil, fmt.Errorf("sidecar: %w", err)
	}
	if len(raw) > maxMetaBytes {
		return nil, fmt.Errorf("sidecar %s is over %d bytes", p, maxMetaBytes)
	}
	var m map[string]MetaEntry
	if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &m); err != nil {
		return nil, fmt.Errorf("sidecar %s: %s (expected {\"<sha256 of source media>\": {\"name\": ..., \"tags\": [...], \"focal_point\": {\"x\":..,\"y\":..}}})", p, describeDecodeError(err))
	}
	out := make(map[string]MetaEntry, len(m))
	for k, v := range m {
		out[strings.ToLower(strings.TrimSpace(k))] = v
	}
	return out, nil
}

// pickName chooses a unique, valid image name: the sidecar's when usable,
// otherwise "img-<first 8 hex of the media sha256>" (stable across runs).
func pickName(want string, listed bool, sha string, used map[string]bool) (string, string) {
	warn := ""
	name := want
	switch {
	case listed && !nameRe.MatchString(want):
		warn = fmt.Sprintf("sidecar name %q is not a valid image name (letters, digits, '.', '_', '-'); using a generated name", want)
		name = ""
	case listed && used[want]:
		warn = fmt.Sprintf("sidecar name %q is already used by another picture; using a generated name", want)
		name = ""
	}
	if name == "" {
		name = "img-" + sha[:8]
	}
	for used[name] {
		name += "-x"
	}
	used[name] = true
	return name, warn
}

// aspectString renders w:h reduced; a ratio near a small-integer one reads as
// that ratio (1920x1081 is 16:9).
func aspectString(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	r := float64(w) / float64(h)
	for den := 1; den <= 20; den++ {
		num := int(r*float64(den) + 0.5)
		if num > 0 && abs(float64(num)/float64(den)-r)/r < 0.01 {
			return strconv.Itoa(num) + ":" + strconv.Itoa(den)
		}
	}
	g := gcd(w, h)
	return fmt.Sprintf("%d:%d", w/g, h/g)
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// renderPicture decodes raw, applies the crop, downsizes to the long edge and
// encodes JPEG (flattened onto white where the source has transparency).
func renderPicture(raw []byte, p picRef, opts BuildOptions) ([]byte, int, int, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("not a decodable raster picture: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxSourcePixels {
		return nil, 0, 0, fmt.Errorf("picture size %dx%d is outside the supported range", cfg.Width, cfg.Height)
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, 0, err
	}
	if p.hasCrp {
		src = cropImage(src, p.crop)
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > opts.LongEdge {
		w, h = max(1, w*opts.LongEdge/long), max(1, h*opts.LongEdge/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: opts.Quality}); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), w, h, nil
}

// cropImage applies an a:srcRect (l, t, r, b in 1/100000 of the source); a
// negative edge (padding) is ignored and an empty result keeps the original.
func cropImage(src image.Image, c [4]int) image.Image {
	b := src.Bounds()
	frac := func(v int) float64 { return float64(max(v, 0)) / 100000 }
	x0 := b.Min.X + int(frac(c[0])*float64(b.Dx()))
	y0 := b.Min.Y + int(frac(c[1])*float64(b.Dy()))
	x1 := b.Max.X - int(frac(c[2])*float64(b.Dx()))
	y1 := b.Max.Y - int(frac(c[3])*float64(b.Dy()))
	r := image.Rect(x0, y0, x1, y1)
	if r.Empty() || !r.In(b) {
		return src
	}
	type subImager interface {
		SubImage(image.Rectangle) image.Image
	}
	if s, ok := src.(subImager); ok {
		return s.SubImage(r)
	}
	return src
}

// readMember reads one named zip member under a size cap.
func readMember(members map[string]*zip.File, name string, limit int64) ([]byte, error) {
	f, ok := members[name]
	if !ok {
		return nil, fmt.Errorf("deck has no member %q", name)
	}
	if int64(f.UncompressedSize64) > limit {
		return nil, fmt.Errorf("member %q is %d bytes, over the %d-byte cap", name, f.UncompressedSize64, limit)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("member %q is over the %d-byte cap", name, limit)
	}
	if utils.IsXMLPartName(name) {
		data = utils.DecodeXMLPart(data)
	}
	return data, nil
}

type relationship struct {
	ID     string `xml:"Id,attr"`
	Target string `xml:"Target,attr"`
	Mode   string `xml:"TargetMode,attr"`
}

func parseRels(members map[string]*zip.File, relsName, baseDir string) (map[string]string, error) {
	raw, err := readMember(members, relsName, maxRelsBytes)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Rels []relationship `xml:"Relationship"`
	}
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", relsName, err)
	}
	out := map[string]string{}
	for _, r := range doc.Rels {
		if strings.EqualFold(r.Mode, "External") {
			continue
		}
		if t, ok := resolveTarget(baseDir, r.Target); ok {
			out[r.ID] = t
		}
	}
	return out, nil
}

// resolveTarget turns a relationship Target into a clean zip member name, or
// reports false when it leaves the package.
func resolveTarget(baseDir, target string) (string, bool) {
	target = strings.ReplaceAll(target, `\`, "/")
	var full string
	if strings.HasPrefix(target, "/") {
		full = path.Clean(strings.TrimPrefix(target, "/"))
	} else {
		full = path.Clean(path.Join(baseDir, target))
	}
	if full == "." || full == ".." || strings.HasPrefix(full, "../") || strings.HasPrefix(full, "/") {
		return "", false
	}
	return full, true
}

var rasterExt = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true}

// firstPicturePerSlide lists, in slide order, the first raster p:pic of each slide.
func firstPicturePerSlide(members map[string]*zip.File) ([]picRef, []string, error) {
	presRels, err := parseRels(members, "ppt/_rels/presentation.xml.rels", "ppt")
	if err != nil {
		return nil, nil, fmt.Errorf("not a PowerPoint deck: %w", err)
	}
	presXML, err := readMember(members, "ppt/presentation.xml", maxSlideXMLBytes)
	if err != nil {
		return nil, nil, fmt.Errorf("not a PowerPoint deck: %w", err)
	}
	var out []picRef
	var warnings []string
	for i, rid := range slideRelIDs(presXML) {
		slide, ok := presRels[rid]
		if !ok {
			continue
		}
		ref, warn := slidePicture(members, slide, i+1)
		if warn != "" {
			warnings = append(warnings, warn)
		}
		if ref != nil {
			out = append(out, *ref)
		}
	}
	return out, warnings, nil
}

// slideRelIDs returns the r:id of every p:sldId in presentation order.
func slideRelIDs(presXML []byte) []string {
	dec := xml.NewDecoder(bytes.NewReader(presXML))
	var ids []string
	for {
		tok, err := dec.Token()
		if err != nil {
			return ids
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sldId" {
			for _, a := range se.Attr {
				if a.Name.Local == "id" && strings.Contains(a.Name.Space, "relationships") {
					ids = append(ids, a.Value)
				}
			}
		}
	}
}

// slidePicture finds the first raster p:pic of one slide.
func slidePicture(members map[string]*zip.File, slide string, num int) (*picRef, string) {
	raw, err := readMember(members, slide, maxSlideXMLBytes)
	if err != nil {
		return nil, fmt.Sprintf("slide %d: %v", num, err)
	}
	rels, err := parseRels(members, path.Join(path.Dir(slide), "_rels", path.Base(slide)+".rels"), path.Dir(slide))
	if err != nil {
		return nil, fmt.Sprintf("slide %d: %v", num, err)
	}
	for _, pic := range slidePics(raw) {
		media, ok := rels[pic.embed]
		if !ok || !rasterExt[strings.ToLower(path.Ext(media))] {
			continue
		}
		ref := &picRef{slide: num, media: media, crop: pic.crop, hasCrp: pic.hasCrop}
		return ref, ""
	}
	return nil, ""
}

type slidePic struct {
	embed   string
	crop    [4]int
	hasCrop bool
}

// setEmbed records the blip's r:embed relationship id.
func (p *slidePic) setEmbed(attrs []xml.Attr) {
	for _, a := range attrs {
		if a.Name.Local == "embed" {
			p.embed = a.Value
		}
	}
}

// setCrop records the a:srcRect l/t/r/b insets.
func (p *slidePic) setCrop(attrs []xml.Attr) {
	p.hasCrop = true
	for _, a := range attrs {
		v, _ := strconv.Atoi(a.Value)
		switch a.Name.Local {
		case "l":
			p.crop[0] = v
		case "t":
			p.crop[1] = v
		case "r":
			p.crop[2] = v
		case "b":
			p.crop[3] = v
		}
	}
}

// slidePics lists the p:pic elements of a slide in document order with their
// blip relationship id and a:srcRect.
func slidePics(slideXML []byte) []slidePic {
	dec := xml.NewDecoder(bytes.NewReader(slideXML))
	var out []slidePic
	depth, picDepth := 0, -1
	var cur slidePic
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch {
			case t.Name.Local == "pic" && picDepth < 0:
				picDepth, cur = depth, slidePic{}
			case picDepth >= 0 && t.Name.Local == "blip":
				cur.setEmbed(t.Attr)
			case picDepth >= 0 && t.Name.Local == "srcRect":
				cur.setCrop(t.Attr)
			}
		case xml.EndElement:
			if picDepth == depth {
				if cur.embed != "" {
					out = append(out, cur)
				}
				picDepth = -1
			}
			depth--
		}
	}
}
