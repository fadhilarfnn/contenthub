// ============================================================
// File      : parser.rs
// Proyek    : ContentHub (packages/dsl-rust)
// Deskripsi : Parser AST deterministik untuk naskah Markdown-DSL ContentHub
//             (Mendukung timestamp detik & MM:SS, atribut header, direktif sub-baris, & blok OVERLAY)
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

use std::collections::BTreeMap;

use crate::ast::{
    ContentLine, DslBlock, OverlayBox, ParseDiagnostic, ScriptDocument, ScriptOverlaySpec,
    TimeRange,
};

const DEFAULT_FRAME_WIDTH: i64 = 1080;
const DEFAULT_FRAME_HEIGHT: i64 = 1920;

/// Mengurai teks naskah Markdown-DSL menjadi `ScriptDocument` deterministik bebas I/O.
pub fn parse_script(script: &str) -> ScriptDocument {
    let mut blocks: Vec<DslBlock> = Vec::new();
    let mut overlays: Vec<ScriptOverlaySpec> = Vec::new();
    let mut diagnostics: Vec<ParseDiagnostic> = Vec::new();
    let mut active: Option<DslBlock> = None;
    let mut total_lines = 0;

    for (index, raw_line) in script.lines().enumerate() {
        let line_number = index + 1;
        total_lines = line_number;
        let trimmed = raw_line.trim();

        if is_ignorable_comment(trimmed) {
            continue;
        }

        if trimmed.starts_with('[') {
            match parse_block_header(trimmed, line_number) {
                Ok(parsed) => {
                    finalize_active_block(&mut active, &mut blocks, &mut overlays, &mut diagnostics);
                    let mut block = DslBlock {
                        tag: parsed.tag,
                        time_range: parsed.time_range,
                        attributes: parsed.attributes,
                        directives: BTreeMap::new(),
                        line_start: line_number,
                        line_end: line_number,
                        lines: Vec::new(),
                        content: String::new(),
                        word_count: 0,
                    };
                    if let Some(diag) = parsed.diagnostic {
                        diagnostics.push(diag);
                    }
                    if !parsed.inline_rest.is_empty() {
                        append_content_line(&mut block, line_number, &parsed.inline_rest);
                    }
                    active = Some(block);
                }
                Err(diag) => {
                    diagnostics.push(diag);
                    if let Some(block) = active.as_mut() {
                        append_content_line(block, line_number, trimmed);
                    }
                }
            }
            continue;
        }

        if trimmed.is_empty() {
            continue;
        }

        if let Some(block) = active.as_mut() {
            append_content_line(block, line_number, trimmed);
        } else {
            diagnostics.push(ParseDiagnostic {
                code: "PARSE_ORPHAN_CONTENT".to_string(),
                line_number,
                message: "Teks ditemukan sebelum deklarasi blok DSL pertama (misal [HOOK 0.0-3.0s])."
                    .to_string(),
            });
        }
    }

    finalize_active_block(&mut active, &mut blocks, &mut overlays, &mut diagnostics);

    ScriptDocument {
        blocks,
        overlays,
        diagnostics,
        total_lines,
    }
}

/// Fungsi utilitas ringkas untuk langsung mengambil daftar blok AST dari naskah.
pub fn parse_script_blocks(script: &str) -> Vec<DslBlock> {
    parse_script(script).blocks
}

/// Memecah teks menjadi token kata alfanumerik (minimal 2 karakter, huruf kecil) untuk analisis rasio & kepadatan.
pub fn tokenize_words(input: &str) -> Vec<String> {
    input
        .split(|ch: char| !ch.is_alphanumeric())
        .filter(|token| token.chars().count() >= 2)
        .map(str::to_lowercase)
        .collect()
}

struct ParsedHeader {
    tag: String,
    time_range: Option<TimeRange>,
    attributes: BTreeMap<String, String>,
    inline_rest: String,
    diagnostic: Option<ParseDiagnostic>,
}

fn is_ignorable_comment(trimmed: &str) -> bool {
    trimmed.starts_with("<!--") || trimmed.starts_with("//")
}

