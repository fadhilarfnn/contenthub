# ContentHub WASM Output Target (`apps/web/src/lib/wasm`)

Direktori ini menyimpan artefak WebAssembly terkompilasi langsung dari `packages/dsl-rust` menggunakan target `wasm32-unknown-unknown` dan `wasm-bindgen 0.2.100`:

- `contenthub_dsl_bg.wasm` — Modul WebAssembly murni hasil kompilasi `--release --features wasm`.
- `contenthub_dsl.js` / `contenthub_dsl.d.ts` — Wrapper ES module & deklarasi tipe TypeScript (`--target web`).
- **Jembatan Browser:** `src/lib/dsl/wasmBridge.ts` memuat modul ini secara otomatis saat `ValidatorWorkbench` dibuka, dengan fallback deterministik 1:1 ke `src/lib/dsl/validator.ts` bila dijalankan di lingkungan Node tanpa DOM/fetch.

## Cara Rebuild Ulang Artefak WASM

```bash
cargo build --manifest-path packages/dsl-rust/Cargo.toml --target wasm32-unknown-unknown --features wasm --release
wasm-bindgen packages/dsl-rust/target/wasm32-unknown-unknown/release/contenthub_dsl.wasm --target web --out-dir apps/web/src/lib/wasm
```
