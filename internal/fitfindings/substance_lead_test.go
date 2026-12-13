package fitfindings

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// go-slide-creator-b4npl: the words of a body_and_lead block are body words.
func TestSlideBodyWordCountCountsBodyAndLead(t *testing.T) {
	var slide deckinput.SlideInput
	raw := `{"slide_type":"content","content":[
	  {"placeholder_id":"title","type":"text","text_value":"Lead and bullets carry the words here"},
	  {"placeholder_id":"body","type":"body_and_lead","body_and_lead_value":{
	    "lead":"Revenue grew eight percent in the northern region this year",
	    "bullets":["Revenue grew eight percent","Margin held at thirty one percent"]}}]}`
	if err := json.Unmarshal([]byte(raw), &slide); err != nil {
		t.Fatal(err)
	}
	if got := SlideBodyWordCount(slide); got != 10+4+6 {
		t.Errorf("SlideBodyWordCount = %d, want 20", got)
	}
}
