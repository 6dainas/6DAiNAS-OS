import type { RiskLine } from '../../../shared/app-risks.mjs'
import { t } from '@/i18n'

export type { RiskLine }

/**
 * What a Compose file asks for beyond a normal container (#38), one line per
 * kind of access. The YAML parser and the rules load only when an app is about
 * to be installed. A file they cannot read is reported as such, not as safe.
 */
export async function composeRisks(yaml: string): Promise<RiskLine[]> {
  const [{ parse }, { riskSummary }] = await Promise.all([import('yaml'), import('../../../shared/app-risks.mjs')])
  try {
    return riskSummary(parse(yaml, { merge: true }))
  } catch {
    return [{ code: 'unreadable', text: t('The settings of this app could not be checked'), details: [] }]
  }
}
