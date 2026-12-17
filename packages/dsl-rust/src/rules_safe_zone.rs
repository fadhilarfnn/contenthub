// ============================================================
// File      : rules_safe_zone.rs
// Proyek    : ContentHub (packages/dsl-rust)
// Deskripsi : Evaluator geometri UI Safe Zone bebas hardcode (TikTok, YouTube Shorts, IG Reels)
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

use crate::ast::OverlayBox;
use crate::contracts::{ReferenceCanvas, SafeZoneCheckSpec, SafeZoneContract};
use crate::error::DslError;

/// Menormalisasi kotak overlay dari resolusi frame sumber ke kanvas referensi kontrak (1080x1920).
pub fn normalize_box_to_canvas(
    overlay: OverlayBox,
    frame_width: i64,
    frame_height: i64,
    canvas: &ReferenceCanvas,
) -> Result<OverlayBox, DslError> {
    if frame_width <= 0 || frame_height <= 0 {
        return Err(DslError::InvalidCanvasDimensions {
            width: frame_width,
            height: frame_height,
        });
    }
    if overlay.width <= 0 || overlay.height <= 0 || overlay.x < 0 || overlay.y < 0 {
        return Err(DslError::InvalidOverlayBox {
            detail: format!(
                "x={}, y={}, width={}, height={} must be non-negative with positive size",
                overlay.x, overlay.y, overlay.width, overlay.height
            ),
        });
    }

    let scale_x = canvas.width_px as f64 / frame_width as f64;
    let scale_y = canvas.height_px as f64 / frame_height as f64;

    Ok(OverlayBox {
        x: (overlay.x as f64 * scale_x).round() as i64,
        y: (overlay.y as f64 * scale_y).round() as i64,
        width: (overlay.width as f64 * scale_x).round() as i64,
        height: (overlay.height as f64 * scale_y).round() as i64,
    })
}

/// Memeriksa keberadaan platform di kontrak dan mengevaluasi satu predikat geometri Safe Zone.
pub fn ensure_known_platform(platform: &str, contract: &SafeZoneContract) -> Result<(), DslError> {
    if contract.platforms.contains_key(platform) {
        return Ok(());
    }
    Err(DslError::UnknownPlatform {
        platform: platform.to_string(),
    })
}

/// Mengembalikan rincian pelanggaran apabila kotak ternormalisasi melanggar predikat kontrak.
pub fn evaluate_safe_zone_check(
    normalized: OverlayBox,
    check: &SafeZoneCheckSpec,
    has_disclaimer: bool,
) -> Option<String> {
    match check {
        SafeZoneCheckSpec::BoundingBoxVertical { y_min_px, y_max_px } => {
            if normalized.y < *y_min_px || normalized.y_end() > *y_max_px {
                Some(format!(
                    "Rentang vertikal overlay Y={}..{}px keluar dari batas aman {}..{}px.",
                    normalized.y,
                    normalized.y_end(),
                    y_min_px,
                    y_max_px
                ))
            } else {
                None
            }
        }
        SafeZoneCheckSpec::BoundingBoxHorizontal { x_min_px, x_max_px } => {
            if normalized.x < *x_min_px || normalized.x_end() > *x_max_px {
                Some(format!(
                    "Rentang horizontal overlay X={}..{}px keluar dari batas aman {}..{}px.",
                    normalized.x,
                    normalized.x_end(),
                    x_min_px,
                    x_max_px
                ))
            } else {
                None
            }
        }
        SafeZoneCheckSpec::DisclaimerBottomClearance {
            y_max_when_disclaimer_px,
        } => {
            if has_disclaimer && normalized.y_end() > *y_max_when_disclaimer_px {
                Some(format!(
                    "Tepi bawah overlay Y={}px melampaui batas disclaimer Y<={}px.",
                    normalized.y_end(),
                    y_max_when_disclaimer_px
                ))
            } else {
                None
            }
        }
        SafeZoneCheckSpec::BoundingBoxEnvelope {
            x_min_px,
            x_max_px,
            y_min_px,
            y_max_px,
        } => {
            let outside_x = normalized.x < *x_min_px || normalized.x_end() > *x_max_px;
            let outside_y = normalized.y < *y_min_px || normalized.y_end() > *y_max_px;
            if outside_x || outside_y {
                Some(format!(
                    "Overlay ({}..{}px, {}..{}px) keluar dari envelope aman ({}..{}px, {}..{}px).",
                    normalized.x,
                    normalized.x_end(),
                    normalized.y,
                    normalized.y_end(),
                    x_min_px,
                    x_max_px,
                    y_min_px,
                    y_max_px
                ))
            } else {
                None
            }
        }
    }
}
