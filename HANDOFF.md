# Audit fix handoff (2026-11-01, ~22:00 UTC)

This file is on the `audit/evidence` branch. It records where the November 2026 audit fixes stand, so a new session can continue the work.

## Released
- **`v0.6.0-beta.5`**: tag on `main` @ `a50b82e`. It contains:
  - all P0 fixes;
  - the P1 frontend fixes (PR #67);
  - the P1 stability fixes (PR #69);
  - the non-root test fix (PR #70);
  - the P1 backend security fixes (PR #71).
- **Release workflow:** the first run (41354205123) failed in validate, at the UI step (`pnpm test --run` is rejected by pnpm 9). Fixed by PR #72 (`main` @ `956e310`). The owner must delete the release and the `v0.6.0-beta.5` tag, then re-publish from `main`. After that, check the release has the amd64, arm64 and arm-7 tarballs plus `checksums.txt`.

## P1 status (board: https://github.com/users/6dainas/projects/1)
| State | Issues |
|---|---|
| Done (closed) | #16 #18 #19 #20 #22 #23 #26 #28 #29 #30 #31 #32 #34 |
| Partial, open, `status:in-review` | #13 #17 #21 #24 #25 #33 (each has a progress report saying what's left) |
| Group B, on `fix/p1-supply-chain` @ `f64f410` (PR #68, not merged; mergeable, CI was running at handoff) | Done, not yet reported: #14 (32a741e), #15 (08a5190). Partial, not yet reported: #12 (f64f410). Not started: #27. Already reported earlier: #13, #26, #28 |

**Group B notes (from its final report):**
- Main is already merged into the branch (e59e7f0 = main @ a50b82e). release.yml now calls `ci.yml`, main's `pnpm audit` step moved into ci.yml's UI job, and `TestUpdateProgress` is un-skipped (20/20 runs passed with `-race`).
- **Owner action for #12 (release signing):** run `openssl genpkey -algorithm ed25519 -out release-signing.key`, then `gh secret set RELEASE_SIGNING_KEY < release-signing.key`, then run `scripts/release/set-signing-key.sh` on the public key and commit. Releases stay unsigned until then.
- **Owner action:** deploy the updated Cloudflare Worker (`cloudflare-install-worker.js`).
- Branch protection needs GitHub Pro (the API returns 403).
- #15 exceptions: CopyParty's login is baked into its image, and RagFlow's backend passwords are hard-coded in its image, so only RagFlow's ports were bound to localhost.
- Follow-up: write the app secrets key file atomically with `platform.WriteFileAtomic`.
- Proof folders for 12, 14 and 15 are complete in `proof/b-supply-chain/`. Publish them with the pipeline below, then merge PR #68 once CI is green, and reopen #12 (and #13 if it closes).

**Partial issues waiting on an owner decision or a device:**
- **#25:** accept or reject the two advisories on the audit ignore list (markdown-it 12, music-metadata 7), and decide whether to keep the release audit gate.
- **#21:** needs the project's own OAuth apps and relay.
- **#17:** role checks in the other services (design decision).
- **#13:** 189 govulncheck findings are baselined.
- **#24:** run the services as non-root, and add rclone RC auth (needs installer work).
- **#33:** background jobs aren't awaited on shutdown.

## Resuming group B (PR #68)
1. Merge `origin/main` into `fix/p1-supply-chain` with a merge commit; never rebase or force-push. The conflict is in `.github/workflows/release.yml`: keep both the hardening and main's `pnpm audit` step. `services/gateway/go.mod` must keep `afero` as a direct dependency.
2. Once #30 is on main (it is), remove `TestUpdateProgress` from `SKIP_TESTS` if it passes with `-race -count=20`.
3. Verify on a clean worktree, both as root and as a non-root user (`setpriv --reuid=65534`; see `tools/gotest-loop.sh`). GitHub runners aren't root.
4. Publish each issue (below), merge PR #68, then reopen the partial issues: the `Fixes #N` lines in their commits auto-close them on merge.

## Report pipeline (`tools/`)
Each finished issue has a proof folder `proof/<group>/<N>/` containing `before-code.txt`, `before.txt`, `after-code.txt`, `after.txt`, `report.md` and `meta.json` (`issue`, `status` done|partial, `commit`, `title`).

1. `publish_issue.py <proof-dir> <branch>` renders the before/after PNGs and GIF into `issue-<N>/` on this branch. It needs Playwright and PIL, and imports `build_cards.py`, `shoot.cjs` and `make_gifs.py`; fix the paths at the top of the script for the new location. Commit and push this branch afterwards.
2. `compose_comment.py <proof-dir> <branch> <evidence-sha>` writes `comment.md`.
3. To post:
   - **Done:** `complete_issue.sh <N> comment.md` posts the report and closes the issue.
   - **Partial:** post the comment only, then label the issue `status:in-review`.
4. Remove `status:*` labels from closed issues and set `status:in-progress` on the next issue.
5. Update the board: run the "Sync audit issues to project" workflow on `ops/project-sync` (`workflow_dispatch`). It maps labels to Status, and closed issues to Done.
6. Update the tracker page https://claude.ai/artifact/7vx2vRrDjJMkQJMZxD27p6: collection `tasks`, docs SEC-xx / REL-xx / UI-xx, field `status` (`todo` | `in_progress` | `done`).

## Branches
- `main`: released code.
- `fix/p1-supply-chain`: group B, open as PR #68.
- `ops/project-sync`: board sync workflow (not merged into main; it runs from this branch).
- `audit/evidence`: images, `proof/`, `tools/` and this file.
- `fix/p1-frontend`, `fix/p1-stability`, `fix/p1-backend-security` and `fix/test-appstore-nonroot` are merged and can be deleted.

## Next after P1
P2 and P3 issues are on the board in the Ready / Backlog columns.
