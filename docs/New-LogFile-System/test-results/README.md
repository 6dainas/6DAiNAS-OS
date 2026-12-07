# 6DAiNAS-OS Test Evidence Policy

Everything below `docs/New-LogFile-System/test-results/` is permanent, append-only validation
evidence for 6DAiNAS-OS.

- Create a new `YYYY-MM-DD_HH-mm-ss_IST/` directory for every evidence run.
- Never overwrite, delete, truncate, rename, move, clean, prune, purge, or reset existing evidence.
- Preserve failed results as well as successful retests.
- Store compact logs, summaries, screenshots, checksums, and structured evidence only.
- Keep temporary raw output outside this directory and discard it after extracting the compact
  evidence.
- Never store prompts, AI responses, credentials, tokens, private keys, environment dumps, or
  private source contents here.
- If evidence appears sensitive, duplicated, obsolete, or unusually large, report it to the owner;
  do not remove it without explicit authorization.

The `logfiles/testing.md` ledger may link to evidence here, but it must not duplicate large output.
