import type { RouteLocationNormalized, RouteLocationRaw } from 'vue-router'
import { cachedSetupStatus, type SetupStatus } from '@/services/setup'

/**
 * First-run routing. The status is fetched once per app load and cached:
 *  - no account yet: every route goes to the welcome flow;
 *  - set up: the welcome flow sends people to sign in;
 *  - status unknown (gateway unreachable): navigation is left alone.
 */
export async function setupGuard(
  to: Pick<RouteLocationNormalized, 'name'>,
  loadStatus: () => Promise<SetupStatus | null> = cachedSetupStatus,
): Promise<true | RouteLocationRaw> {
  const status = await loadStatus()
  if (!status) return true
  const onWelcome = to.name === 'welcome'
  if (!status.initialized) return onWelcome ? true : { name: 'welcome' }
  return onWelcome ? { name: 'login' } : true
}
