// ============================================================
// File      : ast.rs
// Proyek    : ContentHub (packages/dsl-rust)
// Deskripsi : Struktur AST naskah ContentHub DSL beserta rentang baris, direktif, dan overlay
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;

/// Rentang waktu satu segmen naskah dalam satuan detik (misal `0.0-3.0s` atau `00:03-00:12`).
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct TimeRange {
    pub start_sec: f64,
    pub end_sec: f64,
}

impl TimeRange {
    /// Menghitung durasi segmen dalam detik.
    pub fn duration_sec(&self) -> f64 {
        (self.end_sec - self.start_sec).max(0.0)
    }

    /// Menghitung jarak jeda waktu minimum antara dua rentang (0.0 bila saling beririsan).
    pub fn gap_seconds(&self, other: &Self) -> f64 {
        if self.end_sec < other.start_sec {
            other.start_sec - self.end_sec
        } else if other.end_sec < self.start_sec {
            self.start_sec - other.end_sec
        } else {
            0.0
        }
    }
}

/// Representasi baris konten asli beserta nomor baris 1-indexed untuk pelaporan diagnostik presisi.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct ContentLine {
    pub line_number: usize,
    pub text: String,
}

/// Kotak pembatas elemen overlay teks/logo dalam piksel pada kanvas video vertikal 9:16.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub struct OverlayBox {
    pub x: i64,
    pub y: i64,
    pub width: i64,
    pub height: i64,
}

impl OverlayBox {
    /// Koordinat tepi kanan kotak (`x + width`).
    pub fn x_end(&self) -> i64 {
        self.x + self.width
    }

    /// Koordinat tepi bawah kotak (`y + height`).
    pub fn y_end(&self) -> i64 {
        self.y + self.height
    }
}

/// Direktif overlay yang dideklarasikan langsung di dalam naskah DSL (`[OVERLAY ...]` atau `overlay:`).
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct ScriptOverlaySpec {
    pub platform: Option<String>,
    pub bounding_box: OverlayBox,
    pub frame_width: i64,
    pub frame_height: i64,
    pub has_disclaimer: bool,
    pub line_start: usize,
    pub line_end: usize,
}

/// Satu blok AST terstruktur (`[HOOK]`, `[KONSEP_INTI]`, `[ANALOGI]`, `[NARASI]`, `[VISUAL_CUE]`, dll.).
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct DslBlock {
    pub tag: String,
    pub time_range: Option<TimeRange>,
    pub attributes: BTreeMap<String, String>,
    pub directives: BTreeMap<String, String>,
    pub line_start: usize,
    pub line_end: usize,
    pub lines: Vec<ContentLine>,
    pub content: String,
    pub word_count: usize,
}

/// Diagnostik sintaks yang ditemukan pada tahap parsing sebelum evaluasi aturan kontrak.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct ParseDiagnostic {
    pub code: String,
    pub line_number: usize,
    pub message: String,
}

/// Hasil lengkap parsing satu dokumen naskah ContentHub DSL.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct ScriptDocument {
    pub blocks: Vec<DslBlock>,
    pub overlays: Vec<ScriptOverlaySpec>,
    pub diagnostics: Vec<ParseDiagnostic>,
    pub total_lines: usize,
}
