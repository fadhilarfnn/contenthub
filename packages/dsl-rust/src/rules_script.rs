// ============================================================
// File      : rules_script.rs
// Proyek    : ContentHub (packages/dsl-rust)
// Deskripsi : Evaluator deterministik untuk seluruh predikat aturan pedagogi Mayer & Hook Stack
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

use std::collections::HashSet;

use crate::ast::DslBlock;
use crate::contracts::ScriptCheckSpec;
use crate::parser::tokenize_words;

/// Lokasi dan detail metrik pelanggaran satu aturan naskah.
#[derive(Debug, Clone, PartialEq)]
pub struct ScriptViolationMatch {
    pub line_start: Option<usize>,
    pub line_end: Option<usize>,
    pub measured_detail: Option<String>,
}

/// Mengevaluasi satu predikat deklaratif dari `contracts/dsl-rules/*.json` terhadap blok AST.
pub fn evaluate_script_check(
    blocks: &[DslBlock],
    check: &ScriptCheckSpec,
) -> Option<ScriptViolationMatch> {
    match check {
        ScriptCheckSpec::RequireOpeningBlock {
            target_block,
            max_start_sec,
            max_end_sec,
        } => check_opening_block(blocks, target_block, *max_start_sec, *max_end_sec),

        ScriptCheckSpec::RequireAnyBlock { accepted_blocks } => {
            check_require_any_block(blocks, accepted_blocks)
        }

        ScriptCheckSpec::RequireHookModalityCues {
            target_block,
            required_submarkers,
        } => check_hook_modality_cues(blocks, target_block, required_submarkers),

        ScriptCheckSpec::RequireBlockOrder {
            anchor_block,
            required_after,
        } => check_block_order(blocks, anchor_block, required_after),

        ScriptCheckSpec::ForbidFillerPhrases {
            target_blocks,
            forbidden_patterns,
        } => check_forbid_filler_phrases(blocks, target_blocks, forbidden_patterns),

        ScriptCheckSpec::RequireSignalingCue {
            source_block,
            required_markers,
        } => check_signaling_cue(blocks, source_block, required_markers),

        ScriptCheckSpec::MaxTextOverlapRatio {
            source_a,
            source_b,
            max_ratio,
        } => check_max_text_overlap_ratio(blocks, source_a, source_b, *max_ratio),

        ScriptCheckSpec::RequireTimestampOverlap {
            primary_block,
            companion_block,
            max_gap_seconds,
        } => check_timestamp_overlap(blocks, primary_block, companion_block, *max_gap_seconds),

        ScriptCheckSpec::MaxWordsPerBlock {
            target_block,
            max_words,
        } => check_max_words_per_block(blocks, target_block, *max_words),
    }
}

/// Menghitung rasio token narasi (`source`) yang disalin ulang pada teks layar (`candidate`).
pub fn compute_word_overlap_ratio(source: &str, candidate: &str) -> f64 {
    let source_tokens: HashSet<String> = tokenize_words(source).into_iter().collect();
    let candidate_tokens: HashSet<String> = tokenize_words(candidate).into_iter().collect();
    if source_tokens.is_empty() || candidate_tokens.is_empty() {
        return 0.0;
    }

    let matched = candidate_tokens
        .iter()
        .filter(|word| source_tokens.contains(*word))
        .count();
    matched as f64 / source_tokens.len() as f64
}

fn check_opening_block(
    blocks: &[DslBlock],
    target_block: &str,
    max_start_sec: Option<f64>,
    max_end_sec: Option<f64>,
) -> Option<ScriptViolationMatch> {
    let Some(first) = blocks.first() else {
        return Some(ScriptViolationMatch {
            line_start: Some(1),
            line_end: Some(1),
            measured_detail: Some("Naskah kosong (tidak ada blok pembuka).".to_string()),
        });
    };

    if first.tag != target_block {
        return Some(ScriptViolationMatch {
            line_start: Some(first.line_start),
            line_end: Some(first.line_end),
            measured_detail: Some(format!(
                "Blok pertama adalah [{}], bukan [{}].",
                first.tag, target_block
            )),
        });
    }

    if let Some(range) = &first.time_range {
        if let Some(limit_start) = max_start_sec {
            if range.start_sec > limit_start {
                return Some(ScriptViolationMatch {
                    line_start: Some(first.line_start),
                    line_end: Some(first.line_end),
                    measured_detail: Some(format!(
                        "Mulai pada {:.1}s melebihi batas {:.1}s.",
                        range.start_sec, limit_start
                    )),
                });
            }
        }
        if let Some(limit_end) = max_end_sec {
            if range.end_sec > limit_end {
                return Some(ScriptViolationMatch {
                    line_start: Some(first.line_start),
                    line_end: Some(first.line_end),
                    measured_detail: Some(format!(
                        "Durasi hook berakhir pada {:.1}s melebihi batas {:.1}s.",
                        range.end_sec, limit_end
                    )),
                });
            }
        }
    }

    None
}

