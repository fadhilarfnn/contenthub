// ============================================================
// File      : contract_integration_tests.rs
// Proyek    : ContentHub (packages/dsl-rust)
// Deskripsi : Pengujian integrasi 1:1 terhadap seluruh 17 aturan di contracts/dsl-rules/*.json
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

use std::fs;
use std::path::PathBuf;

use contenthub_dsl::ast::OverlayBox;
use contenthub_dsl::contracts::ValidationSeverity;
use contenthub_dsl::error::DslError;
use contenthub_dsl::{
    parse_dsl_document, validate_dsl_bundle_json, validate_dsl_with_json_ruleset,
    validate_safe_zone_json,
};

fn load_contract(filename: &str) -> String {
    let path = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
        .join("../../contracts/dsl-rules")
        .join(filename);
    fs::read_to_string(&path)
        .unwrap_or_else(|err| panic!("failed to read contract {}: {err}", path.display()))
}

const COMPLIANT_EDUCATION_SCRIPT: &str = r#"[HOOK 0.0-3.0s]
visual: Close-up diagram antrean paket data memerah
verbal: Kenapa server API tiba-tiba lambat saat trafik naik?
context: Rahasianya ada di ukuran connection pool database.

[KONSEP_INTI 00:03-00:12]
Connection pool membatasi jumlah koneksi aktif ke PostgreSQL agar CPU database tidak habis oleh context switching.

[ANALOGI 12.0-22.0s]
Bayangkan kasir minimarket: membuka 200 meja kasir di toko sempit justru membuat antrean macet dibanding 8 kasir cepat yang teratur.

[NARASI 22.0-35.0s]
Gunakan rumus jumlah core CPU dikali dua ditambah satu spindle efektif untuk menentukan batas koneksi optimal pada pool aplikasi Go Anda.

[VISUAL_TEXT 22.0-35.0s]
Rumus Pool: (2 x Core CPU) + 1

[VISUAL_CUE 22.0-35.0s]
Tampilkan highlight hijau dan panah fokus pada grafik throughput di titik 17 koneksi.

[OVERLAY platform=tiktok x=160 y=320 w=560 h=320]

[RECAP/CTA 35.0-42.0s]
Simpan rumus pool ini dan tulis ukuran pool produksi Anda di kolom komentar."#;

#[test]
fn parser_extracts_blocks_timestamps_directives_overlays_and_diagnostics() {
    let doc = parse_dsl_document(COMPLIANT_EDUCATION_SCRIPT);
    assert!(
        doc.diagnostics.is_empty(),
        "unexpected parse diagnostics: {:?}",
        doc.diagnostics
    );
    assert_eq!(doc.blocks.len(), 8);
    assert_eq!(doc.blocks[0].tag, "HOOK");
    assert_eq!(doc.blocks[0].time_range.as_ref().unwrap().start_sec, 0.0);
    assert_eq!(doc.blocks[0].time_range.as_ref().unwrap().end_sec, 3.0);
    assert_eq!(doc.blocks[1].tag, "KONSEP_INTI");
    assert_eq!(doc.blocks[1].time_range.as_ref().unwrap().start_sec, 3.0);
    assert_eq!(doc.blocks[1].time_range.as_ref().unwrap().end_sec, 12.0);
    assert!(doc.blocks[0].directives.contains_key("visual"));
    assert!(doc.blocks[0].directives.contains_key("verbal"));
    assert!(doc.blocks[0].directives.contains_key("context"));
    assert_eq!(doc.overlays.len(), 1);
    assert_eq!(doc.overlays[0].platform.as_deref(), Some("tiktok"));
    assert_eq!(
        doc.overlays[0].bounding_box,
        OverlayBox {
            x: 160,
            y: 320,
            width: 560,
            height: 320
        }
    );
}

