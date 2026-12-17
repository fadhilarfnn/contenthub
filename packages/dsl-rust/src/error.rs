// ============================================================
// File      : error.rs
// Proyek    : ContentHub (packages/dsl-rust)
// Deskripsi : Definisi error domain deterministik tanpa silent failure (AGENT.md Bagian 6)
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

use std::fmt;

/// Kesalahan domain terstruktur dari parser maupun evaluator kontrak JSON.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum DslError {
    ContractParse {
        context: String,
        detail: String,
    },
    InvalidCanvasDimensions {
        width: i64,
        height: i64,
    },
    UnknownPlatform {
        platform: String,
    },
    InvalidOverlayBox {
        detail: String,
    },
    Serialization {
        detail: String,
    },
}

impl fmt::Display for DslError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::ContractParse { context, detail } => {
                write!(f, "failed to parse {context} contract JSON: {detail}")
            }
            Self::InvalidCanvasDimensions { width, height } => {
                write!(
                    f,
                    "frame dimensions must be strictly positive, got {width}x{height}"
                )
            }
            Self::UnknownPlatform { platform } => {
                write!(f, "unsupported platform '{platform}' in safe-zone contract")
            }
            Self::InvalidOverlayBox { detail } => {
                write!(f, "invalid overlay bounding box: {detail}")
            }
            Self::Serialization { detail } => {
                write!(f, "failed to serialize validation output: {detail}")
            }
        }
    }
}

impl std::error::Error for DslError {}
