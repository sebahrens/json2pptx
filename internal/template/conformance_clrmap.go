package template

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const masterClrMapCheck = "Master color map is the identity (tx1=dk1, bg1=lt1)"

var masterClrMapRe = regexp.MustCompile(`<p:clrMap\s+([^/>]*)/?>`)

// identityClrMap is the mapping every light master declares. The engine's
// contrast, background and font-colour resolution hard-codes it (tx1 -> dk1,
// bg1 -> lt1, tx2 -> dk2, bg2 -> lt2), so a master that remaps any of these
// (a dark master: bg1="dk1" tx1="lt1") is resolved with inverted colours
// (go-slide-creator-xuqbu).
var identityClrMap = map[string]string{
	"bg1": "lt1", "tx1": "dk1", "bg2": "lt2", "tx2": "dk2",
	"accent1": "accent1", "accent2": "accent2", "accent3": "accent3",
	"accent4": "accent4", "accent5": "accent5", "accent6": "accent6",
	"hlink": "hlink", "folHlink": "folHlink",
}

// checkMasterColorMap warns for every slide master whose <p:clrMap> is not the
// identity mapping, naming the remapped attributes.
func checkMasterColorMap(reader *Reader) []ConformanceCheck {
	masters, _ := reader.ListFiles("ppt/slideMasters/slideMaster*.xml")
	sort.Strings(masters)
	var offenders []string
	for _, master := range masters {
		data, err := reader.ReadFile(master)
		if err != nil {
			continue
		}
		m := masterClrMapRe.FindSubmatch(data)
		if m == nil {
			continue
		}
		var diffs []string
		for _, kv := range clrMapAttrRe.FindAllStringSubmatch(string(m[1]), -1) {
			if want, ok := identityClrMap[kv[1]]; ok && kv[2] != want {
				diffs = append(diffs, fmt.Sprintf("%s=%s", kv[1], kv[2]))
			}
		}
		if len(diffs) > 0 {
			sort.Strings(diffs)
			offenders = append(offenders, fmt.Sprintf("%s (%s)", master, strings.Join(diffs, ", ")))
		}
	}
	if len(offenders) == 0 {
		return []ConformanceCheck{{Category: "theme", Check: masterClrMapCheck, Status: ConformanceStatusPass}}
	}
	return []ConformanceCheck{{Category: "theme", Check: masterClrMapCheck, Status: ConformanceStatusWarn,
		Detail: "the engine resolves tx1/bg1/tx2/bg2 as dk1/lt1/dk2/lt2, so text and backgrounds on a remapped master (a dark master) can come out inverted: " + strings.Join(offenders, "; ")}}
}
