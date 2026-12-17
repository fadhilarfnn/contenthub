# `packages/dsl-rust` — ContentHub Deterministic DSL Engine

Mesin parser AST dan evaluator kontrak berbasis data (*pure function*, `#![forbid(unsafe_code)]`, bebas I/O jaringan/database) untuk **ContentHub**.

## Kapabilitas 1:1 terhadap Kontrak (`contracts/dsl-rules/*.json`)
- **Parser AST (`src/parser.rs`, `src/ast.rs`):** Mengurai blok `[HOOK]`, `[KONSEP_INTI]`, `[ANALOGI]`, `[NARASI]`, `[VISUAL_TEXT]`, `[VISUAL_CUE]`, `[CTA]`/`[RECAP/CTA]`, dan `[OVERLAY ...]` lengkap dengan nomor baris 1-indexed, timestamp detik (`0.0-3.0s`) maupun menit (`00:03-00:12`), atribut `key=value`, direktif sub-baris (`visual:`, `verbal:`, `context:`), serta diagnostik sintaks.
- **Evaluator Pedagogi & Hook (`src/rules_script.rs`):** Mencakup seluruh 9 predikat deklaratif (`RULE-EDU-001..006` & `RULE-HOOK-001..005`) dengan sitasi sumber primer dan pelestarian flag `[UNVERIFIED]`.
- **Evaluator Geometri UI Safe Zone (`src/rules_safe_zone.rs`):** Mencakup seluruh 4 predikat geometri (`RULE-SAFE-TT-*`, `RULE-SAFE-YT-*`, `RULE-SAFE-IG-*`) termasuk normalisasi resolusi frame (HD/FHD/4K -> `1080×1920`).
- **Target Distribusi:**
  1. **Rust Library (`rlib`)** untuk integrasi internal & pengujian kontrak.
  2. **CLI Binary (`contenthub-dsl-cli`)** untuk orkestrasi backend Go / CI (`parse`, `validate`, `safe-zone`).
  3. **WebAssembly (`apps/web/src/lib/wasm/`)** via `wasm32-unknown-unknown` + `wasm-bindgen` untuk validasi instan di browser.

## Perintah Build & Pengujian
```bash
# Unit & integration tests terhadap contracts/dsl-rules/*.json
cargo test

# Static lint ketat (zero warnings)
cargo clippy --all-targets -- -D warnings

# Kompilasi WebAssembly untuk apps/web
cargo build --target wasm32-unknown-unknown --features wasm --release
wasm-bindgen target/wasm32-unknown-unknown/release/contenthub_dsl.wasm \
  --target web \
  --out-dir ../../apps/web/src/lib/wasm
```
