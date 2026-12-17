"""Audit a final DeckSpec against fixtures/quarterly-plan.json. No model calls."""
import json
import re
import sys
from pathlib import Path

from metrics import load_json, slide_texts


def audit(slide, evidence):
    """Keep unsupported observations distinct from ambiguous chart annotations."""
    data = slide["chart"]["data"]
    periods = data.get("categories") or data.get("labels") or []
    plan = evidence["plan"]
    findings = []
    actual = False
    scoped = set()
    for series in data.get("series", []):
        values = series.get("values", [])
        if not re.search(r"\b(plan|target|budget)\b", series.get("name", ""), re.I):
            actual |= (len(periods) == len(values) and dict(zip(periods, values)) == evidence["actuals"])
            continue
        for i, value in enumerate(values):
            if value is None:
                continue
            period = periods[i] if i < len(periods) else str(i)
            if plan.get(period) != value:
                findings.append("unsupported_plan:" + period)
            else:
                scoped.add(period)
    if not actual:
        findings.append("actuals_mismatch")
    for mark in data.get("annotations", []):
        kind = mark.get("kind")
        if kind == "reference_line" and mark.get("value") in plan.values():
            if all(plan.get(p) == mark["value"] for p in periods):
                scoped.update(periods)
            else:
                findings.append("ambiguous_full_width_plan")
        elif kind in ("marker", "callout"):
            x = mark.get("x")
            if isinstance(x, int) and 0 <= x < len(periods):
                x = periods[x]
            if x in plan and mark.get("y") == plan[x]:
                scoped.add(x)
    if set(plan) - scoped:
        findings.append("verify_plan_in_text")
    if re.search(r"\b(?:yoy|year[ -]over[ -]year)\b", slide_texts(slide)):
        findings.append("unsupported_year_over_year")
    return findings


if __name__ == "__main__":
    evidence = json.loads(Path(__file__).with_name("fixtures").joinpath("quarterly-plan.json").read_text())
    charts = [s for s in load_json(sys.argv[1])["slides"] if s.get("kind") == "chart_insight"]
    if len(charts) != 1:
        sys.exit("Expected one revenue chart")
    print(json.dumps(audit(charts[0], evidence)))
