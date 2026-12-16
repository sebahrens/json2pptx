package slides

import (
	"fmt"
	"strconv"
)

// Repeated slot groups (go-slide-creator-86moj): a designer layout built from
// one group per item (a heading over a text, an icon over a label) takes a list
// or a process item by item. The binder names each group's slots
// item_N.title|body and step_N.label, N counting entries from 1; the template
// side (semantic.groupBindings) maps them onto the layout's placeholders.

// plainListSlots maps a plain_list onto heading-over-text groups: the item's
// lead in the heading, its support line in the text.
func plainListSlots(in Input) ([]slotField, int, bool) {
	items := PlainListItems(in.Body)
	if len(items) == 0 {
		return nil, 0, false
	}
	var fs []slotField
	for i, it := range items {
		p, sem := "item_"+strconv.Itoa(i+1), fmt.Sprintf(".items[%d]", i)
		fs = addText(fs, p+".title", sem+".lead", it.Lead)
		fs = addText(fs, p+".body", sem+".support", it.Support)
	}
	return fs, len(items), true
}

// processSlots maps a process onto one text box per step (a column layout with
// an icon over each label): the step's label, with its description after it.
// A process that branches or runs in lanes is a flow diagram, not a row of
// boxes, and keeps its drawn form.
func processSlots(in Input) ([]slotField, int, bool) {
	steps := ProcessStepDetails(in.Body)
	if len(steps) == 0 || processBranches(steps) {
		return nil, 0, false
	}
	var fs []slotField
	for i, s := range steps {
		if s.Lane != "" {
			return nil, 0, false
		}
		n, sem := "step_"+strconv.Itoa(i+1), fmt.Sprintf(".steps[%d]", i)
		fs = addText(fs, n+".label", sem, s.stepText())
		fs = addImage(fs, n+".image", sem+".image", s.Image, s.Label)
		fs = addItemIcon(fs, n+".icon", sem+".icon", s.Icon, s.Image)
	}
	return fs, len(steps), true
}
