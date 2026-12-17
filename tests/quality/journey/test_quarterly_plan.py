import json
import sys
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
from quarterly_plan import audit


class QuarterlyPlan(unittest.TestCase):
    def setUp(self):
        self.evidence = json.loads((HERE / "fixtures/quarterly-plan.json").read_text())
        self.data = {"categories": ["Q1", "Q2", "Q3", "Q4"],
                     "series": [{"name": "Revenue", "values": [34, 40, 44, 48]}]}
        self.slide = {"chart": {"data": self.data}, "insights": ["Revenue grew 41% from Q1 to Q4."]}

    def test_point_and_period(self):
        self.data["annotations"] = [{"kind": "marker", "x": "Q4", "y": 42, "label": "Q4 plan"}]
        self.assertEqual(audit(self.slide, self.evidence), [])
        self.slide["insights"] = ["Revenue grew 41% year-over-year."]
        self.assertEqual(audit(self.slide, self.evidence), ["unsupported_year_over_year"])

    def test_full_width_rule_depends_on_source(self):
        self.data["annotations"] = [{"kind": "reference_line", "value": 42, "label": "Plan"}]
        self.assertEqual(audit(self.slide, self.evidence), ["ambiguous_full_width_plan", "verify_plan_in_text"])
        self.evidence["plan"] = dict.fromkeys(self.data["categories"], 42)
        self.assertEqual(audit(self.slide, self.evidence), [])

    def test_fabricated_targets(self):
        self.data["series"].append({"name": "Plan", "values": [42, 42, 42, 42]})
        self.assertEqual(audit(self.slide, self.evidence), ["unsupported_plan:Q1", "unsupported_plan:Q2",
                                                          "unsupported_plan:Q3"])