fn parse_block_header(trimmed: &str, line_number: usize) -> Result<ParsedHeader, ParseDiagnostic> {
    let Some(closing_idx) = trimmed.find(']') else {
        return Err(ParseDiagnostic {
            code: "PARSE_UNCLOSED_HEADER".to_string(),
            line_number,
            message: "Header blok DSL tidak memiliki tanda penutup ']'.".to_string(),
        });
    };

    let inside = trimmed[1..closing_idx].trim();
    if inside.is_empty() {
        return Err(ParseDiagnostic {
            code: "PARSE_EMPTY_TAG".to_string(),
            line_number,
            message: "Tag blok DSL kosong ('[]').".to_string(),
        });
    }

    let mut tokens = inside.split_whitespace();
    let raw_tag = tokens.next().ok_or_else(|| ParseDiagnostic {
        code: "PARSE_EMPTY_TAG".to_string(),
        line_number,
        message: "Tag blok DSL kosong.".to_string(),
    })?;

    let tag = normalize_tag(raw_tag);
    if !is_valid_tag(&tag) {
        return Err(ParseDiagnostic {
            code: "PARSE_INVALID_TAG".to_string(),
            line_number,
            message: format!("Nama tag blok '{raw_tag}' mengandung karakter tidak valid."),
        });
    }

    let mut time_range: Option<TimeRange> = None;
    let mut attributes: BTreeMap<String, String> = BTreeMap::new();
    let mut diagnostic: Option<ParseDiagnostic> = None;

    for token in tokens {
        if let Some((key, value)) = token.split_once('=') {
            let clean_key = key.trim().to_lowercase();
            let clean_val = value.trim().trim_matches('"').trim_matches('\'').to_string();
            if !clean_key.is_empty() && !clean_val.is_empty() {
                attributes.insert(clean_key, clean_val);
            }
            continue;
        }

        if time_range.is_none() {
            match parse_time_range_token(token) {
                Ok(parsed_range) => time_range = Some(parsed_range),
                Err(reason) => {
                    diagnostic = Some(ParseDiagnostic {
                        code: "PARSE_INVALID_TIMESTAMP".to_string(),
                        line_number,
                        message: format!("Format timestamp '{token}' tidak valid: {reason}"),
                    });
                }
            }
        }
    }

    let inline_rest = trimmed[closing_idx + 1..].trim().to_string();
    Ok(ParsedHeader {
        tag,
        time_range,
        attributes,
        inline_rest,
        diagnostic,
    })
}

fn normalize_tag(raw: &str) -> String {
    raw.trim().to_uppercase()
}

fn is_valid_tag(tag: &str) -> bool {
    !tag.is_empty()
        && tag
            .chars()
            .all(|ch| ch.is_ascii_alphanumeric() || ch == '_' || ch == '/' || ch == '-')
}

fn parse_time_range_token(raw_token: &str) -> Result<TimeRange, &'static str> {
    let cleaned = raw_token.trim().trim_matches(|ch| ch == '(' || ch == ')');
    let Some((start_raw, end_raw)) = cleaned.split_once('-') else {
        return Err("harus menggunakan pemisah '-' (contoh: 0.0-3.0s atau 00:03-00:12)");
    };

    let start_sec = parse_seconds_atom(start_raw)?;
    let end_sec = parse_seconds_atom(end_raw)?;

    if start_sec < 0.0 || end_sec < 0.0 {
        return Err("nilai detik tidak boleh negatif");
    }
    if end_sec < start_sec {
        return Err("waktu akhir lebih kecil dari waktu mulai");
    }

    Ok(TimeRange { start_sec, end_sec })
}

fn parse_seconds_atom(raw: &str) -> Result<f64, &'static str> {
    let token = raw.trim().trim_end_matches(['s', 'S']);
    if let Some((min_raw, sec_raw)) = token.split_once(':') {
        let minutes = min_raw
            .trim()
            .parse::<f64>()
            .map_err(|_| "angka menit tidak valid")?;
        let seconds = sec_raw
            .trim()
            .parse::<f64>()
            .map_err(|_| "angka detik tidak valid")?;
        return Ok(minutes * 60.0 + seconds);
    }

    token
        .parse::<f64>()
        .map_err(|_| "angka detik desimal tidak valid")
}

fn append_content_line(block: &mut DslBlock, line_number: usize, text: &str) {
    block.line_end = line_number;
    block.lines.push(ContentLine {
        line_number,
        text: text.to_string(),
    });
    if !block.content.is_empty() {
        block.content.push('\n');
    }
    block.content.push_str(text);

    if let Some((key, value)) = extract_directive_pair(text) {
        block
            .directives
            .entry(key)
            .and_modify(|existing| {
                existing.push('\n');
                existing.push_str(&value);
            })
            .or_insert(value);
    }
}

fn extract_directive_pair(line: &str) -> Option<(String, String)> {
    let colon_idx = line.find(':')?;
    let key = line[..colon_idx].trim();
    if key.is_empty()
        || key.len() > 24
        || !key
            .chars()
            .all(|ch| ch.is_ascii_alphanumeric() || ch == '_' || ch == '-')
    {
        return None;
    }
    let value = line[colon_idx + 1..].trim().to_string();
    Some((key.to_lowercase(), value))
}

