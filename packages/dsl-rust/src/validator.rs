// ============================================================
// File      : validator.rs
// Proyek    : ContentHub (packages/dsl-rust)
// Deskripsi : Orkestrator validasi deterministik (Script + Safe Zone + Bundle) selaras OpenAPI
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

use serde::{Deserialize, Serialize};

use crate::ast::{DslBlock, OverlayBox, ParseDiagnostic, ScriptDocument};
use crate::contracts::{SafeZoneContract, ScriptRulesetContract, ValidationSeverity};
use crate::error::DslError;
use crate::rules_safe_zone::{
    ensure_known_platform, evaluate_safe_zone_check, normalize_box_to_canvas,
};
use crate::rules_script::evaluate_script_check;

const PASSING_SCORE_THRESHOLD: u32 = 70;

/// Satu isu diagnostik selaras skema `ValidationIssue` di `contracts/openapi.yaml`.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct ValidationIssue {
    pub rule_id: String,
    pub rule_name: String,
    pub severity: ValidationSeverity,
    pub verification_status: String,
    pub line_start: Option<usize>,
    pub line_end: Option<usize>,
    pub message: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub measured_detail: Option<String>,
    pub citation: String,
    pub reference_path: String,
}

/// Laporan hasil evaluasi naskah DSL terhadap satu atau gabungan beberapa kontrak ruleset.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct ValidationReport {
    pub ruleset_id: String,
    pub ruleset_version: String,
    pub score: u32,
    pub passed: bool,
    pub hard_failure_count: usize,
    pub guideline_count: usize,
    pub unverified_triggered_count: usize,
    pub evaluated_rule_count: usize,
    pub blocks: Vec<DslBlock>,
    pub parse_diagnostics: Vec<ParseDiagnostic>,
    pub issues: Vec<ValidationIssue>,
}

/// Input pemeriksaan satu kotak overlay terhadap kontrak UI Safe Zone platform.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub struct SafeZoneCheckRequest<'a> {
    pub platform: &'a str,
    pub overlay: OverlayBox,
    pub frame_width: i64,
    pub frame_height: i64,
    pub has_disclaimer: bool,
}

/// Laporan hasil evaluasi geometri UI Safe Zone.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct SafeZoneReport {
    pub ruleset_id: String,
    pub ruleset_version: String,
    pub platform: String,
    pub normalized_box: OverlayBox,
    pub score: u32,
    pub passed: bool,
    pub hard_failure_count: usize,
    pub guideline_count: usize,
    pub issues: Vec<ValidationIssue>,
}

/// Mengevaluasi dokumen naskah terhadap satu kontrak ruleset JSON.
pub fn evaluate_script_ruleset(
    document: &ScriptDocument,
    contract: &ScriptRulesetContract,
) -> ValidationReport {
    evaluate_script_bundle(document, &[contract], None, None)
}

/// Mengevaluasi dokumen naskah terhadap gabungan beberapa ruleset (misal Hook Stack + Education)
/// serta blok `[OVERLAY ...]` inline bila kontrak Safe Zone disediakan.
pub fn evaluate_script_bundle(
    document: &ScriptDocument,
    contracts: &[&ScriptRulesetContract],
    safe_zone_contract: Option<&SafeZoneContract>,
    default_platform: Option<&str>,
) -> ValidationReport {
    let mut penalty: u32 = 0;
    let mut issues: Vec<ValidationIssue> = Vec::new();
    let mut evaluated_rule_count: usize = 0;

    for contract in contracts {
        for rule in &contract.rules {
            evaluated_rule_count += 1;
            if let Some(hit) = evaluate_script_check(&document.blocks, &rule.check) {
                penalty = penalty.saturating_add(rule.weight);
                issues.push(ValidationIssue {
                    rule_id: rule.id.clone(),
                    rule_name: rule.name.clone(),
                    severity: rule.severity.clone(),
                    verification_status: rule.verification_status.clone(),
                    line_start: hit.line_start,
                    line_end: hit.line_end,
                    message: rule.message.clone(),
                    measured_detail: hit.measured_detail,
                    citation: rule.citation.clone(),
                    reference_path: rule.reference_path.clone(),
                });
            }
        }
    }

    if let Some(sz_contract) = safe_zone_contract {
        for spec in &document.overlays {
            let Some(target_platform) = spec.platform.as_deref().or(default_platform) else {
                continue;
            };
            if let Ok(sz_report) = evaluate_safe_zone(
                SafeZoneCheckRequest {
                    platform: target_platform,
                    overlay: spec.bounding_box,
                    frame_width: spec.frame_width,
                    frame_height: spec.frame_height,
                    has_disclaimer: spec.has_disclaimer,
                },
                sz_contract,
            ) {
                let platform_rule_count = sz_contract
                    .rules
                    .iter()
                    .filter(|r| r.platform == target_platform)
                    .count();
                evaluated_rule_count += platform_rule_count;

                for mut issue in sz_report.issues {
                    issue.line_start = Some(spec.line_start);
                    issue.line_end = Some(spec.line_end);
                    let weight = sz_contract
                        .rules
                        .iter()
                        .find(|r| r.id == issue.rule_id)
                        .map(|r| r.weight)
                        .unwrap_or(0);
                    penalty = penalty.saturating_add(weight);
                    issues.push(issue);
                }
            }
        }
    }

    let ruleset_id = contracts
        .iter()
        .map(|c| c.ruleset_id.as_str())
        .collect::<Vec<_>>()
        .join("+");
    let ruleset_version = contracts
        .first()
        .map(|c| c.schema_version.clone())
        .unwrap_or_else(|| "1.0.0".to_string());

    build_validation_report(
        ruleset_id,
        ruleset_version,
        penalty,
        evaluated_rule_count,
        document,
        issues,
    )
}

