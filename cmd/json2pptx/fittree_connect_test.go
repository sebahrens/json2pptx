package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

func fitTreeStripGrid(t *testing.T) *ShapeGridInput {
	t.Helper()
	cell := `{"shape":{"geometry":"rect","fill":"none","text":{"vertical_align":"t","align":"ctr","paragraphs":[` +
		`{"content":"91.4%","size":44,"bold":true,"figure":true},{"content":"On-time dispatch","size":18}]}}}`
	raw := `{"rows":[{"max_height":110,"cells":[` + cell + `,` + cell + `,` + cell + `]}]}`
	var in ShapeGridInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	return &in
}

func writtenText(out *ShapeGridResult) string {
	var sb strings.Builder
	for _, s := range out.Shapes {
		sb.Write(s)
	}
	return sb.String()
}

// What the fit pass decides reaches the XML a slide block is written as: the
// fitted tree, not the tree resolved before the pass, is what is emitted.
func TestFitTreeResultIsWhatTheBlockIsWrittenAs(t *testing.T) {
	zone := fitTreeParityZone()
	t.Setenv(gridgeom.FitTreeEnvVar, "0")
	off := writtenText(generatedCells(t, fitTreeStripGrid(t), zone))
	t.Setenv(gridgeom.FitTreeEnvVar, "1")
	on := writtenText(generatedCells(t, fitTreeStripGrid(t), zone))
	if !strings.Contains(off, `sz="4400"`) {
		t.Fatalf("unfitted strip lost its 44pt figure: %.300s", off)
	}
	if strings.Contains(on, `sz="4400"`) || !strings.Contains(on, `sz="5`) {
		t.Errorf("fitted strip still writes the 44pt figure; the pass's result did not reach the XML")
	}
}

// A grid's fit policy is read from what its pattern stamped on the input, and
// a takeaway band under the zone reaches the fit parameters through the grid.
func TestFitPolicyAndTakeawayReachTheGrid(t *testing.T) {
	in := fitTreeStripGrid(t)
	in.FitPolicy = "none"
	zone := fitTreeParityZone()
	zone.TakeawayBelow = true
	p, err := prepareShapeGrid(in, nil, zone, zone.SlideWidth, zone.SlideHeight, nil, true)
	if err != nil || p == nil {
		t.Fatalf("prepare: %v", err)
	}
	if p.grid.FitPolicy != shapegrid.FitNone {
		t.Errorf("policy %v, want FitNone", p.grid.FitPolicy)
	}
	if !p.grid.TakeawayBelow {
		t.Error("TakeawayBelow was not carried from the zone to the grid")
	}
	if sg := gridgeom.StructuralGrid(in, nil, zone, zone.SlideWidth, zone.SlideHeight); sg == nil || sg.FitPolicy != shapegrid.FitNone || !sg.TakeawayBelow {
		t.Errorf("the preflight grid disagrees with the written one: %+v", sg)
	}
}
