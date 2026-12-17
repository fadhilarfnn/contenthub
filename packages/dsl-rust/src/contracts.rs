// ============================================================
// File      : contracts.rs
// Proyek    : ContentHub (packages/dsl-rust)
// Deskripsi : Skema kontrak Serde bertipe ketat yang mencerminkan contracts/dsl-rules/*.json
//             (Nol parameter hardcode di kode evaluator — Ruleset as Data)
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;

use crate::error::DslError;

/// Tingkat ketegasan aturan sesuai `contracts/openapi.yaml` (`ValidationSeverity`).
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub enum ValidationSeverity {
    #[serde(rename = "HARD_RULE")]
    HardRule,
    #[serde(rename = "GUIDELINE")]
    Guideline,
}

impl ValidationSeverity {
    /// Mengembalikan representasi string kanonik sesuai kontrak OpenAPI.
    pub fn as_str(&self) -> &'static str {
        match self {
            Self::HardRule => "HARD_RULE",
            Self::Guideline => "GUIDELINE",
        }
    }
}

/// Kontrak ruleset naskah (`education.rules.json` & `hook-stack.rules.json`).
#[derive(Debug, Clone, Deserialize)]
pub struct ScriptRulesetContract {
    pub schema_version: String,
    pub ruleset_id: String,
    pub content_type: String,
    pub index_reference: String,
    pub rules: Vec<ScriptRuleDefinition>,
}

/// Satu entri aturan evaluasi naskah berbasis bukti beserta sitasi primer.
#[derive(Debug, Clone, Deserialize)]
pub struct ScriptRuleDefinition {
    pub id: String,
    pub ref_id: String,
    pub verification_status: String,
    pub name: String,
    pub severity: ValidationSeverity,
    pub weight: u32,
    pub check: ScriptCheckSpec,
    pub message: String,
    pub citation: String,
    pub reference_path: String,
}

/// Predikat deklaratif untuk aturan naskah DSL (exhaustively checked at compile time).
#[derive(Debug, Clone, Deserialize)]
#[serde(tag = "type", rename_all = "snake_case")]
pub enum ScriptCheckSpec {
    RequireOpeningBlock {
        target_block: String,
        #[serde(default)]
        max_start_sec: Option<f64>,
        #[serde(default)]
        max_end_sec: Option<f64>,
    },
    RequireAnyBlock {
        accepted_blocks: Vec<String>,
    },
    RequireHookModalityCues {
        target_block: String,
        required_submarkers: Vec<String>,
    },
    RequireBlockOrder {
        anchor_block: String,
        required_after: String,
    },
    ForbidFillerPhrases {
        target_blocks: Vec<String>,
        forbidden_patterns: Vec<String>,
    },
    RequireSignalingCue {
        source_block: String,
        required_markers: Vec<String>,
    },
    MaxTextOverlapRatio {
        source_a: String,
        source_b: String,
        max_ratio: f64,
    },
    RequireTimestampOverlap {
        primary_block: String,
        companion_block: String,
        max_gap_seconds: f64,
    },
    MaxWordsPerBlock {
        target_block: String,
        max_words: usize,
    },
}

/// Kanvas referensi standar pada `safe-zone.rules.json` (`1080x1920`, `9:16`).
#[derive(Debug, Clone, Deserialize, Serialize)]
pub struct ReferenceCanvas {
    pub width_px: i64,
    pub height_px: i64,
    pub aspect_ratio: String,
}

#[derive(Debug, Clone, Deserialize, Serialize)]
pub struct MarginsPx {
    pub top: i64,
    pub bottom: i64,
    pub left: i64,
    pub right: i64,
}

#[derive(Debug, Clone, Deserialize, Serialize)]
pub struct MarginsPct {
    pub top: f64,
    pub bottom: f64,
    pub left: f64,
    pub right: f64,
}

#[derive(Debug, Clone, Deserialize, Serialize)]
pub struct SafeBoxPx {
    pub x_min: i64,
    pub x_max: i64,
    pub y_min: i64,
    pub y_max: i64,
    pub width: i64,
    pub height: i64,
}

/// Spesifikasi margin dan area aman satu platform sosial media.
#[derive(Debug, Clone, Deserialize, Serialize)]
pub struct PlatformSafeZoneSpec {
    pub ref_id: String,
    pub verification_status: String,
    #[serde(default)]
    pub disclaimer_bottom_margin_px_verified: Option<i64>,
    #[serde(default)]
    pub disclaimer_bottom_margin_pct_verified: Option<f64>,
    pub margins_px: MarginsPx,
    pub margins_pct: MarginsPct,
    pub safe_box_px: SafeBoxPx,
}

/// Kontrak spesifikasi UI Safe Zone (`contracts/dsl-rules/safe-zone.rules.json`).
#[derive(Debug, Clone, Deserialize)]
pub struct SafeZoneContract {
    pub schema_version: String,
    pub ruleset_id: String,
    pub reference_canvas: ReferenceCanvas,
    pub index_reference: String,
    pub platforms: BTreeMap<String, PlatformSafeZoneSpec>,
    pub rules: Vec<SafeZoneRuleDefinition>,
}

/// Satu entri aturan geometri UI Safe Zone lengkap dengan sitasi platform resmi.
#[derive(Debug, Clone, Deserialize)]
pub struct SafeZoneRuleDefinition {
    pub id: String,
    pub platform: String,
    pub ref_id: String,
    pub verification_status: String,
    pub name: String,
    pub severity: ValidationSeverity,
    pub weight: u32,
    pub check: SafeZoneCheckSpec,
    pub message: String,
    pub citation: String,
    pub reference_path: String,
}

/// Predikat deklaratif untuk evaluasi geometri UI Safe Zone.
#[derive(Debug, Clone, Deserialize)]
#[serde(tag = "type", rename_all = "snake_case")]
pub enum SafeZoneCheckSpec {
    BoundingBoxVertical {
        y_min_px: i64,
        y_max_px: i64,
    },
    BoundingBoxHorizontal {
        x_min_px: i64,
        x_max_px: i64,
    },
    DisclaimerBottomClearance {
        y_max_when_disclaimer_px: i64,
    },
    BoundingBoxEnvelope {
        x_min_px: i64,
        x_max_px: i64,
        y_min_px: i64,
        y_max_px: i64,
    },
}

/// Membaca dan memvalidasi kontrak JSON ruleset naskah.
pub fn parse_script_ruleset_contract(json: &str) -> Result<ScriptRulesetContract, DslError> {
    serde_json::from_str(json).map_err(|err| DslError::ContractParse {
        context: "script ruleset".to_string(),
        detail: err.to_string(),
    })
}

/// Membaca dan memvalidasi kontrak JSON UI Safe Zone.
pub fn parse_safe_zone_contract(json: &str) -> Result<SafeZoneContract, DslError> {
    serde_json::from_str(json).map_err(|err| DslError::ContractParse {
        context: "safe-zone ruleset".to_string(),
        detail: err.to_string(),
    })
}