fn finalize_active_block(
    active: &mut Option<DslBlock>,
    blocks: &mut Vec<DslBlock>,
    overlays: &mut Vec<ScriptOverlaySpec>,
    diagnostics: &mut Vec<ParseDiagnostic>,
) {
    let Some(mut block) = active.take() else {
        return;
    };
    block.word_count = tokenize_words(&block.content).len();

    if block.tag == "OVERLAY" || block.tag == "SAFE_ZONE" {
        extract_overlay_from_block(&block, overlays, diagnostics);
    } else if let Some(overlay_directive) = block.directives.get("overlay") {
        let mut merged = parse_inline_kv_attributes(overlay_directive);
        for (k, v) in &block.attributes {
            merged.entry(k.clone()).or_insert_with(|| v.clone());
        }
        build_overlay_spec(&merged, block.line_start, block.line_end, overlays, diagnostics);
    }

    blocks.push(block);
}

fn extract_overlay_from_block(
    block: &DslBlock,
    overlays: &mut Vec<ScriptOverlaySpec>,
    diagnostics: &mut Vec<ParseDiagnostic>,
) {
    let mut merged = block.attributes.clone();
    for (key, value) in &block.directives {
        merged.entry(key.clone()).or_insert_with(|| value.clone());
    }
    for line in &block.lines {
        for (k, v) in parse_inline_kv_attributes(&line.text) {
            merged.entry(k).or_insert(v);
        }
    }
    build_overlay_spec(&merged, block.line_start, block.line_end, overlays, diagnostics);
}

fn parse_inline_kv_attributes(text: &str) -> BTreeMap<String, String> {
    let mut map = BTreeMap::new();
    for token in text.split_whitespace() {
        if let Some((key, value)) = token.split_once('=') {
            let clean_key = key.trim().to_lowercase();
            let clean_val = value
                .trim()
                .trim_end_matches(',')
                .trim_matches('"')
                .trim_matches('\'')
                .to_string();
            if !clean_key.is_empty() && !clean_val.is_empty() {
                map.insert(clean_key, clean_val);
            }
        }
    }
    map
}

fn build_overlay_spec(
    attrs: &BTreeMap<String, String>,
    line_start: usize,
    line_end: usize,
    overlays: &mut Vec<ScriptOverlaySpec>,
    diagnostics: &mut Vec<ParseDiagnostic>,
) {
    let x = parse_i64_attr(attrs, &["x"]);
    let y = parse_i64_attr(attrs, &["y"]);
    let width = parse_i64_attr(attrs, &["w", "width"]);
    let height = parse_i64_attr(attrs, &["h", "height"]);

    let (Some(x), Some(y), Some(width), Some(height)) = (x, y, width, height) else {
        diagnostics.push(ParseDiagnostic {
            code: "PARSE_INCOMPLETE_OVERLAY".to_string(),
            line_number: line_start,
            message: "Blok [OVERLAY] wajib menyertakan koordinat x, y, w/width, dan h/height."
                .to_string(),
        });
        return;
    };

    if width <= 0 || height <= 0 || x < 0 || y < 0 {
        diagnostics.push(ParseDiagnostic {
            code: "PARSE_INVALID_OVERLAY_BOUNDS".to_string(),
            line_number: line_start,
            message: format!(
                "Koordinat overlay tidak valid (x={x}, y={y}, width={width}, height={height})."
            ),
        });
        return;
    }

    let frame_width = parse_i64_attr(attrs, &["frame_width", "fw"]).unwrap_or(DEFAULT_FRAME_WIDTH);
    let frame_height =
        parse_i64_attr(attrs, &["frame_height", "fh"]).unwrap_or(DEFAULT_FRAME_HEIGHT);
    let has_disclaimer = attrs
        .get("disclaimer")
        .or_else(|| attrs.get("has_disclaimer"))
        .map(|val| matches!(val.to_lowercase().as_str(), "true" | "1" | "yes"))
        .unwrap_or(false);
    let platform = attrs.get("platform").map(|p| p.to_lowercase());

    overlays.push(ScriptOverlaySpec {
        platform,
        bounding_box: OverlayBox {
            x,
            y,
            width,
            height,
        },
        frame_width,
        frame_height,
        has_disclaimer,
        line_start,
        line_end,
    });
}

fn parse_i64_attr(attrs: &BTreeMap<String, String>, keys: &[&str]) -> Option<i64> {
    for key in keys {
        if let Some(raw) = attrs.get(*key) {
            let numeric = raw.trim().trim_end_matches("px");
            if let Ok(parsed) = numeric.parse::<i64>() {
                return Some(parsed);
            }
        }
    }
    None
}
