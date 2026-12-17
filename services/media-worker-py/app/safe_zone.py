# ============================================================
# File      : safe_zone.py
# Proyek    : ContentHub (services/media-worker-py)
# Deskripsi : Pemeriksa geometri UI Safe Zone berbasis kontrak contracts/dsl-rules/safe-zone.rules.json
# Dibuat    : scaffoldev v0.2.0, 2026-12-16
# ============================================================

"""Evaluator geometri UI Safe Zone bebas hardcode untuk frame video vertikal 9:16."""

from __future__ import annotations

import json
from dataclasses import dataclass
from pathlib import Path
from typing import Any


@dataclass(frozen=True)
class BoundingBox:
    """Kotak pembatas elemen overlay teks/logo dalam ruang piksel asli video."""

    x: int
    y: int
    width: int
    height: int

    @property
    def x_end(self) -> int:
        """Koordinat tepi kanan kotak pembatas."""
        return self.x + self.width

    @property
    def y_end(self) -> int:
        """Koordinat tepi bawah kotak pembatas."""
        return self.y + self.height


@dataclass(frozen=True)
class SafeZoneViolation:
    """Rincian pelanggaran satu aturan UI Safe Zone lengkap dengan sitasi sumber primer."""

    rule_id: str
    severity: str
    verification_status: str
    message: str
    citation: str
    reference_path: str


def load_safe_zone_contract(rules_file: Path) -> dict[str, Any]:
    """Membaca kontrak JSON spesifikasi UI Safe Zone dari disk."""
    with rules_file.open("r", encoding="utf-8") as handle:
        data: dict[str, Any] = json.load(handle)
    return data


def normalize_box_to_reference_canvas(
    box: BoundingBox,
    frame_width: int,
    frame_height: int,
    ref_width: int,
    ref_height: int,
) -> BoundingBox:
    """Menormalisasi koordinat piksel frame ke kanvas referensi kontrak (1080x1920)."""
    if frame_width <= 0 or frame_height <= 0:
        raise ValueError("frame_width and frame_height must be positive integers")

    scale_x = ref_width / frame_width
    scale_y = ref_height / frame_height
    return BoundingBox(
        x=round(box.x * scale_x),
        y=round(box.y * scale_y),
        width=round(box.width * scale_x),
        height=round(box.height * scale_y),
    )


def evaluate_safe_zone(
    platform: str,
    overlay_box: BoundingBox,
    contract: dict[str, Any],
    frame_width: int = 1080,
    frame_height: int = 1920,
    has_disclaimer: bool = False,
) -> list[SafeZoneViolation]:
    """Mengevaluasi kotak overlay terhadap seluruh aturan platform pada kontrak JSON."""
    canvas = contract["reference_canvas"]
    normalized = normalize_box_to_reference_canvas(
        overlay_box,
        frame_width=frame_width,
        frame_height=frame_height,
        ref_width=int(canvas["width_px"]),
        ref_height=int(canvas["height_px"]),
    )

    violations: list[SafeZoneViolation] = []
    for rule in contract.get("rules", []):
        if rule.get("platform") != platform:
            continue
        if _violates_check(normalized, rule["check"], has_disclaimer):
            violations.append(
                SafeZoneViolation(
                    rule_id=str(rule["id"]),
                    severity=str(rule["severity"]),
                    verification_status=str(rule["verification_status"]),
                    message=str(rule["message"]),
                    citation=str(rule["citation"]),
                    reference_path=str(rule["reference_path"]),
                )
            )
    return violations


def _violates_check(
    box: BoundingBox,
    check: dict[str, Any],
    has_disclaimer: bool,
) -> bool:
    """Memeriksa satu predikat geometri deklaratif dari file ruleset JSON."""
    check_type = str(check.get("type", ""))

    if check_type == "bounding_box_vertical":
        return box.y < int(check["y_min_px"]) or box.y_end > int(check["y_max_px"])

    if check_type == "bounding_box_horizontal":
        return box.x < int(check["x_min_px"]) or box.x_end > int(check["x_max_px"])

    if check_type == "disclaimer_bottom_clearance":
        if not has_disclaimer:
            return False
        return box.y_end > int(check["y_max_when_disclaimer_px"])

    if check_type == "bounding_box_envelope":
        return (
            box.x < int(check["x_min_px"])
            or box.x_end > int(check["x_max_px"])
            or box.y < int(check["y_min_px"])
            or box.y_end > int(check["y_max_px"])
        )

    return False
