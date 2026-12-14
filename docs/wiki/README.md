---
title: "json2pptx wiki: building consulting-grade decks with an agent"
type: section
summary: "Authoring guidance, worked consulting playbooks, and wiki navigation"
status: active
last_updated: "2026-10-25"
tags: [json2pptx, deck-authoring]
---

## json2pptx wiki: building consulting-grade decks with an agent

This wiki is for an agent (or the person steering one) that has to turn a
brief into a deck a partner would present: a pitch or proposal, a deals
document, a risk-consulting proposal, a technology-and-data business case or
a risk-assurance readout. It sits beside the agent skill
([`skills/generate-deck/`](https://github.com/sebahrens/json2pptx/blob/main/skills/generate-deck/SKILL.md), the contract
the engine enforces) and the contributor docs in [`docs/`](https://github.com/sebahrens/json2pptx/tree/main/docs) (how the engine
works). The wiki is the *how to use it well* layer: storyline, visual choice,
the MCP call path, and four worked decks that validate and render today.

Every YAML block in these pages that is a whole deck (`meta:` … `slides:`)
validates against the current build with no error finding
(`TestDocSemanticSnippetsValidateClean`); the four playbook decks under
[`examples/semantic/playbooks/`](https://github.com/sebahrens/json2pptx/tree/main/examples/semantic/playbooks) validate
the same way (`TestBundledSemanticExamplesValidateClean`) and are rendered
across `midnight-blue`, `modern-template` and any local template that joined the
test corpus (`docs/TESTING.md`) by the cross-template tests in `cmd/json2pptx`. If a page and the engine disagree,
the engine is right and the page has a bug: fix it in the same change.

## Reading order

| Page | Read it when |
|---|---|
| [Wiki engine and companion MCP](wiki-engine-and-deployment.md) | Deploy, connect and search this guidance through the companion engine; runtime state and packaging. |
| [Agent journey through the MCP](agent-mcp-journey.md) | First. The exact call sequence from `get_started` to `submit_visual_review`, what each response carries, the hidden tools worth calling by name, and the traps four product-only agent runs hit. |
| [Deck archetypes](deck-archetypes.md) | When you know the deliverable: nine canonical skeletons (proposal, strategy recommendation, CDD / IC paper, business case, steering committee, board paper, assurance readout, transformation roadmap, pre-read) mapped slide by slide onto kinds, with ghost decks. |
| [Storyline and structure](storyline-and-structure.md) | Before writing a single slide. Ghost deck, action titles, pyramid / SCQA, executive summary, the closer, appendix. |
| [Slide design rules](slide-design-rules.md) | What a partner-level reviewer checks: the Pyramid Principle's tests, dot-dash storyboard, title – exhibit – takeaway, chart choice by comparison, colour and density, the twelve failure modes and where the product catches them. |
| [Layout catalog](layout-catalog.md) | To see the whole menu: every kind with its forms, patterns by family with their reach, charts and diagrams, and how to preview each before authoring. |
| [Visual vocabulary](visual-vocabulary.md) | When choosing how a message should look: message → kind / pattern, by domain. |
| [The slide estate and segments](slide-estate-and-segments.md) | When one slide must carry two or three things: the ten `regions` arrangements, the nine region kinds, raw `compose`, content-sized versus filling blocks, the width at which each visual still draws, and the [full-slide SVG/PNG recipe](slide-estate-and-segments.md#7-a-complete-slide-supplied-as-svg-or-png). |
| [Split and complex layouts](split-and-complex-layouts.md) | The recipe book for those slides: chart beside narrative, bridge beside implication, status boards, before/after, photo with callouts, architecture rails, long tables, raw composites, a loop beside the words. |
| [Quality and review](quality-and-review.md) | Before claiming a deck is done: the gates, the ten-point rubric, the second-template pass, what the tools cannot see. |
| [Large designer templates](https://github.com/sebahrens/json2pptx/blob/main/docs/LARGE_TEMPLATES.md) | When the template has 20 or more layouts: onboarding a `layout_hints` catalog, addressing layouts and slots, what generation does to a big package. |
| [Troubleshooting](troubleshooting.md) | When a finding, a refusal or a render surprises you. |

Content-aware layout selection, paired quotes, focal crops and chart number formats are covered in the [layout catalog](layout-catalog.md), [slide design rules](slide-design-rules.md) and [quality guide](quality-and-review.md).

See [Consulting visual additions](consulting-visual-additions.md) for the new native kinds, chart contracts and selection alternatives.

## Playbooks (one worked deck each)

| Scenario | Page | Deck |
|---|---|---|
| Consulting pitch and deals (proposal, due diligence, IC paper) | [playbook-consulting-pitch-and-deals.md](playbook-consulting-pitch-and-deals.md) | [`deals-cdd-proposal.yaml`](https://github.com/sebahrens/json2pptx/blob/main/examples/semantic/playbooks/deals-cdd-proposal.yaml) |
| Risk consulting (ERM uplift, regulatory remediation, risk appetite) | [playbook-risk-consulting.md](playbook-risk-consulting.md) | [`risk-erm-uplift-proposal.yaml`](https://github.com/sebahrens/json2pptx/blob/main/examples/semantic/playbooks/risk-erm-uplift-proposal.yaml) |
| Technology and data (platform business case, architecture, migration) | [playbook-technology-and-data.md](playbook-technology-and-data.md) | [`tech-data-platform-business-case.yaml`](https://github.com/sebahrens/json2pptx/blob/main/examples/semantic/playbooks/tech-data-platform-business-case.yaml) |
| Risk assurance (ITGC / SOX readout, internal audit, controls) | [playbook-risk-assurance.md](playbook-risk-assurance.md) | [`assurance-itgc-readout.yaml`](https://github.com/sebahrens/json2pptx/blob/main/examples/semantic/playbooks/assurance-itgc-readout.yaml) |

Each playbook gives the audience and the ask, the storyline skeleton, a
slide-by-slide blueprint naming the DeckSpec kind for every slide, the domain's
own split and complex layouts, and the review points that matter for that
audience. The decks were authored by agents that saw only the product (no
source, no docs) in the journey harness under
[`tests/quality/journey/`](https://github.com/sebahrens/json2pptx/tree/main/tests/quality/journey) — personas `f` to `i` —
then tightened by hand.

## Three rules that outrank everything else here

1. **The storyline is the deliverable.** Write the action titles first and read
   them in sequence; if they do not argue the case on their own, no layout will.
2. **One slide, one message, one exhibit — unless several views prove the same
   title.** Then it is a split layout (`regions`, a raw `compose`), never two
   messages on one page.
3. **Images are truth.** `deterministic_ready: true` and a score of 100 mean the
   engine found nothing; they do not mean the slide looks right. Render every
   slide of the revision you ship and look at it, on the second template too.

## Render these pages' decks yourself

```bash
json2pptx semantic validate examples/semantic/playbooks/deals-cdd-proposal.yaml --templates-dir templates
json2pptx semantic render   examples/semantic/playbooks/deals-cdd-proposal.yaml --templates-dir templates --out /tmp/falcon.pptx
json2pptx render-thumbnails /tmp/falcon.pptx --out /tmp/falcon-slides/
```

Through the MCP server (`json2pptx mcp`), the same deck is `render_deck_spec`
with the file's contents as `spec` and `base_dir` set to the repository root
(asset paths inside the playbooks are relative to the YAML file).
