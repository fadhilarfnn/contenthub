# ============================================================
# File      : main.py
# Proyek    : ContentHub (services/media-worker-py)
# Deskripsi : Endpoint HTTP internal worker (hanya dipanggil oleh Go worker via jaringan internal)
# Dibuat    : scaffoldev v0.2.0, 2026-12-16
# ============================================================

"""Entry point FastAPI internal untuk pemeriksaan UI Safe Zone dan sentimen komentar."""

from __future__ import annotations

import os
from dataclasses import asdict
from pathlib import Path
from typing import Any

from app.safe_zone import BoundingBox, evaluate_safe_zone, load_safe_zone_contract
from app.sentiment import classify_comment_sentiment

DEFAULT_RULES_DIR = Path(os.environ.get("DSL_RULES_DIR", "../../contracts/dsl-rules"))


def run_internal_safe_zone_check(payload: dict[str, Any], rules_dir: Path = DEFAULT_RULES_DIR) -> dict[str, Any]:
    """Handler murni untuk mengevaluasi payload kotak overlay terhadap kontrak JSON."""
    contract = load_safe_zone_contract(rules_dir / "safe-zone.rules.json")
    box = BoundingBox(
        x=int(payload["x"]),
        y=int(payload["y"]),
        width=int(payload["width"]),
        height=int(payload["height"]),
    )
    violations = evaluate_safe_zone(
        platform=str(payload["platform"]),
        overlay_box=box,
        contract=contract,
        frame_width=int(payload.get("frame_width", 1080)),
        frame_height=int(payload.get("frame_height", 1920)),
        has_disclaimer=bool(payload.get("has_disclaimer", False)),
    )
    return {
        "passed": not any(item.severity == "HARD_RULE" for item in violations),
        "violations": [asdict(item) for item in violations],
    }


def run_internal_sentiment_check(comment_body: str) -> dict[str, Any]:
    """Handler murni untuk mengklasifikasikan sentimen satu komentar."""
    return asdict(classify_comment_sentiment(comment_body))


try:
    from fastapi import FastAPI

    app = FastAPI(title="ContentHub Media & Sentiment Internal Worker", version="0.1.0")

    @app.get("/healthz")
    def healthz() -> dict[str, str]:
        """Pemeriksaan kesehatan container internal."""
        return {"service": "contenthub-media-worker-py", "status": "ok"}

    @app.post("/internal/safe-zone/check")
    def check_safe_zone_endpoint(payload: dict[str, Any]) -> dict[str, Any]:
        """Endpoint internal evaluasi UI Safe Zone."""
        return run_internal_safe_zone_check(payload)

    @app.post("/internal/sentiment/classify")
    def classify_sentiment_endpoint(payload: dict[str, str]) -> dict[str, Any]:
        """Endpoint internal klasifikasi sentimen komentar."""
        return run_internal_sentiment_check(payload.get("body", ""))

except ImportError:
    app = None  # Memungkinkan pengujian unit Python murni dijalankan tanpa runtime FastAPI terpasang
