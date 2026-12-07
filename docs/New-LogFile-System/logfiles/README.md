# 6DAiNAS-OS AI Logfiles

Updated: 2026-08-12 17:47 IST

## Purpose

These compact ledgers describe the current 6DAiNAS-OS development state. They replace the imported
sample data from the unrelated project that originally populated this directory.

| File | Use |
| --- | --- |
| `ai-context.md` | Small current-state handoff for AI and developer work |
| `pending-task.md` | Ordered, executable backlog |
| `testing.md` | Compact verification results and evidence links |
| `goal.md` | Active goals, gates, and exit criteria |
| `completed-task.md` | Completed work references |
| `new-feature.md` | Prioritized UI 2.0 and platform feature queue |
| `token-usage.md` | One authoritative usage line per meaningful AI task |

The detailed records under `docs/Log-Files/` remain the historical pre-UI-v2 archive. Do not copy
that long history into these compact current-state ledgers.

## Read Order

1. Read `ai-context.md`.
2. Open only the ledger needed for the current task.
3. Read `testing.md` only when validation history is relevant.
4. Read `token-usage.md` only for usage analysis.

## Update Rules

- Keep entries compact, factual, and timestamped in IST.
- Use stable IDs such as `P1`, `F1`, and `G1`; do not recycle an ID for a different subject.
- Move completed work from pending to completed instead of duplicating its details.
- Keep only current goals, gates, blockers, deployment facts, and verified versions in AI context.
- Separate installed Core versions, Git tags, and UI package versions; they are different streams.
- Store detailed evidence under append-only `docs/New-LogFile-System/test-results/<timestamp>/`.
- Never overwrite, move, rename, truncate, or delete existing test evidence.
- Use persisted provider/runtime usage as token truth; otherwise record `usage:unknown`.
- Never store prompts, responses, credentials, secrets, tokens, private keys, or private source
  contents in these files.
- Do not claim a feature is deployed merely because source code exists; record source, preview,
  sandbox, and release state separately.

## Suggested AI Prompt

`Read docs/New-LogFile-System/logfiles/ai-context.md first. Load only the ledger required for the task, keep entries compact, and update affected records before completion.`
