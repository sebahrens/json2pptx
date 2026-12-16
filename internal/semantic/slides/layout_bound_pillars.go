package slides

import (
	"fmt"
	"strconv"
)

// pillarSlots maps pillars onto a layout with a heading over a text per
// column (pillar_N.title, pillar_N.body; go-slide-creator-5ncpx). A house
// frame (objective, beam, foundation, roof badges) has no place in a column
// layout: a slide that carries one keeps its pattern.
func pillarSlots(in Input) ([]slotField, int, bool) {
	raw, _ := in.Body["pillars"].([]any)
	if len(raw) == 0 || pillarsCarryHouseFrame(in.Body) {
		return nil, 0, false
	}
	var fs []slotField
	for i, entry := range raw {
		item, _, problem, _ := parsePillar(entry, i)
		if problem != "" {
			return nil, 0, false
		}
		p, sem := "pillar_"+strconv.Itoa(i+1), fmt.Sprintf(".pillars[%d]", i)
		fs = addText(fs, p+".title", sem+".title", item.Title)
		fs = addImage(fs, p+".image", sem+".image", item.Image, item.Title)
		fs = addItemIcon(fs, p+".icon", sem+".icon", item.Icon, item.Image)
		if len(item.Body) > 0 {
			fs = append(fs, slotField{Slot: p + ".body", Sem: sem + ".body", Bullets: item.Body})
		}
	}
	return fs, len(raw), true
}
