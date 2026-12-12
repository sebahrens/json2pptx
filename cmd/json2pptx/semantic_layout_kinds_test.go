package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// Layout-native kinds end to end over the large designer-template fixture
// (go-slide-creator-w5h5k): a 3-member team slide renders into the Team 3
// layout's placeholders, a 5-member one keeps its pattern.
func renderTeamOnBig(t *testing.T, fx *bigtemplate.Fixture, n int) (slideXML, rels string, cr *semantic.CompileResult) {
	t.Helper()
	members := make([]any, n)
	for i := range members {
		members[i] = map[string]any{"name": fmt.Sprintf("Member%d", i+1), "role": "Partner", "bio": "Leads delivery."}
	}
	spec := &semantic.DeckSpec{Meta: semantic.DeckMeta{Title: "Deck"}, Slides: []semantic.SlideSpec{
		{Kind: semantic.KindTeam, Body: map[string]any{"title": "Our team", "members": members}},
	}}
	input, cr, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessOff})
	if err != nil {
		t.Fatal(err)
	}
	ro := RenderOptions{OutputDir: t.TempDir(), ResolvedTemplatePath: fx.WriteFile(t, "big.pptx"), StrictFit: "off"}
	bindSemanticKindLayouts(input, cr, ro)
	res, cleanup, err := RunPresentation(context.Background(), input, ro)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	data, err := os.ReadFile(res.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	pkg := readBigPackage(t, data)
	// The deck's one slide is the last slide part with the member text.
	for _, name := range pkg.names {
		if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") && strings.Contains(string(pkg.files[name]), "Member1") {
			slideXML = string(pkg.files[name])
			rels = string(pkg.files["ppt/slides/_rels/"+strings.TrimPrefix(name, "ppt/slides/")+".rels"])
		}
	}
	if slideXML == "" {
		t.Fatal("no slide carries the member text")
	}
	return slideXML, rels, cr
}

func TestSemanticTeamOnBoundLayoutRenders(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	team3, team4 := fx.ByKey("team-3"), fx.ByKey("team-4")

	xml, rels, cr := renderTeamOnBig(t, fx, 3)
	if !strings.Contains(rels, "/"+team3.ID+".xml") {
		t.Errorf("3 members should render on %s (Team 3): rels = %s", team3.ID, rels)
	}
	for _, want := range []string{"Member1", "Member3", "Leads delivery."} {
		if !strings.Contains(xml, want) {
			t.Errorf("slide lacks %q", want)
		}
	}
	// The rels check above proves the route; a clean bind raises no finding.
	for _, d := range cr.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticLayoutRoute) && d.Details["route"] == "layout" {
			t.Errorf("a clean bind raised %s", d.Message)
		}
	}

	if _, rels4, _ := renderTeamOnBig(t, fx, 4); !strings.Contains(rels4, "/"+team4.ID+".xml") {
		t.Errorf("4 members should render on %s (Team 4)", team4.ID)
	}

	// Five members: no layout holds them, so the pattern draws the slide.
	_, rels5, cr5 := renderTeamOnBig(t, fx, 5)
	if strings.Contains(rels5, "/"+team3.ID+".xml") || strings.Contains(rels5, "/"+team4.ID+".xml") {
		t.Errorf("5 members must not land on a team layout: %s", rels5)
	}
	patternRoute := false
	for _, d := range cr5.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticLayoutRoute) && d.Details["route"] == "pattern" {
			patternRoute = true
		}
	}
	if !patternRoute {
		t.Error("no SEMANTIC_LAYOUT_ROUTE pattern finding for 5 members")
	}
}
