# ScaffolDev Handoff — ContentHub (Phase 0)

- **Skill Standard:** `scafoldev` (`rasyiq03/web-dev-skills` v0.2.0 — `web-build` & `web-design`)
- **Chosen Style:** `data-utility` (`slate-light`: `#0F172A` ink, `#F8FAFC` paper, `#1D4ED8` accent, `#475569` muted)
- **Typography:** `Public Sans` (UI & prose) + `IBM Plex Mono` (`tabular-nums` for rule IDs, pixel coordinates, timestamps, and KPIs)

## Architectural Alignment (`AGENT.md`)
1. **No Hardcoded Rules:** All DSL and UI Safe Zone evaluations in the live workbench read directly from `/contracts/dsl-rules/education.rules.json`, `/contracts/dsl-rules/hook-stack.rules.json`, and `/contracts/dsl-rules/safe-zone.rules.json`.
2. **Generated Contract Types:** Request/response types are maintained in `apps/web/src/lib/api/openapi.types.ts` directly mirrored from `contracts/openapi.yaml`.
3. **Unverified Transparency:** Any specification marked `[UNVERIFIED]` in `docs/references/INDEX.md` (`REF-UI-03` non-disclaimer pixel estimates and `REF-HOOK-03` sub-second heuristic breakdown) surfaces visibly with an explicit `[UNVERIFIED]` label in the UI.
