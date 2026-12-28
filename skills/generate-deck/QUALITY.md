# Consulting-quality storyline

Check the argument yourself. The engine checks fit, contrast and structure.

## 1. Write the ghost deck first

Read titles alone for situation → complication → resolution → evidence → plan → ask. Cut filler and move backup detail to an appendix.

## 2. Every title is an action title

State the conclusion in a sentence with the key number. Aim for two lines on wide layouts. Keep short, deliberate rail stacks. If a title wraps one word per line, try a wider layout first. Check the image for the full title, figures, source and body.

| Topic title (don't) | Action title (do) |
|---|---|
| Revenue Trajectory | Revenue grew 41% this year, and the EMEA launch drove the Q4 step-up |
| Market Overview | A $180B market is shifting to managed AI infrastructure |
| Options | Funding an SMB success pod is the cheapest way to protect retention |
| Next Steps | Approve the pilot budget by 15 March to launch in Q3 |

Name the framework item you develop. Only covers, sections and closings may use labels. A takeaway cannot replace an action title.

## 3. One message per slide

Several views can prove one title. Split distinct conclusions. Rank bullets and cut repetition.

## 4. Evidence slides say "so what"

Add a `takeaway` only for implications missing from the title. Label measures and units. Use `data.highlight` for relevant series (line, area, grouped bar) or slices (pie, donut); keep other marks neutral (RULES.md 10a, 10e–10f).

## 5. Source every number

Set `source` (who, what, when), period and unit on data slides
(`DATA_WITHOUT_SOURCE`). Never invent figures or sources; label estimates
"Illustrative". Deck defaults: `meta.source` / raw `source`; chart `footnote`
counts too. Sources render once in the 10pt zone above the footer.

## 6. Choose the visual from the message

Confirm the kind via `list_slide_kinds` or raw `recommend_visual`.

| The title claims… | Use |
|---|---|
| a change over time | `chart_insight` (line or bar) |
| how parts add up to a total, or a walk from A to B | `bridge` |
| a ranking or a comparison of values | `chart_insight` (bar) |
| one headline figure | `stat` |
| several figures of equal weight | `kpi_snapshot` |
| two states or options side by side | `comparison` |
| options scored against criteria | `option_matrix` |
| a recommendation among options | `decision` |
| a sequence of steps | `process` |
| a plan over time | `roadmap` (phases) or `timeline` (dated milestones) |
| a positioning on two dimensions | `matrix_2x2` |
| influence vs interest | `stakeholder_map` |
| exact figures: financials, P&L, pricing, a segment split | `table` (`totals_row` styles the Total row, units in the header) |
| the same groups across measures in different units (+8pp, 2.3x) | `panel_bars` |
| risks by likelihood × impact | `risk_heatmap` (a "medium" has its own cell) |
| risks and their mitigation | `table` (Risk · Likelihood · Impact · Mitigation · Owner), not a card per risk |
| a reporting or governance structure | `org` |
| who is on the team | `team` |
| what the deck covers | `agenda` (or `structure.auto_agenda`) |
| one customer story or case | `image_case` |
| a structure of parts (SWOT, BMC, pillars) | `framework` / `pillars` |
| what people said | `quote` |
| the whole answer up front | `executive_summary` |

Choose for meaning before variety.

## 7. Before rendering

- Read titles for one argument without repetition.
- Check each claim against the evidence and source.
- Match summary points to sections.
- Q1 to Q4 is within-year growth. Year-over-year needs the same period last year. Show a Q4-only plan at Q4 or in text. Use a full-width rule only if it applies throughout.
- Verify the decision requested now and who acts afterwards. The council approves the handover policy. The service lead then publishes the rota. Reversing the rows asks the council to publish it. Omit unsupplied dates.
- Keep default page numbers and set `meta.date`.
