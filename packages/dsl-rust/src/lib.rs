// ============================================================
// File      : lib.rs
// Proyek    : ContentHub (packages/dsl-rust)
// Deskripsi : Deep module facade (pure function, bebas I/O jaringan/DB) untuk Rust, CLI, & WASM
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

#![forbid(unsafe_code)]

pub mod ast;
pub mod contracts;
pub mod error;
pub mod parser;
pub mod rules_safe_zone;
pub mod rules_script;
pub mod validator;

use ast::{OverlayBox, ScriptDocument};
use contracts::{parse_safe_zone_contract, parse_script_ruleset_contract};
use error::DslError;
use parser::parse_script;
use validator::{
    evaluate_safe_zone, evaluate_script_bundle, evaluate_script_ruleset, SafeZoneCheckRequest,
    SafeZoneReport, ValidationReport,
};

/// Mengurai naskah ContentHub DSL menjadi AST lengkap beserta diagnostik sintaks.
pub fn parse_dsl_document(script_dsl: &str) -> ScriptDocument {
    parse_script(script_dsl)
}

/// Mengevaluasi naskah Markdown-DSL terhadap satu file kontrak JSON ruleset.
pub fn validate_dsl_with_json_ruleset(
    script_dsl: &str,
    ruleset_json: &str,
) -> Result<ValidationReport, DslError> {
    let contract = parse_script_ruleset_contract(ruleset_json)?;
    let document = parse_script(script_dsl);
    Ok(evaluate_script_ruleset(&document, &contract))
}

/// Mengevaluasi naskah Markdown-DSL terhadap gabungan beberapa kontrak ruleset JSON
/// (misal `hook-stack.rules.json` + `education.rules.json`) dan opsional `safe-zone.rules.json`
/// untuk blok `[OVERLAY ...]` yang tertulis langsung di naskah.
pub fn validate_dsl_bundle_json(
    script_dsl: &str,
    script_ruleset_jsons: &[&str],
    safe_zone_json: Option<&str>,
    default_platform: Option<&str>,
) -> Result<ValidationReport, DslError> {
    let mut parsed_contracts = Vec::with_capacity(script_ruleset_jsons.len());
    for raw_json in script_ruleset_jsons {
        parsed_contracts.push(parse_script_ruleset_contract(raw_json)?);
    }

    let safe_zone_contract = match safe_zone_json {
        Some(raw) if !raw.trim().is_empty() => Some(parse_safe_zone_contract(raw)?),
        _ => None,
    };

    let refs: Vec<&contracts::ScriptRulesetContract> = parsed_contracts.iter().collect();
    let document = parse_script(script_dsl);

    Ok(evaluate_script_bundle(
        &document,
        &refs,
        safe_zone_contract.as_ref(),
        default_platform,
    ))
}

/// Mengevaluasi kotak pembatas overlay terhadap `contracts/dsl-rules/safe-zone.rules.json`.
pub fn validate_safe_zone_json(
    platform: &str,
    overlay: OverlayBox,
    frame_width: i64,
    frame_height: i64,
    has_disclaimer: bool,
    safe_zone_json: &str,
) -> Result<SafeZoneReport, DslError> {
    let contract = parse_safe_zone_contract(safe_zone_json)?;
    evaluate_safe_zone(
        SafeZoneCheckRequest {
            platform,
            overlay,
            frame_width,
            frame_height,
            has_disclaimer,
        },
        &contract,
    )
}

#[cfg(feature = "wasm")]
mod wasm_exports {
    use super::*;
    use wasm_bindgen::prelude::*;

    /// Parse naskah DSL menjadi JSON AST untuk konsumsi browser/editor inline.
    #[wasm_bindgen]
    pub fn parse_dsl_wasm(script_dsl: &str) -> Result<String, JsValue> {
        let doc = parse_dsl_document(script_dsl);
        serde_json::to_string(&doc).map_err(|err| JsValue::from_str(&err.to_string()))
    }

    /// Evaluasi naskah terhadap satu kontrak JSON ruleset.
    #[wasm_bindgen]
    pub fn validate_dsl_wasm(script_dsl: &str, ruleset_json: &str) -> Result<String, JsValue> {
        let report = validate_dsl_with_json_ruleset(script_dsl, ruleset_json)
            .map_err(|err| JsValue::from_str(&err.to_string()))?;
        serde_json::to_string(&report).map_err(|err| JsValue::from_str(&err.to_string()))
    }

    /// Evaluasi gabungan Hook Stack + Education (opsional berdasarkan `content_type`) + inline Safe Zone.
    #[wasm_bindgen]
    pub fn validate_dsl_bundle_wasm(
        script_dsl: &str,
        content_type: &str,
        hook_ruleset_json: &str,
        education_ruleset_json: &str,
        safe_zone_json: &str,
        default_platform: &str,
    ) -> Result<String, JsValue> {
        let rulesets: Vec<&str> = if content_type == "education" {
            vec![hook_ruleset_json, education_ruleset_json]
        } else {
            vec![hook_ruleset_json]
        };

        let opt_safe_zone = if safe_zone_json.trim().is_empty() {
            None
        } else {
            Some(safe_zone_json)
        };

        let opt_platform = if default_platform.trim().is_empty() {
            None
        } else {
            Some(default_platform)
        };

        let report = validate_dsl_bundle_json(script_dsl, &rulesets, opt_safe_zone, opt_platform)
            .map_err(|err| JsValue::from_str(&err.to_string()))?;
        serde_json::to_string(&report).map_err(|err| JsValue::from_str(&err.to_string()))
    }

    /// Evaluasi kotak pembatas UI Safe Zone terhadap `contracts/dsl-rules/safe-zone.rules.json`.
    #[wasm_bindgen]
    pub fn validate_safe_zone_wasm(
        platform: &str,
        x: i32,
        y: i32,
        width: i32,
        height: i32,
        frame_width: i32,
        frame_height: i32,
        has_disclaimer: bool,
        safe_zone_json: &str,
    ) -> Result<String, JsValue> {
        let report = validate_safe_zone_json(
            platform,
            OverlayBox {
                x: i64::from(x),
                y: i64::from(y),
                width: i64::from(width),
                height: i64::from(height),
            },
            i64::from(frame_width),
            i64::from(frame_height),
            has_disclaimer,
            safe_zone_json,
        )
        .map_err(|err| JsValue::from_str(&err.to_string()))?;
        serde_json::to_string(&report).map_err(|err| JsValue::from_str(&err.to_string()))
    }
}
