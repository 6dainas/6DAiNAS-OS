// The catalog's review gate (#38), used by scripts/validate-catalog.mjs.
import { appRisks } from '../../apps/shared/app-risks.mjs'

/** How a risk is written in catalog-approvals.json: "privileged", "capability:SYS_ADMIN", ... */
export const riskKey = risk => (risk.detail ? `${risk.code}:${risk.detail}` : risk.code)

/**
 * Extra access an app asks for without an approval, and approvals nothing
 * needs any more (they would silently allow the access to come back).
 */
export function accessProblems(app, manifest, approvals) {
  const problems = []
  const approved = new Set(approvals[app]?.access ?? [])
  const used = new Set()
  if (approvals[app] && !approvals[app].reason?.trim()) problems.push('approval without a reason')
  for (const risk of appRisks(manifest)) {
    const key = riskKey(risk)
    if (approved.has(key)) used.add(key)
    else problems.push(`${risk.service || 'top level'} asks for ${key}; remove it, or approve it with a reason in scripts/catalog-approvals.json`)
  }
  for (const key of approved) {
    if (!used.has(key)) problems.push(`approval for ${key} is not needed any more; remove it from scripts/catalog-approvals.json`)
  }
  return problems
}

/** Images whose content can change after the review: no digest and no version in the tag. */
export function imageProblems(manifest) {
  const problems = []
  for (const [name, service] of Object.entries(manifest.services ?? {})) {
    const image = String(service?.image ?? '')
    if (!image || /@sha256:[0-9a-f]{64}$/.test(image)) continue
    const tag = /:([^/:]+)$/.exec(image)?.[1] ?? ''
    if (!/\d/.test(tag) || /^(latest|stable|main|master|lts|edge|nightly|dev|develop)\b/i.test(tag)) {
      problems.push(`${name} uses the image ${image}, which can change at any time; add a version tag or a digest (@sha256:...)`)
    }
  }
  return problems
}
