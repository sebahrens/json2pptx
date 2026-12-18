package semantic

import (
	"encoding/json"
	"fmt"

	"gopkg.in/yaml.v3"
)

// footer_date takes a string or false. false is the off-switch: with no
// meta.chrome the footer shows meta.date, and an author who wants no date had
// no way to say so (a boolean was refused as "must be a string"; bench
// 2026-12-18, go-slide-creator-39384). true reads as "the default".

// UnmarshalJSON decodes a chrome block whose footer_date is a string or a
// boolean.
func (c *ChromeSpec) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	date, has := fields["footer_date"]
	delete(fields, "footer_date")
	rest, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	type plain ChromeSpec
	if err := json.Unmarshal(rest, (*plain)(c)); err != nil {
		return err
	}
	c.FooterDate, c.FooterDateOff = "", false
	if !has || string(date) == "null" {
		return nil
	}
	var v any
	if err := json.Unmarshal(date, &v); err != nil {
		return err
	}
	return c.setFooterDate(v)
}

// UnmarshalYAML decodes a chrome block whose footer_date is a string or a
// boolean.
func (c *ChromeSpec) UnmarshalYAML(n *yaml.Node) error {
	type plain ChromeSpec
	rest := *n
	var date *yaml.Node
	if n.Kind == yaml.MappingNode {
		rest.Content = nil
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == "footer_date" {
				date = n.Content[i+1]
				continue
			}
			rest.Content = append(rest.Content, n.Content[i], n.Content[i+1])
		}
	}
	if err := rest.Decode((*plain)(c)); err != nil {
		return err
	}
	c.FooterDate, c.FooterDateOff = "", false
	if date == nil {
		return nil
	}
	var v any
	if err := date.Decode(&v); err != nil {
		return err
	}
	return c.setFooterDate(v)
}

func (c *ChromeSpec) setFooterDate(v any) error {
	switch d := v.(type) {
	case nil:
	case string:
		c.FooterDate = d
	case bool:
		c.FooterDateOff = !d
	case int, int64, float64:
		c.FooterDate = fmt.Sprint(d)
	default:
		return fmt.Errorf("footer_date must be a string, or false to show no date; got %T", v)
	}
	return nil
}
