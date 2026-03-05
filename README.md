# go-style-guard

A report-first Go style guard skill for Codex.

It scans code in two phases:

1. broad candidate collection
2. blacklist/whitelist filtering

It does **not** auto-edit code by default.

## Install To Codex

This skill is a plain folder. Install it by linking or copying into `$CODEX_HOME/skills`.

### Option A: symlink (recommended)

```bash
mkdir -p "$CODEX_HOME/skills"
ln -s "/ABS/PATH/TO/go-style-guard" "$CODEX_HOME/skills/go-style-guard"
```

### Option B: copy

```bash
mkdir -p "$CODEX_HOME/skills"
cp -R "/ABS/PATH/TO/go-style-guard" "$CODEX_HOME/skills/go-style-guard"
```

Start a new Codex session after installation so the skill can be discovered.

## Files

- Skill entry: `SKILL.md`
- Default config: `config/style_guard_rules.yaml`
- User overlay example: `config/style_guard_user_overlay.example.yaml`
- Scanner: `scripts/scan_style_guard.go`

## Run

Run from the skill directory:

```bash
cd "$CODEX_HOME/skills/go-style-guard"
go run ./scripts/scan_style_guard.go \
  -root /ABS/PATH/TO/PROJECT \
  -config ./config/style_guard_rules.yaml \
  -out /ABS/PATH/TO/PROJECT/docs/style_guard_report.md
```

## Use Overlay Config

Use default config + your own overlay:

```bash
cd "$CODEX_HOME/skills/go-style-guard"
go run ./scripts/scan_style_guard.go \
  -root /ABS/PATH/TO/PROJECT \
  -config ./config/style_guard_rules.yaml \
  -user-config ./config/style_guard_user_overlay.example.yaml \
  -out /ABS/PATH/TO/PROJECT/docs/style_guard_report.md
```

Overlay list behavior:

- `item`: add item
- `"-item"`: remove item from default list

## Project Local Overlay (Auto Loaded)

By default, scanner also loads project-local overlay under `-root` if file exists:

- `.skill-go-style-guard-rules.yaml`

Disable this behavior:

```bash
cd "$CODEX_HOME/skills/go-style-guard"
go run ./scripts/scan_style_guard.go \
  -root /ABS/PATH/TO/PROJECT \
  -config ./config/style_guard_rules.yaml \
  -no-project-overlay
```

## Configure Rules

Edit `config/style_guard_rules.yaml`:

- `scope`: include/exclude paths and file suffixes
- `naming.receiver`: receiver length and receiver token rules
- `naming.symbol`: symbol token black/white lists
- `naming.local`: short local variable whitelist
- `scheduler`: allowed scheduler-style paths for sleep/ticker/loop checks

Additional migration guardrails:

- `package_name_blacklist_token`: package name contains blacklisted token (for example `mgr`)
- `type_file_name_out_of_sync`: likely type-derived file name is not synced with primary type name
- `type_test_file_name_out_of_sync`: companion `_test.go` file likely needs the same rename

## Typical Workflow

1. run scanner
2. review `Message Aggregation` section first
3. update whitelist/blacklist
4. re-run scanner
5. after confirmation, apply code edits separately
