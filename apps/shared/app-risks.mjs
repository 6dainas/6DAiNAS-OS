/*
 * Which parts of a Compose file give an app more access to the NAS than a
 * normal container has (#38). One list for everyone: the catalog check
 * (scripts/validate-catalog.mjs) refuses an app whose risks are not approved,
 * and both UIs warn with the same list before an install.
 *
 * Input is the parsed Compose file. Anything unclear counts as a risk: a
 * warning too many costs one press, a missing one can cost the NAS.
 */

/** What each risk means, in the words the install dialogs show. */
export const RISK_TEXT = {
  'privileged': 'Full control of this NAS (privileged mode)',
  'docker-socket': 'Control of Docker, which is as good as full control of this NAS',
  'host-path': 'Access to system folders of this NAS',
  'capability': 'Extra system rights',
  'host-namespace': 'Access to other programs that run on this NAS',
  'host-network': 'Direct use of the NAS network, without the usual separation',
  'unconfined': 'Some of the usual security limits are turned off',
  'device': 'Direct access to hardware of this NAS',
}

// What Docker gives every container anyway, plus rights that stay harmless in one.
const COMMON_CAPABILITIES = new Set([
  'AUDIT_WRITE', 'CHOWN', 'DAC_OVERRIDE', 'FOWNER', 'FSETID', 'KILL', 'MKNOD', 'NET_BIND_SERVICE',
  'NET_RAW', 'SETFCAP', 'SETGID', 'SETPCAP', 'SETUID', 'SYS_CHROOT', 'IPC_LOCK', 'SYS_NICE',
])
// Graphics, video, sound, TV tuners, USB serial sticks and VPN tunnels.
const COMMON_DEVICE = /^\/dev\/(dri|kfd|nvidia[\w-]*|video\d+|vchiq|vcsm|vcsm-cma|snd|dvb|ttyUSB\d+|ttyACM\d+|net\/tun)(\/|$)/
// Where a NAS keeps its users' files, and the two files apps read the time zone from.
const DATA_PATH = /^\/(DATA|media|mnt)(\/|$)|^\/etc\/(localtime|timezone)$/
const DOCKER_SOCKET = /^\/(var\/)?run\/docker\.sock$/

const list = value => (Array.isArray(value) ? value : value === undefined || value === null ? [] : [value])
const values = value => (value && typeof value === 'object' ? Object.values(value) : [])
const isOn = value => value !== undefined && value !== null && !/^(false|no|off|0|)$/i.test(String(value).trim())

function cleanPath(path) {
  const clean = String(path).trim().replace(/\/{2,}/g, '/').replace(/\/\.(?=\/|$)/g, '')
  return clean.length > 1 ? clean.replace(/\/$/, '') : clean || '/'
}

/** The risk of mounting this path of the NAS, or null when it is an ordinary folder. */
function pathRisk(source) {
  const raw = String(source).trim()
  // Volume names and paths next to the Compose file are the app's own.
  if (!/^[/~$]/.test(raw) && !raw.split('/').includes('..')) return null
  const path = cleanPath(raw)
  if (DOCKER_SOCKET.test(path)) return { code: 'docker-socket', detail: '' }
  if (path.split('/').includes('..')) return { code: 'host-path', detail: path }
  if (DATA_PATH.test(path) || COMMON_DEVICE.test(path)) return null
  return { code: path.startsWith('/dev/') ? 'device' : 'host-path', detail: path }
}

/** The path before the first ":" that is not inside a ${NAME:-default}. */
function shortSource(entry) {
  const match = /^((?:\$\{[^}]*\}|[^:])+):/.exec(entry)
  return match ? match[1] : null
}

function mountSource(mount) {
  if (typeof mount === 'string') return shortSource(mount)
  return mount?.type === 'bind' || /^[/~$]/.test(mount?.source ?? '') ? mount.source ?? null : null
}

function deviceSource(device) {
  if (typeof device === 'object') return device?.source ?? ''
  return shortSource(String(device)) ?? String(device)
}

function serviceRisks(service) {
  const found = []
  const add = (code, detail = '') => found.push({ code, detail })
  const addPath = (source) => {
    const risk = pathRisk(source)
    if (risk) found.push(risk)
  }

  if (isOn(service.privileged)) add('privileged')
  if (isOn(service.use_api_socket)) add('docker-socket')
  for (const mount of list(service.volumes)) {
    const source = mountSource(mount)
    if (source !== null) addPath(source)
  }
  for (const capability of list(service.cap_add)) {
    const name = String(capability).toUpperCase().replace(/^CAP_/, '')
    if (!COMMON_CAPABILITIES.has(name)) add('capability', name)
  }
  if (service.network_mode === 'host') add('host-network')
  for (const key of ['pid', 'ipc', 'uts', 'userns_mode', 'cgroup']) {
    if (service[key] === 'host') add('host-namespace', key.replace('_mode', ''))
  }
  for (const option of list(service.security_opt)) {
    if (/unconfined|label[:=]disable/i.test(String(option))) add('unconfined', String(option))
  }
  for (const device of list(service.devices)) {
    const path = cleanPath(deviceSource(device))
    // "vendor.com/class=name" is a CDI device (GPUs), not a path.
    if (!COMMON_DEVICE.test(path) && !/^[\w.-]+\/[\w.-]+=/.test(path)) add('device', path)
  }
  for (const rule of list(service.device_cgroup_rules)) add('device', String(rule))
  return found
}

/** Every risk of a parsed Compose file, as { service, code, detail }. */
export function appRisks(compose) {
  const found = []
  for (const [service, definition] of Object.entries(compose?.services ?? {})) {
    if (definition && typeof definition === 'object') {
      for (const risk of serviceRisks(definition)) found.push({ service, ...risk })
    }
  }
  // A named volume, secret or config can point at any path of the NAS too.
  const shared = [
    ...values(compose?.volumes).map(volume => volume?.driver_opts?.device),
    ...[...values(compose?.secrets), ...values(compose?.configs)].map(entry => entry?.file),
  ]
  for (const source of shared) {
    const risk = source ? pathRisk(source) : null
    if (risk) found.push({ service: '', ...risk })
  }
  for (const [name, network] of Object.entries(compose?.networks ?? {})) {
    if (network?.name === 'host' || (name === 'host' && network?.external)) found.push({ service: '', code: 'host-network', detail: '' })
  }
  return found
}

/** The same risks for a person: one line per kind, worst first, as { code, text, details }. */
export function riskSummary(compose) {
  const risks = appRisks(compose)
  return Object.keys(RISK_TEXT).flatMap((code) => {
    const same = risks.filter(risk => risk.code === code)
    if (!same.length) return []
    return [{ code, text: RISK_TEXT[code], details: [...new Set(same.map(risk => risk.detail).filter(Boolean))] }]
  })
}
