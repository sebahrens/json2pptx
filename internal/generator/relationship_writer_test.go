package generator

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// writtenRelationshipsForTest reads the actual ZIP entry emitted by the live
// writer so relationship assertions cover the serialization boundary too.
func writtenRelationshipsForTest(t *testing.T, ctx *singlePassContext, slideNum int, layout string) pptx.RelationshipsXML {
	t.Helper()
	var output bytes.Buffer
	ctx.outputWriter = zip.NewWriter(&output)
	if err := ctx.writeNewSlideRelationships(slideNum, layout); err != nil {
		t.Fatal(err)
	}
	if err := ctx.outputWriter.Close(); err != nil {
		t.Fatal(err)
	}
	data := testutil.EntryBytes(t, testutil.OpenZipBytes(t, output.Bytes()), SlideRelsPath(slideNum))
	var rels pptx.RelationshipsXML
	if err := xml.Unmarshal(data, &rels); err != nil {
		t.Fatal(err)
	}
	return rels
}
