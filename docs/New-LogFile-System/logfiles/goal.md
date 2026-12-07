# Goals

Updated: 2026-08-12 17:47 IST

## G0 - Production Baseline Before UI 2.0 [DONE]

Both GitHub histories were reconciled, the organization baseline was preserved, UI 1.x remained
operational, and the independent `ui-v2.0` branch and `apps/ui-v2.0` path were created.

## G1 - Interactive UI 2.0 Foundation [DONE]

The authenticated dashboard shell and initial operational pages consume normalized live service
data, remain additive under `/ui-v2/`, and keep unsupported actions visibly gated.

## G2 - Hardened File Manager [IMPLEMENTED / RELEASE PENDING]

The responsive File Manager and restricted `/v1/file-manager` API are implemented, tested, built,
and active on the sandbox. Exit requires committed source plus fresh-install, upgrade, reboot, and
rollback evidence from release artifacts.

## G3 - UI 2.0 Production Integration [ACTIVE]

Exit criteria:

- Close or explicitly gate every missing server contract.
- Complete authentication, authorization, audit, offline, accessibility, browser, and responsive
  acceptance testing.
- Keep UI 1.x builds and rollback operational.
- Validate signed release artifacts on a clean supported machine.

## G4 - Controlled UI 2.0 Default Rollout [PLANNED]

After parity and production-integration sign-off, provide an opt-in migration, execute a rollback
drill, then switch the default route only after owner approval.
