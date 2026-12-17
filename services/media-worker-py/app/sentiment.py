# ============================================================
# File      : sentiment.py
# Proyek    : ContentHub (services/media-worker-py)
# Deskripsi : Klasifikasi sentimen komentar penonton & deteksi kebingungan materi (DSL feedback loop)
# Dibuat    : scaffoldev v0.2.0, 2026-12-16
# ============================================================

"""Modul inferensi sentimen komentar terisolasi (tanpa koneksi langsung ke PostgreSQL)."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Literal

SentimentLabel = Literal["positive", "neutral", "negative"]

_POSITIVE_CUES: tuple[str, ...] = (
    "jelas",
    "paham",
    "mudah",
    "bermanfaat",
    "bagus",
    "keren",
    "terima kasih",
    "mantap",
)

_NEGATIVE_OR_CONFUSED_CUES: tuple[str, ...] = (
    "bingung",
    "tidak paham",
    "gak paham",
    "clickbait",
    "kecepatan",
    "tertutup",
    "kurang jelas",
    "bohong",
)


@dataclass(frozen=True)
class SentimentPrediction:
    """Hasil klasifikasi satu komentar beserta flag review untuk analogi DSL berikutnya."""

    label: SentimentLabel
    confidence: float
    flagged_for_dsl_review: bool


def classify_comment_sentiment(comment_body: str) -> SentimentPrediction:
    """Mengklasifikasikan sentimen komentar (baseline deterministik sebelum model IndoBERT dimuat)."""
    lowered = comment_body.strip().lower()
    if not lowered:
        return SentimentPrediction(label="neutral", confidence=0.5, flagged_for_dsl_review=False)

    pos_hits = sum(1 for cue in _POSITIVE_CUES if cue in lowered)
    neg_hits = sum(1 for cue in _NEGATIVE_OR_CONFUSED_CUES if cue in lowered)

    if neg_hits > pos_hits:
        confidence = min(0.95, 0.65 + 0.10 * neg_hits)
        needs_dsl_review = any(token in lowered for token in ("bingung", "paham", "jelas", "clickbait"))
        return SentimentPrediction(
            label="negative",
            confidence=round(confidence, 3),
            flagged_for_dsl_review=needs_dsl_review,
        )

    if pos_hits > neg_hits:
        confidence = min(0.95, 0.65 + 0.10 * pos_hits)
        return SentimentPrediction(
            label="positive",
            confidence=round(confidence, 3),
            flagged_for_dsl_review=False,
        )

    return SentimentPrediction(label="neutral", confidence=0.6, flagged_for_dsl_review=False)
