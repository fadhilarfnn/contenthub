"""Unit tests for services/media-worker-py against contracts/dsl-rules/safe-zone.rules.json."""

from __future__ import annotations

import sys
import unittest
from pathlib import Path

WORKER_ROOT = Path(__file__).resolve().parents[1]
REPO_ROOT = WORKER_ROOT.parents[1]
sys.path.insert(0, str(WORKER_ROOT))

from app.safe_zone import BoundingBox, evaluate_safe_zone, load_safe_zone_contract  # noqa: E402
from app.sentiment import classify_comment_sentiment  # noqa: E402


class MediaWorkerContractTests(unittest.TestCase):
    """Menguji kepatuhan evaluator Python terhadap kontrak JSON Safe Zone dan sentimen."""

    def setUp(self) -> None:
        self.contract = load_safe_zone_contract(
            REPO_ROOT / "contracts" / "dsl-rules" / "safe-zone.rules.json"
        )

    def test_tiktok_safe_center_box_passes(self) -> None:
        safe_box = BoundingBox(x=160, y=320, width=520, height=300)
        violations = evaluate_safe_zone("tiktok", safe_box, self.contract)
        self.assertEqual(violations, [])

    def test_tiktok_right_rail_and_bottom_caption_trigger_hard_rules(self) -> None:
        overlapping_box = BoundingBox(x=500, y=1100, width=420, height=300)
        violations = evaluate_safe_zone("tiktok", overlapping_box, self.contract)
        rule_ids = {item.rule_id for item in violations}
        self.assertIn("RULE-SAFE-TT-001", rule_ids)
        self.assertIn("RULE-SAFE-TT-002", rule_ids)

    def test_instagram_disclaimer_enforces_verified_40_percent_bottom_clearance(self) -> None:
        low_box = BoundingBox(x=120, y=950, width=600, height=250)  # y_end = 1200 > 1152
        without_disclaimer = evaluate_safe_zone(
            "instagram_reels", low_box, self.contract, has_disclaimer=False
        )
        with_disclaimer = evaluate_safe_zone(
            "instagram_reels", low_box, self.contract, has_disclaimer=True
        )
        self.assertEqual([v.rule_id for v in without_disclaimer], [])
        self.assertEqual([v.rule_id for v in with_disclaimer], ["RULE-SAFE-IG-001"])

    def test_confused_comment_flags_dsl_analogy_review(self) -> None:
        prediction = classify_comment_sentiment("Penjelasannya bikin bingung dan kurang jelas")
        self.assertEqual(prediction.label, "negative")
        self.assertTrue(prediction.flagged_for_dsl_review)


if __name__ == "__main__":
    unittest.main()
