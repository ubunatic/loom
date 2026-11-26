# 507 — Epic: reconcile spec orphan keys and unspecced constants

**Status**: Open
**Priority**: P3 (Low)
**Severity**: Minor
**Category**: Epic
**Related**:

---

## 1. Problem & Motivation
`gokay assess --json` reports `schema_valid: true` across 10 spec files / 14 schemas, but identifies:
- `orphan_keys: 58`
- `unspecced_constants: 45`
- `shadowed_constants: 68`

Note: some candidate paths reported by `gokay assess` come from stale `.claude/worktrees/` checkouts and should be filtered or cleaned up during assessment.

## 2. Technical Specification / Findings
Milestones:
1. Clean up or ignore `.claude/worktrees/` in spec posture audits so counts reflect only tracked workspace files.
2. Audit `orphan_keys` in `spec/*.yaml` — either wire them into `specdefaults` / callers or remove obsolete keys.
3. Audit `unspecced_constants` and `shadowed_constants` across packages and decide which belong in `spec/*.yaml` vs local test/demo constants.

## 3. Implementation & Verification Plan
- Break out child tickets per spec domain (`themes`, `defaults`, `markup`, etc.) once audited.
- Re-run `gokay assess --json` and confirm `orphan_keys` and `shadowed_constants` drop as planned.