#[test]
fn parser_reports_orphan_text_unclosed_headers_and_inverted_timestamps() {
    let malformed = r#"Teks yatim sebelum tag pertama
[HOOK 5.0-2.0s]
visual: Test
[TANPA_PENUTUP
[OVERLAY x=10 y=20]"#;

    let doc = parse_dsl_document(malformed);
    let codes: Vec<&str> = doc.diagnostics.iter().map(|d| d.code.as_str()).collect();
    assert!(codes.contains(&"PARSE_ORPHAN_CONTENT"));
    assert!(codes.contains(&"PARSE_INVALID_TIMESTAMP"));
    assert!(codes.contains(&"PARSE_UNCLOSED_HEADER"));
    assert!(codes.contains(&"PARSE_INCOMPLETE_OVERLAY"));
}

#[test]
fn compliant_education_bundle_passes_all_hook_education_and_inline_safe_zone_rules() {
    let hook = load_contract("hook-stack.rules.json");
    let edu = load_contract("education.rules.json");
    let safe_zone = load_contract("safe-zone.rules.json");

    let report = validate_dsl_bundle_json(
        COMPLIANT_EDUCATION_SCRIPT,
        &[&hook, &edu],
        Some(&safe_zone),
        Some("tiktok"),
    )
    .expect("bundle validation should succeed");

    assert!(report.passed, "expected pass, got issues: {:?}", report.issues);
    assert_eq!(report.score, 100);
    assert_eq!(report.hard_failure_count, 0);
    assert_eq!(report.issues.len(), 0);
    assert_eq!(report.evaluated_rule_count, 5 + 6 + 2);
}

#[test]
fn education_rules_all_six_mayer_principles_trigger_accurately_with_citations() {
    let edu = load_contract("education.rules.json");

    // 70+ words in NARASI + verbatim VISUAL_TEXT + filler phrase + missing ANALOGI + missing signaling + desynced VISUAL_CUE
    let long_narasi = "Indeks pohon berimbang menjaga seluruh kunci pencarian tetap terurut rapi pada struktur halaman disk sehingga mesin database relasional tidak pernah perlu melakukan pemindaian berurutan penuh terhadap jutaan baris tabel saat menerima kueri analitik konkuren dari banyak pekerja latar belakang dalam lingkungan produksi terdistribusi berskala besar yang melayani ratusan permintaan setiap detik tanpa mengalami lonjakan latensi memori ataupun kemacetan antrean pembacaan blok penyimpanan utama secara berkelanjutan sepanjang hari kerja.";
    let bad_script = format!(
        r#"[HOOK 0.0-3.0s]
Sebelum kita mulai jangan lupa tekan tombol ikuti ya!

[KONSEP_INTI 3.0-10.0s]
Indeks B-Tree mempercepat pencarian baris pada tabel besar.

[NARASI 10.0-22.0s]
{long_narasi}

[VISUAL_TEXT 10.0-22.0s]
{long_narasi}

[VISUAL_CUE 28.0-34.0s]
Tampilkan cuplikan layar biasa tanpa keterangan apa pun."#
    );

    let report = validate_dsl_with_json_ruleset(&bad_script, &edu)
        .expect("education validation should execute");

    let triggered_ids: Vec<&str> = report.issues.iter().map(|i| i.rule_id.as_str()).collect();
    assert!(triggered_ids.contains(&"RULE-EDU-001"), "missing ANALOGI");
    assert!(triggered_ids.contains(&"RULE-EDU-002"), "coherence filler");
    assert!(triggered_ids.contains(&"RULE-EDU-003"), "signaling cue");
    assert!(triggered_ids.contains(&"RULE-EDU-004"), "redundancy ratio");
    assert!(triggered_ids.contains(&"RULE-EDU-005"), "temporal contiguity");
    assert!(triggered_ids.contains(&"RULE-EDU-006"), "segmenting word cap");
    assert!(!report.passed);
    assert_eq!(report.hard_failure_count, 1);

    for issue in &report.issues {
        assert!(!issue.citation.is_empty());
        assert_eq!(
            issue.reference_path,
            "docs/references/papers/mayer-2009-multimedia-learning.md"
        );
        assert_eq!(issue.verification_status, "Verified");
        assert!(issue.measured_detail.is_some());
    }

    // Verify exact offending line number for filler phrase (line 2)
    let coherence = report
        .issues
        .iter()
        .find(|i| i.rule_id == "RULE-EDU-002")
        .unwrap();
    assert_eq!(coherence.line_start, Some(2));
    assert_eq!(coherence.line_end, Some(2));
}

#[test]
fn hook_stack_rules_all_five_predicates_and_unverified_markers_trigger() {
    let hook = load_contract("hook-stack.rules.json");

    // 1. Wrong opening block + missing CTA
    let missing_hook = "[NARASI 0.0-10.0s]\nLangsung bahas isi tanpa hook dan tanpa penutup.";
    let r1 = validate_dsl_with_json_ruleset(missing_hook, &hook).unwrap();
    let ids1: Vec<&str> = r1.issues.iter().map(|i| i.rule_id.as_str()).collect();
    assert!(ids1.contains(&"RULE-HOOK-001"));
    assert!(ids1.contains(&"RULE-HOOK-002"));
    assert!(!r1.passed);
    assert_eq!(r1.hard_failure_count, 2);

    // 2. Opening hook exceeds 3.5s, lacks verbal/context, and VISUAL_TEXT > 12 words
    let bloated_hook = r#"[HOOK 0.0-4.5s]
visual: Animasi pembuka panjang

[VISUAL_TEXT 4.5-9.0s]
Ini adalah teks headline di layar yang terlalu panjang karena memuat lebih dari dua belas kata sekaligus.

[CTA 9.0-12.0s]
Ikuti akun ini sekarang."#;

    let r2 = validate_dsl_with_json_ruleset(bloated_hook, &hook).unwrap();
    let ids2: Vec<&str> = r2.issues.iter().map(|i| i.rule_id.as_str()).collect();
    assert!(ids2.contains(&"RULE-HOOK-001"), "hook > 3.5s");
    assert!(ids2.contains(&"RULE-HOOK-003"), "missing verbal:");
    assert!(ids2.contains(&"RULE-HOOK-004"), "missing context: [UNVERIFIED]");
    assert!(ids2.contains(&"RULE-HOOK-005"), "visual text > 12 words [UNVERIFIED]");
    assert_eq!(r2.unverified_triggered_count, 2);
}

#[test]
fn safe_zone_rules_verify_tiktok_youtube_shorts_instagram_reels_and_4k_scaling() {
    let safe_zone = load_contract("safe-zone.rules.json");

    // 1. TikTok 4K (2160x3840) centered overlay scales cleanly to 1080x1920 safe box (X:120..780, Y:240..1260)
    let tt_4k_safe = validate_safe_zone_json(
        "tiktok",
        OverlayBox {
            x: 320,
            y: 640,
            width: 1120,
            height: 640,
        },
        2160,
        3840,
        false,
        &safe_zone,
    )
    .unwrap();
    assert!(tt_4k_safe.passed);
    assert_eq!(tt_4k_safe.score, 100);
    assert_eq!(
        tt_4k_safe.normalized_box,
        OverlayBox {
            x: 160,
            y: 320,
            width: 560,
            height: 320
        }
    );

    // 2. TikTok bottom + right-rail collision triggers both HARD_RULEs
    let tt_fail = validate_safe_zone_json(
        "tiktok",
        OverlayBox {
            x: 520,
            y: 1180,
            width: 380,
            height: 240,
        },
        1080,
        1920,
        false,
        &safe_zone,
    )
    .unwrap();
    assert!(!tt_fail.passed);
    assert_eq!(tt_fail.hard_failure_count, 2);
    assert_eq!(tt_fail.score, 0);

    // 3. YouTube Shorts exact boundary check (X:48..888, Y:288..1248)
    let yt_exact = validate_safe_zone_json(
        "youtube_shorts",
        OverlayBox {
            x: 48,
            y: 288,
            width: 840,
            height: 960,
        },
        1080,
        1920,
        false,
        &safe_zone,
    )
    .unwrap();
    assert!(yt_exact.passed);
    assert_eq!(yt_exact.issues.len(), 0);

    let yt_top_violation = validate_safe_zone_json(
        "youtube_shorts",
        OverlayBox {
            x: 48,
            y: 280,
            width: 400,
            height: 200,
        },
        1080,
        1920,
        false,
        &safe_zone,
    )
    .unwrap();
    assert!(!yt_top_violation.passed);
    assert_eq!(yt_top_violation.issues[0].rule_id, "RULE-SAFE-YT-001");

    // 4. Instagram Reels verified 40% disclaimer rule vs unverified standard guardrail
    let ig_disclaimer_fail = validate_safe_zone_json(
        "instagram_reels",
        OverlayBox {
            x: 100,
            y: 960,
            width: 700,
            height: 240, // y_end = 1200 > 1152
        },
        1080,
        1920,
        true,
        &safe_zone,
    )
    .unwrap();
    assert!(!ig_disclaimer_fail.passed);
    assert_eq!(ig_disclaimer_fail.issues.len(), 1);
    assert_eq!(ig_disclaimer_fail.issues[0].rule_id, "RULE-SAFE-IG-001");
    assert_eq!(
        ig_disclaimer_fail.issues[0].severity,
        ValidationSeverity::HardRule
    );
    assert_eq!(ig_disclaimer_fail.issues[0].verification_status, "Verified");

    let ig_unverified_guideline = validate_safe_zone_json(
        "instagram_reels",
        OverlayBox {
            x: 20, // < 65px left guardrail
            y: 320,
            width: 600,
            height: 240,
        },
        1080,
        1920,
        false,
        &safe_zone,
    )
    .unwrap();
    assert!(ig_unverified_guideline.passed);
    assert_eq!(ig_unverified_guideline.guideline_count, 1);
    assert_eq!(ig_unverified_guideline.issues[0].rule_id, "RULE-SAFE-IG-002");
    assert_eq!(
        ig_unverified_guideline.issues[0].verification_status,
        "[UNVERIFIED]"
    );
}

#[test]
fn inline_script_overlay_collision_propagates_exact_line_span() {
    let hook = load_contract("hook-stack.rules.json");
    let safe_zone = load_contract("safe-zone.rules.json");

    let script = r#"[HOOK 0.0-3.0s]
visual: Demo cepat
verbal: Lihat posisi teks ini
context: Cek apakah tertutup tombol kanan TikTok.

[OVERLAY platform=tiktok x=620 y=1180 w=360 h=220]

[CTA 3.0-6.0s]
Simpan panduan ini."#;

    let report = validate_dsl_bundle_json(script, &[&hook], Some(&safe_zone), None).unwrap();
    assert!(!report.passed);
    let safe_issue = report
        .issues
        .iter()
        .find(|i| i.rule_id == "RULE-SAFE-TT-001")
        .expect("expected inline overlay RULE-SAFE-TT-001");
    assert_eq!(safe_issue.line_start, Some(6));
    assert_eq!(safe_issue.line_end, Some(6));
}

#[test]
fn error_paths_return_typed_errors_instead_of_silent_failures() {
    let safe_zone = load_contract("safe-zone.rules.json");

    let unknown_platform = validate_safe_zone_json(
        "snapchat",
        OverlayBox {
            x: 100,
            y: 300,
            width: 400,
            height: 200,
        },
        1080,
        1920,
        false,
        &safe_zone,
    );
    assert!(matches!(unknown_platform, Err(DslError::UnknownPlatform { .. })));

    let zero_canvas = validate_safe_zone_json(
        "tiktok",
        OverlayBox {
            x: 100,
            y: 300,
            width: 400,
            height: 200,
        },
        0,
        1920,
        false,
        &safe_zone,
    );
    assert!(matches!(
        zero_canvas,
        Err(DslError::InvalidCanvasDimensions { .. })
    ));

    let bad_json = validate_dsl_with_json_ruleset("[HOOK]", "{not valid json");
    assert!(matches!(bad_json, Err(DslError::ContractParse { .. })));
}