/// Mengevaluasi satu kotak overlay terhadap kontrak UI Safe Zone platform tertentu.
pub fn evaluate_safe_zone(
    request: SafeZoneCheckRequest<'_>,
    contract: &SafeZoneContract,
) -> Result<SafeZoneReport, DslError> {
    ensure_known_platform(request.platform, contract)?;
    let normalized = normalize_box_to_canvas(
        request.overlay,
        request.frame_width,
        request.frame_height,
        &contract.reference_canvas,
    )?;

    let mut penalty: u32 = 0;
    let mut issues: Vec<ValidationIssue> = Vec::new();

    for rule in contract
        .rules
        .iter()
        .filter(|rule| rule.platform == request.platform)
    {
        if let Some(detail) =
            evaluate_safe_zone_check(normalized, &rule.check, request.has_disclaimer)
        {
            penalty = penalty.saturating_add(rule.weight);
            issues.push(ValidationIssue {
                rule_id: rule.id.clone(),
                rule_name: rule.name.clone(),
                severity: rule.severity.clone(),
                verification_status: rule.verification_status.clone(),
                line_start: None,
                line_end: None,
                message: rule.message.clone(),
                measured_detail: Some(detail),
                citation: rule.citation.clone(),
                reference_path: rule.reference_path.clone(),
            });
        }
    }

    let hard_failure_count = issues
        .iter()
        .filter(|item| item.severity == ValidationSeverity::HardRule)
        .count();
    let guideline_count = issues
        .iter()
        .filter(|item| item.severity == ValidationSeverity::Guideline)
        .count();
    let score = 100_u32.saturating_sub(penalty.min(100));

    Ok(SafeZoneReport {
        ruleset_id: contract.ruleset_id.clone(),
        ruleset_version: contract.schema_version.clone(),
        platform: request.platform.to_string(),
        normalized_box: normalized,
        score,
        passed: hard_failure_count == 0,
        hard_failure_count,
        guideline_count,
        issues,
    })
}

fn build_validation_report(
    ruleset_id: String,
    ruleset_version: String,
    penalty: u32,
    evaluated_rule_count: usize,
    document: &ScriptDocument,
    issues: Vec<ValidationIssue>,
) -> ValidationReport {
    let hard_failure_count = issues
        .iter()
        .filter(|item| item.severity == ValidationSeverity::HardRule)
        .count();
    let guideline_count = issues
        .iter()
        .filter(|item| item.severity == ValidationSeverity::Guideline)
        .count();
    let unverified_triggered_count = issues
        .iter()
        .filter(|item| item.verification_status == "[UNVERIFIED]")
        .count();

    let score = 100_u32.saturating_sub(penalty.min(100));
    let passed = hard_failure_count == 0 && score >= PASSING_SCORE_THRESHOLD;

    ValidationReport {
        ruleset_id,
        ruleset_version,
        score,
        passed,
        hard_failure_count,
        guideline_count,
        unverified_triggered_count,
        evaluated_rule_count,
        blocks: document.blocks.clone(),
        parse_diagnostics: document.diagnostics.clone(),
        issues,
    }
}
