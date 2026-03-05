---
name: go-style-guard
description: Scan Go code with a two-phase workflow (broad candidate collection, then blacklist/whitelist filtering) for naming and migration-style guardrails. Use this when enforcing receiver naming, forbidden abbreviations, legacy/deps drift, and scheduler-vs-business-file constraints.
---

# Go Style Guard

Use this skill when the user wants to enforce code-style constraints as a repeatable workflow instead of ad-hoc review.

## Scope

This skill is report-first:

1. Broad candidate collection (do not change code yet)
2. Blacklist/whitelist filtering
3. Human confirmation
4. Optional follow-up edits

## Files

- Rule config: `skills/go-style-guard/config/style_guard_rules.yaml`
- User overlay example: `skills/go-style-guard/config/style_guard_user_overlay.example.yaml`
- Scanner: `skills/go-style-guard/scripts/scan_style_guard.go`

## Run

```bash
go run ./skills/go-style-guard/scripts/scan_style_guard.go \
  -root . \
  -config skills/go-style-guard/config/style_guard_rules.yaml \
  -out docs/style_guard_report.md
```

If `-out` is omitted, the report is printed to stdout.

Use optional overlay config to extend/remove defaults:

```bash
go run ./skills/go-style-guard/scripts/scan_style_guard.go \
  -root . \
  -config skills/go-style-guard/config/style_guard_rules.yaml \
  -user-config skills/go-style-guard/config/style_guard_user_overlay.example.yaml \
  -out docs/style_guard_report.md
```

Project-local overlay is loaded by default when file exists:

- `.skill-go-style-guard-rules.yaml` (preferred)
- `.skill-go-style-gurard-rules.yaml` (legacy typo compatibility)

Disable project-local overlay:

```bash
go run ./skills/go-style-guard/scripts/scan_style_guard.go \
  -root . \
  -config skills/go-style-guard/config/style_guard_rules.yaml \
  -no-project-overlay
```

Overlay rule:

- list item without prefix: add to default list
- list item with `-` prefix: remove from default list
- in YAML, `-` prefixed values should be quoted, for example `"-let"`

## Workflow

1. Run scanner and generate report.
2. Review high-priority findings first:
   - receiver length (`<= N`) not in whitelist
   - blacklist tokens in receiver/type/function names (for example `mgr`, `ths`)
   - banned wide names (`deps`, `args`)
   - `time.Sleep`/ticker/infinite loop in non-scheduler paths
3. Confirm edits with user.
4. Apply changes and run scoped tests/coverage.

## Notes

- Keep this skill as policy + scanner. Do not auto-rename by default.
- Tune rules in JSON config, not in scanner code, when possible.
- For migration phases, prefer warnings first, then enforce in CI after noise is reduced.
