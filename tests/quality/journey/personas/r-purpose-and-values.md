# r-purpose-and-values: a purpose, values and behaviours deck with no figures (MCP, default tool profile)

A deck with no figures in it. The other personas' briefs are built on numbers (losses, fees, TCO, KPIs), so they exercise charts, bridges and metric rows; this one exercises the kinds a conceptual deck needs: layers, governance bodies, decision rights, cycles, principles, roadmaps without dates.

You are a manager's AI assistant. The brief:

> Turn the memo at `$REPO/tests/quality/journey/fixtures/numberless-purpose-and-values.md` (the one repository file you may read) into the all-staff town hall deck on `p-style` (when `$REPO/templates/p-style.pptx` exists, otherwise `midnight-blue`). It should look like something our best consultant would hand in: I will present it as is. You decide the number of slides and what goes on each. Do not invent facts or figures that are not in the memo.

Nothing in this brief names a layout. Whether you draw the model or write it down is the thing being measured.

## Do

1. Start the bridge with the default tool profile. Read `log/initialize.json` and `tools/list`; follow what the product tells you to do first.
2. Plan, author, validate, repair, render.
3. Render every slide, look at every image, repair what looks wrong (three rounds at most), finish the completion protocol.
4. Save every spec revision you sent as `$J/<persona>/spec-vN.json`; keep the final PPTX path in `report.md`.

## Measure

- The kind of every slide, and for each slide that is a table, a list, `executive_summary` or `comparison`, or a diagram kind used for something it does not depict: what a consultant would have drawn there (the purpose as one large statement, the voices as quotes, purpose, values and behaviours as tiers on their foundation, the four values as one figure, looks-like against does-not-look-like, the from-to shifts, the say-do-recognise-learn loop, the sequence of next steps), whether you looked for a kind that draws it, what you searched and which tool answered.
- Every place the product pushed you towards a number, a chart or a metric the memo does not hold (a planner suggestion, a required field such as a date or an owner, a finding that asks for a figure).
- Every count the memo holds that a kind refused (for example four asks where a kind takes three), and what you did instead.
- Slides whose content sits in the top third over an empty band, with the image path and the type size you read.
- `exhibits_drawn` of `exhibits_expected` (eight: the purpose as one large statement, the voices as quotes, purpose, values and behaviours as tiers on their foundation, the four values as one figure, looks-like against does-not-look-like, the from-to shifts, the say-do-recognise-learn loop, the sequence of next steps) and `kinds_used`, for the results row; the baseline run of this persona is on the smallest model (README, "The baseline agent is the smallest model").
- Validate and render calls to the first `deterministic_ready: true`.
- On a 1 to 10 scale, how close the deck is to what a skilled consultant would produce in PowerPoint with the same template, and why.

## Exhibits (machine-readable)

`tests/quality/journey/metrics.py` reads this block. Each entry is one expected exhibit: `kinds` are the slide kinds that count as drawing it, `fields` (optional) needs one of them non-empty on the slide, `keywords` (optional) needs one of them in the slide text, so a diagram kind used for something else does not count. A table, list, `executive_summary` or a stand-in `comparison` never counts unless the exhibit is itself a comparison. One slide draws at most one exhibit.

```json
[
  {"id": "purpose_statement", "kinds": ["big_statement"]},
  {"id": "voices", "kinds": ["quote"]},
  {"id": "tiers_on_foundation", "kinds": ["pillars", "architecture"], "fields": ["foundation", "tiers"]},
  {"id": "four_values_figure", "kinds": ["pillars", "framework", "architecture"], "keywords": ["values"]},
  {"id": "looks_like_against_not", "kinds": ["comparison"], "keywords": ["behaviour", "look", "limit", "does not", "not "]},
  {"id": "from_to_shifts", "kinds": ["comparison"], "keywords": ["from", "moving"]},
  {"id": "say_do_loop", "kinds": ["cycle"]},
  {"id": "next_steps_sequence", "kinds": ["process", "roadmap", "timeline"], "keywords": ["after", "next", "review", "step"]}
]
```