fn check_require_any_block(
    blocks: &[DslBlock],
    accepted_blocks: &[String],
) -> Option<ScriptViolationMatch> {
    let exists = blocks
        .iter()
        .any(|block| accepted_blocks.iter().any(|tag| tag == &block.tag));
    if exists {
        return None;
    }

    let anchor_line = blocks.last().map(|b| b.line_end).unwrap_or(1);
    Some(ScriptViolationMatch {
        line_start: Some(anchor_line),
        line_end: Some(anchor_line),
        measured_detail: Some(format!(
            "Tidak ditemukan salah satu blok wajib: {}.",
            accepted_blocks.join(", ")
        )),
    })
}

fn check_hook_modality_cues(
    blocks: &[DslBlock],
    target_block: &str,
    required_submarkers: &[String],
) -> Option<ScriptViolationMatch> {
    let target = blocks.iter().find(|block| block.tag == target_block)?;

    let mut missing: Vec<&str> = Vec::new();
    for raw_marker in required_submarkers {
        let marker_lower = raw_marker.to_lowercase();
        let directive_key = marker_lower.trim_end_matches(':');

        let has_non_empty_directive = target
            .directives
            .get(directive_key)
            .map(|val| !val.trim().is_empty())
            .unwrap_or(false);

        let has_inline_marker = target.lines.iter().any(|line| {
            let lowered = line.text.to_lowercase();
            lowered
                .find(&marker_lower)
                .map(|pos| !lowered[pos + marker_lower.len()..].trim().is_empty())
                .unwrap_or(false)
        });

        if !has_non_empty_directive && !has_inline_marker {
            missing.push(raw_marker.as_str());
        }
    }

    if missing.is_empty() {
        return None;
    }

    Some(ScriptViolationMatch {
        line_start: Some(target.line_start),
        line_end: Some(target.line_end),
        measured_detail: Some(format!(
            "Sub-penanda [{}] belum lengkap: {}.",
            target_block,
            missing.join(", ")
        )),
    })
}

fn check_block_order(
    blocks: &[DslBlock],
    anchor_block: &str,
    required_after: &str,
) -> Option<ScriptViolationMatch> {
    let Some(anchor_idx) = blocks.iter().position(|block| block.tag == anchor_block) else {
        return Some(ScriptViolationMatch {
            line_start: Some(1),
            line_end: Some(1),
            measured_detail: Some(format!("Blok jangkar [{anchor_block}] tidak ditemukan.")),
        });
    };

    let has_following = blocks
        .iter()
        .enumerate()
        .any(|(idx, block)| idx > anchor_idx && block.tag == required_after);
    if has_following {
        return None;
    }

    let anchor = &blocks[anchor_idx];
    Some(ScriptViolationMatch {
        line_start: Some(anchor.line_start),
        line_end: Some(anchor.line_end),
        measured_detail: Some(format!(
            "Tidak ditemukan blok [{required_after}] setelah [{anchor_block}]."
        )),
    })
}

fn check_forbid_filler_phrases(
    blocks: &[DslBlock],
    target_blocks: &[String],
    forbidden_patterns: &[String],
) -> Option<ScriptViolationMatch> {
    let lowered_patterns: Vec<String> = forbidden_patterns
        .iter()
        .map(|pattern| pattern.to_lowercase())
        .collect();

    for block in blocks {
        if !target_blocks.iter().any(|tag| tag == &block.tag) {
            continue;
        }
        for line in &block.lines {
            let lowered_line = line.text.to_lowercase();
            if let Some(matched) = lowered_patterns
                .iter()
                .find(|pattern| lowered_line.contains(pattern.as_str()))
            {
                return Some(ScriptViolationMatch {
                    line_start: Some(line.line_number),
                    line_end: Some(line.line_number),
                    measured_detail: Some(format!("Frasa pengisi terdeteksi: \"{matched}\".")),
                });
            }
        }
    }

    None
}

