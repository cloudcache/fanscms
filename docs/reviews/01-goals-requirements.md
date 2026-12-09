# 01 — Goals & Requirements Alignment

**Date:** 2026-06-08 · **Dimension:** Goals / requirements clarity, consistency, and alignment with implementation.

## Overall assessment

The project has an unusually strong *intent* layer: the CMMI3 SRS (`docs/software-requirements-specification-cmmi3.md`, v2.0, 2026-04-26) is a genuinely well-structured requirements baseline with numbered, prioritized (P0/P1/P2) requirements (FR/PR/SR/RR), explicit scope boundaries (§14), and stated assumptions. Spot-checking representative requirements against code confirms the core is real (dual creator/visitor plan model, login lockout, multi-source import, workspace model). The main weakness is **documentation hygiene and traceability**: the requirements baseline coexists with ~40 overlapping v1/v2/v3 design docs spanning a 3-month evolution window, and a foundational architecture doc describes an abandoned encryption system yet is still cited as authoritative. Per-requirement acceptance criteria are largely absent, and the mandated requirement-ID traceability (§15.2) is implemented by zero design docs.

## Findings

### G1 — [High] Primary architecture doc describes an abandoned encryption system, still cited as authoritative
- **Evidence:** `docs/multi-tenant-platform-architecture.md` (v1.0) §5–6 specify a full WASM + AES-256-GCM + KMS + IPFS encrypted-content pipeline (`encrypted_assets`, `EncryptionEnvelope`, `decrypt_envelope`). No code implements any of it (no `.rs`/WASM, no `encrypted_assets` references). The actual mechanism is blur/full variant synthesis (`internal/build/variant_synthesis_test.go`, `internal/build/access_artifacts.go`, `internal/render/ssg.go`). The SRS still lists this doc as a primary reference (line ~50).
- **Impact:** A reader treating the doc as source of truth expects cryptographic content protection that does not exist — the real model is server-gated blur substitution, a materially weaker guarantee. Dangerous given SR-011 ("protected content must not leak via static build/cache/routing").
- **Recommendation:** Add a "Superseded by blur/full model — see `design-paid-content-v2.md`" banner at the top of the doc; remove/qualify its citation in the SRS.

### G2 — [High] No per-requirement acceptance/success criteria
- **Evidence:** SRS §15 defines verification *principles* but the 130+ requirements carry no measurable pass conditions. Only PR-001 ("≤2s") and PR-004 are quantified.
- **Impact:** Requirements like FR-028 (write-after-read consistency) or SR-011 (no leakage) cannot be objectively verified or closed; "done" is subjective, undermining the CMMI3 framing.
- **Recommendation:** Attach a one-line acceptance criterion + verification method to each P0/P1 requirement, prioritizing SR-* and consistency requirements.

### G3 — [High] Mandated requirement-ID traceability not implemented by any design doc
- **Evidence:** SRS §15.2 requires each design/test doc to map to requirement IDs. A grep for `FR-0/PR-0/SR-0/IR-0` across `docs/` (excluding the SRS) returns zero matches.
- **Impact:** Forward/backward traceability — a core CMMI3 practice the doc invokes — does not exist.
- **Recommendation:** Backfill a traceability matrix (FR-* → design doc → test) or downgrade the CMMI3 traceability claim to aspirational.

### G4 — [Medium] Conflicting versioned docs with no canonical-version index
- **Evidence:** Parallel-version docs (`creator-subsite-plan-v3`, `build-system-design-v2`, `design-paid-content-v2`, `cms-router-design-v1`, `deployment-v2-router` vs older `deployment.md`). `creator-subsite-plan-v3.md` (35KB) is not in the SRS reference list while `creator-system.md` is. No index declares which is current.
- **Impact:** Readers can't tell which deployment/router/payment doc is authoritative.
- **Recommendation:** Add `docs/README.md` marking each doc Current / Superseded / Historical with the superseding doc named.

### G5 — [Medium] SRS migration goal contradicts actual install mechanism
- **Evidence:** DI-020/IR-023/MR-001 describe ordered incremental migrations; `migrations/` has 28 numbered files. But the installer runs a single consolidated `migrations/init.sql` (`internal/install/service.go`, `cmd/server/main.go:141`); no migration runner exists. MR-007 itself notes a still-needed transition.
- **Impact:** The documented upgrade story is not how the system evolves schema; numbered migrations look like historical artifacts, not an executable chain.
- **Recommendation:** Clarify that `init.sql` is the install path; document the real upgrade procedure or implement an ordered migration runner.

### G6 — [Medium] Flagship "closure" goals stated as open design though largely built
- **Evidence:** `tenant-workspace-and-monetization-change-design.md` (139KB, "Design v1") §4 frames Hugo-workspace mastery and monetization takeover as future design, but much is built (`internal/workspace/` full module, workspace tables, full-site import, variant synthesis).
- **Impact:** The largest, most recent doc reads as "not yet done" while significant portions shipped; no implementation-status annotations.
- **Recommendation:** Add per-section status badges (Done / Partial / Planned).

### G7 — [Medium] Architecture doc version predates the pivot; shouldn't anchor the baseline
- **Evidence:** `multi-tenant-platform-architecture.md` (2026-03-22) describes a "WordPress MU style" encrypted-asset platform; the system pivoted to Hugo-workspace + blur monetization by May. The SRS (04-26) cites both old and new without reconciling.
- **Recommendation:** Rewrite the architecture overview to the Hugo-workspace direction or demote it to "v1 historical."

### G8 — [Low] Doc status/provenance fields stale and inconsistent
- **Evidence:** `creator-plan-and-visitor-subscription-design.md` is "等待评审" though implemented; `creator-system.md` is "设计阶段" though creator roles are built.
- **Recommendation:** Sweep status fields to reflect reality, or drop them if unmaintained.

### G9 — [Low] `docs/reviews/` baselines absent despite §15.3 mandate
- **Evidence:** §15.3 requires maintained baselines and per-release change notes (CM-008); none found.
- **Recommendation:** Populate baseline/release artifacts or scope the CM/DI requirements down to what will be maintained. *(This review series begins populating `docs/reviews/`.)*

### G10 — [Info] Spot-checked goals that ARE genuinely delivered
- FR-006/SR-005 login lockout — `internal/auth/service.go:138-165`.
- FR-100/MR-008 multi-source import (Hugo/Ghost/WordPress) — `internal/importer/parser.go:130-146`.
- FR-110 dual plan model + IR-032 Stripe/PayPal/x402 — `internal/payment/{stripe,paypal,x402}.go`, `internal/tenant/handler_plans.go`.
- FR-056 blur/full variant distribution — `internal/build/variant_synthesis_test.go`, `access_artifacts.go`.

**Net:** Goal *content* is strong and mostly delivered; goal *hygiene* (versioning, traceability, status accuracy, abandoned-encryption narrative) is the principal risk. The single most important fix is **G1**.