fn check_signaling_cue(
    blocks: &[DslBlock],
    source_block: &str,
    required_markers: &[String],
) -> Option<ScriptViolationMatch> {
    let cue_blocks: Vec<&DslBlock> = blocks
        .iter()
        .filter(|block| block.tag == source_block)
        .collect();

    if cue_blocks.is_empty() {
        let first_line = blocks.first().map(|b| b.line_start).unwrap_or(1);
        let last_line = blocks.first().map(|b| b.line_end).unwrap_or(1);
        return Some(ScriptViolationMatch {
            line_start: Some(first_line),
            line_end: Some(last_line),
            measured_detail: Some(format!("Blok [{source_block}] tidak ditemukan.")),
        });
    }

    let lowered_markers: Vec<String> = required_markers.iter().map(|m| m.to_lowercase()).collect();

    for cue in cue_blocks {
        let lowered = cue.content.to_lowercase();
        let has_signal = lowered_markers
            .iter()
            .any(|marker| lowered.contains(marker.as_str()));
        if !has_signal {
            return Some(ScriptViolationMatch {
                line_start: Some(cue.line_start),
                line_end: Some(cue.line_end),
                measured_detail: Some(format!(
                    "Blok [{source_block}] tidak mengandung isyarat penanda visual."
                )),
            });
        }
    }

    None
}

fn check_max_text_overlap_ratio(
    blocks: &[DslBlock],
    source_a: &str,
    source_b: &str,
    max_ratio: f64,
) -> Option<ScriptViolationMatch> {
    let combined_source_a = blocks
        .iter()
        .filter(|block| block.tag == source_a)
        .map(|block| block.content.as_str())
        .collect::<Vec<_>>()
        .join(" ");

    if combined_source_a.trim().is_empty() {
        return None;
    }

    for candidate in blocks.iter().filter(|block| block.tag == source_b) {
        let ratio = compute_word_overlap_ratio(&combined_source_a, &candidate.content);
        if ratio > max_ratio {
            return Some(ScriptViolationMatch {
                line_start: Some(candidate.line_start),
                line_end: Some(candidate.line_end),
                measured_detail: Some(format!(
                    "Rasio kemiripan kata {:.0}% melampaui ambang batas {:.0}%.",
                    ratio * 100.0,
                    max_ratio * 100.0
                )),
            });
        }
    }

    None
}

fn check_timestamp_overlap(
    blocks: &[DslBlock],
    primary_block: &str,
    companion_block: &str,
    max_gap_seconds: f64,
) -> Option<ScriptViolationMatch> {
    let primary_blocks: Vec<&DslBlock> = blocks
        .iter()
        .filter(|block| block.tag == primary_block)
        .collect();
    if primary_blocks.is_empty() {
        return None;
    }

    let companion_blocks: Vec<&DslBlock> = blocks
        .iter()
        .filter(|block| block.tag == companion_block)
        .collect();
    if companion_blocks.is_empty() {
        return Some(ScriptViolationMatch {
            line_start: Some(primary_blocks[0].line_start),
            line_end: Some(primary_blocks[0].line_end),
            measured_detail: Some(format!(
                "Tidak ada blok [{companion_block}] pendamping untuk [{primary_block}]."
            )),
        });
    }

    let timed_primaries: Vec<&DslBlock> = primary_blocks
        .iter()
        .copied()
        .filter(|block| block.time_range.is_some())
        .collect();
    if timed_primaries.is_empty() {
        return None;
    }

    for companion in companion_blocks {
        let Some(companion_range) = &companion.time_range else {
            continue;
        };

        let min_gap = timed_primaries
            .iter()
            .filter_map(|primary| primary.time_range.as_ref())
            .map(|primary_range| primary_range.gap_seconds(companion_range))
            .fold(f64::INFINITY, f64::min);

        if min_gap > max_gap_seconds {
            return Some(ScriptViolationMatch {
                line_start: Some(companion.line_start),
                line_end: Some(companion.line_end),
                measured_detail: Some(format!(
                    "Selisih timestamp {:.1}s melebihi batas kontiguitas {:.1}s.",
                    min_gap, max_gap_seconds
                )),
            });
        }
    }

    None
}

fn check_max_words_per_block(
    blocks: &[DslBlock],
    target_block: &str,
    max_words: usize,
) -> Option<ScriptViolationMatch> {
    for block in blocks.iter().filter(|block| block.tag == target_block) {
        if block.word_count > max_words {
            return Some(ScriptViolationMatch {
                line_start: Some(block.line_start),
                line_end: Some(block.line_end),
                measured_detail: Some(format!(
                    "Blok [{target_block}] memiliki {} kata (maksimum {max_words} kata).",
                    block.word_count
                )),
            });
        }
    }

    None
}
