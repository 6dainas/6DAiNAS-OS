/*
 * Test-only, read-only API fixtures for the production-gateway parity capture.
 *
 * This module is deliberately outside src/. Nothing in the shipped Vite graph
 * imports it; Playwright fulfils intercepted browser requests at capture time.
 */

export const FIXTURE_MODES = ['populated', 'long', 'warning', 'representative', 'failure']

const GIB = 1024 ** 3
const TIB = 1024 ** 4
const FIXED_NOW = '2026-08-13T07:45:00.000Z'

function json(body, status = 200) {
  return {
    status,
    contentType: 'application/json; charset=utf-8',
    body: JSON.stringify(body),
  }
}

function envelope(data, message = 'ok') {
  return { success: 200, message, data }
}

function appGrid({ long, warning }) {
  const names = [
    ['ollama', long ? 'Ollama Local Model Orchestration and Inference Service' : 'Ollama'],
    ['open-webui', long ? 'Open WebUI Knowledge Workspace for the Research Team' : 'Open WebUI'],
    ['immich', 'Immich Photos'],
    ['paperless', long ? 'Paperless-ngx Document Intelligence and Retention Workspace' : 'Paperless-ngx'],
    ['vaultwarden', 'Vaultwarden'],
    ['jellyfin', 'Jellyfin'],
    ['syncthing', 'Syncthing'],
    ['uptime-kuma', 'Uptime Kuma'],
  ]

  return names.map(([name, title], index) => ({
    app_type: 'v2app',
    author_type: index < 3 ? 'official' : 'community',
    hostname: '',
    index: '/',
    name,
    port: String([11434, 3000, 2283, 8010, 8088, 8096, 8384, 3001][index]),
    scheme: 'http',
    status: warning && index === 2 ? 'dead' : warning && index === 6 ? 'restarting' : index === 7 ? 'exited' : 'running',
    title: { en_us: title },
  }))
}

function catalog({ long }) {
  const records = [
    ['llama-lab', 'Llama Lab', 'AI', '6D Research'],
    ['private-rag', long ? 'Private Retrieval-Augmented Generation Knowledge Workspace' : 'Private RAG', 'AI', '6D Research'],
    ['whisper-studio', 'Whisper Studio', 'AI', 'Community'],
    ['vision-pipeline', 'Vision Pipeline', 'AI', 'Community'],
    ['document-intelligence', long ? 'Document Intelligence Classification and Retention Automation' : 'Document Intelligence', 'Productivity', '6D Research'],
    ['home-assistant', 'Home Assistant', 'Automation', 'Community'],
    ['jupyter-lab', 'JupyterLab', 'Developer', 'Project Jupyter'],
    ['vector-database', 'Vector Database', 'Database', 'Community'],
    ['media-indexer', 'Media Indexer', 'Media', 'Community'],
    ['backup-orchestrator', 'Backup Orchestrator', 'Backup', '6D Research'],
    ['code-assistant', 'Code Assistant', 'Developer', 'Community'],
    ['speech-translation', 'Speech Translation', 'AI', 'Community'],
  ]

  return Object.fromEntries(records.map(([id, title, category, developer], index) => [id, {
    store_app_id: id,
    title: { en_us: title },
    tagline: { en_us: long && index === 1
      ? 'Search private operational knowledge with locally hosted models and intentionally long representative catalog copy.'
      : `A local-first ${category.toLocaleLowerCase()} application for your NAS.` },
    description: { en_us: `Representative read-only catalog metadata for ${title}. No commercial state is implied.` },
    developer,
    author: developer,
    category,
    architectures: index % 4 === 0 ? ['amd64'] : ['amd64', 'arm64'],
  }]))
}

function events({ long, warning }) {
  const suffix = long
    ? ' The diagnostic message is intentionally verbose so wrapping, truncation, row height, and supporting-column stability can be evaluated without production data.'
    : ''
  return [
    {
      uuid: 'event-security-failed-login',
      source_id: 'gateway-auth',
      name: warning ? 'security:login-failed' : 'security:login-warning',
      properties: {
        'casaos-ui:title': warning ? 'Repeated sign-in failures require review' : 'Sign-in policy notification',
        'casaos-ui:message-1': `Authentication telemetry recorded a representative warning from the local gateway.${suffix}`,
      },
      timestamp: '2026-08-13T07:40:00.000Z',
    },
    {
      uuid: 'event-storage-capacity',
      source_id: 'storage-service',
      name: warning ? 'storage:capacity-warning' : 'storage:maintenance-info',
      properties: {
        'casaos-ui:title': warning ? 'Archive volume is nearing capacity' : 'Storage maintenance completed',
        'casaos-ui:message-1': `The representative storage event contains operational context.${suffix}`,
      },
      timestamp: '2026-08-13T07:32:00.000Z',
    },
    {
      uuid: 'event-peer-connect',
      source_id: 'file-peer-service',
      name: 'peer:connected',
      properties: {
        'casaos-ui:title': 'Editing workstation connected',
        'casaos-ui:message-1': `A known file peer refreshed its observed connection state.${suffix}`,
      },
      timestamp: '2026-08-13T07:24:00.000Z',
    },
    {
      uuid: 'event-samba-share',
      source_id: 'samba-service',
      name: warning ? 'share:access-warning' : 'share:configuration-info',
      properties: {
        'casaos-ui:title': 'SMB share configuration observed',
        'casaos-ui:message-1': `Read-only share metadata was refreshed; filesystem paths are excluded.${suffix}`,
      },
      timestamp: '2026-08-13T07:16:00.000Z',
    },
    {
      uuid: 'event-app-restart',
      source_id: 'app-management',
      name: warning ? 'container:unhealthy-warning' : 'container:update-info',
      properties: {
        'casaos-ui:title': warning ? 'Syncthing is restarting' : 'Application inventory refreshed',
        'casaos-ui:message-1': `The application service reported a representative lifecycle event.${suffix}`,
      },
      timestamp: '2026-08-13T07:08:00.000Z',
    },
    {
      uuid: 'event-backup',
      source_id: 'backup-service',
      name: 'backup:completed',
      properties: {
        'casaos-ui:title': 'Configuration backup completed',
        'casaos-ui:message-1': `The local configuration archive completed successfully.${suffix}`,
      },
      timestamp: '2026-08-13T07:00:00.000Z',
    },
  ]
}

function fileEntries({ long, warning }) {
  const names = [
    ['Projects', true, 0],
    ['Media', true, 0],
    [long ? 'Research and Product Strategy Documents 2026' : 'Documents', true, 0],
    ['Shared-Team-Workspace', true, 0],
    [long ? '2026-08-13-operational-readiness-and-capacity-review-final-approved.pdf' : 'Capacity Review.pdf', false, 18_800_000],
    ['Architecture Diagram.png', false, 4_200_000],
    ['Quarterly Metrics.xlsx', false, 930_000],
    ['model-manifest.json', false, 118_000],
    ['interview-recording.m4a', false, 128_000_000],
    ['release-bundle.tar.gz', false, warning ? 8_300_000_000 : 2_300_000_000],
    ['README.md', false, 24_000],
    ['training-sample.csv', false, 670_000_000],
  ]
  return names.map(([name, isDirectory, size], index) => ({
    name,
    path: `/DATA/${name}`,
    is_dir: isDirectory,
    size,
    modified: new Date(Date.parse(FIXED_NOW) - index * 3_600_000).toISOString(),
    shared: index === 3,
    share_id: index === 3 ? 42 : undefined,
  }))
}

function usageFor(apps, warning) {
  return apps.slice(0, 7).map((app, index) => {
    const cpuDelta = warning && index === 2 ? 920_000_000 : (index + 1) * 80_000_000
    return {
      title: app.name,
      previous: {
        name: `${app.name}-server`,
        cpu_stats: { cpu_usage: { total_usage: 1_000_000_000 }, system_cpu_usage: 10_000_000_000, online_cpus: 8 },
        memory_stats: { usage: 0, limit: 8 * GIB },
      },
      data: {
        id: `${app.name}-container`,
        name: `${app.name}-server`,
        cpu_stats: { cpu_usage: { total_usage: 1_000_000_000 + cpuDelta }, system_cpu_usage: 20_000_000_000, online_cpus: 8 },
        memory_stats: { usage: (warning && index === 2 ? 7.2 : 0.45 + index * 0.18) * GIB, limit: 8 * GIB },
      },
    }
  })
}

/**
 * Resolve a URL to a deterministic response. A null result is an unknown API
 * and must be blocked by the caller so the harness can never leak to live data.
 */
export function createFixtureResolver(mode = 'representative') {
  if (!FIXTURE_MODES.includes(mode)) {
    throw new Error(`Unknown fixture mode ${JSON.stringify(mode)}. Choose ${FIXTURE_MODES.join(', ')}.`)
  }

  const profile = {
    long: mode === 'long' || mode === 'representative',
    warning: mode === 'warning' || mode === 'representative',
  }
  const apps = appGrid(profile)
  const catalogRecords = catalog(profile)
  const storedEvents = events(profile)
  const entries = fileEntries(profile)

  return (input) => {
    const url = input instanceof URL ? input : new URL(input)
    const path = url.pathname

    if (mode === 'failure' && (path.startsWith('/v1/') || path.startsWith('/v2/'))) {
      return json({ success: 503, message: 'Parity harness forced failure state.', data: null }, 503)
    }

    if (path === '/v1/users/current') {
      return json(envelope({
        id: 1,
        username: 'parity.operator',
        nickname: profile.long ? 'Representative Operations Administrator' : 'Alex',
        role: 'admin',
      }))
    }

    if (path === '/v1/sys/utilization') {
      const storageTotal = 4 * TIB
      const storageUsed = profile.warning ? 3.56 * TIB : 1.48 * TIB
      return json(envelope({
        cpu: {
          percent: profile.warning ? [82, 77, 84, 80] : [37, 34, 41, 36],
          num: 8,
          temperature: profile.warning ? 79 : 52,
          model: 'Representative 8-Core Processor',
        },
        mem: {
          total: 64 * GIB,
          used: (profile.warning ? 54.4 : 22.7) * GIB,
          usedPercent: profile.warning ? 85 : 35,
        },
        net: [
          { name: 'enp3s0', state: 'up', time: 1_723_365_900, bytesSent: 918_500_000_000, bytesRecv: 1_822_600_000_000, packetsSent: 8_210_000, packetsRecv: 12_490_000, errin: 0, errout: 1, dropin: 2, dropout: 0 },
          { name: 'wlp4s0', state: 'down', time: 1_723_365_900, bytesSent: 32_000_000, bytesRecv: 48_000_000, packetsSent: 12_000, packetsRecv: 18_000, errin: 0, errout: 0, dropin: 0, dropout: 0 },
          { name: profile.long ? 'br-artificially-long-container-network-name' : 'br-apps', state: 'up', time: 1_723_365_900, bytesSent: 61_500_000_000, bytesRecv: 73_200_000_000, packetsSent: 610_000, packetsRecv: 730_000, errin: 0, errout: 0, dropin: 0, dropout: 1 },
        ],
        sys_disk: { size: storageTotal, used: storageUsed, avail: storageTotal - storageUsed, health: !profile.warning },
      }))
    }

    if (path === '/v1/disks/pools') return json(envelope([]))
    if (path === '/v1/disks/health') return json(envelope([]))

    if (path === '/v1/storage') {
      const systemUsed = profile.warning ? 0.87 * TIB : 0.61 * TIB
      const archiveUsed = profile.warning ? 1.85 * TIB : 0.9 * TIB
      const workspaceUsed = profile.warning ? 0.82 * TIB : 0.47 * TIB
      return json(envelope([
        {
          disk_name: 'System', size: 1 * TIB, path: '/dev/nvme0n1', type: 'nvme',
          children: [{ uuid: 'system-volume', mount_point: '/DATA/System', size: 1 * TIB, used: systemUsed, avail: 1 * TIB - systemUsed, type: 'ext4', drive_name: 'System' }],
        },
        {
          disk_name: profile.long ? 'Archive and Machine Learning Dataset Storage Pool' : 'Archive Pool', size: 2 * TIB, path: '/dev/sda', type: 'hdd',
          children: [{ uuid: 'archive-volume', mount_point: '/DATA/Archive', size: 2 * TIB, used: archiveUsed, avail: 2 * TIB - archiveUsed, type: 'btrfs', drive_name: 'Archive' }],
        },
        {
          disk_name: 'Fast Workspace', size: 1 * TIB, path: '/dev/nvme1n1', type: 'nvme',
          children: [{ uuid: 'workspace-volume', mount_point: '/DATA/Workspace', size: 1 * TIB, used: workspaceUsed, avail: 1 * TIB - workspaceUsed, type: 'ext4', drive_name: 'Workspace' }],
        },
      ]))
    }

    if (path === '/v2/app_management/web/appgrid') return json({ data: apps })
    if (path === '/v1/container/usage') return json(envelope(usageFor(apps, profile.warning)))
    if (path === '/v2/app_management/apps/upgradable') {
      return json({ data: [
        { store_app_id: 'open-webui', title: JSON.stringify({ en_us: apps[1].title.en_us }), version: '0.6.21', status: 'available' },
        { store_app_id: 'paperless', title: JSON.stringify({ en_us: apps[3].title.en_us }), version: '2.18.4', status: 'available' },
      ] })
    }
    if (path === '/v1/sys/version/current') return json('v2.0.0-rc.4')
    if (path === '/v1/sys/version') return json(envelope({ current_version: 'v2.0.0-rc.4', need_update: profile.warning }))
    if (path === '/v1/sys/hardware') return json(envelope({ arch: 'amd64', model: '6D Reference Appliance' }))
    if (path === '/v2/users/events') return json(storedEvents)
    if (path === '/v1/gateway/port') return json(envelope(80))
    if (path === '/v1/backup') {
      return json(envelope({
        settings: { enabled: true, keep: 7, destination: '' },
        disks: [{ path: '/mnt/backup', available: 812_000_000_000 }],
        backups: [
          { id: 'system/6dainas-os-backup-20260813_033412.tar.gz', name: '6dainas-os-backup-20260813_033412.tar.gz', created_at: 1_786_572_252, size: 2_411_724, uploaded: false, on_disk: false },
          { id: 'system/6dainas-os-backup-20260812_033108.tar.gz', name: '6dainas-os-backup-20260812_033108.tar.gz', created_at: 1_786_485_668, size: 2_398_110, uploaded: false, on_disk: false },
        ],
        running: '',
        last_backup: { result: 'ok', started_at: 1_786_572_250, finished_at: 1_786_572_252, last_success: 1_786_572_252, message: '' },
        last_restore: { result: '', started_at: 0, finished_at: 0, last_success: 0, message: '' },
      }))
    }
    if (path === '/v1/security/attack-map') {
      const observations = [
        {
          id: 'suricata-web-scan', observed_at: '2026-08-13T07:42:00.000Z', sensor: 'suricata', severity: 'high',
          category: 'Web application scan', action: 'observed', source_ip: 'src-a5c1189b2d34',
          source: { country_code: 'US', country: 'United States', region: 'Virginia', latitude: 37.5, longitude: -78.5, accuracy_radius_km: 110 },
          target: { service: 'http', port: 80, protocol: 'TCP' }, count: 12,
          evidence: 'Suricata signature: automated web application scan pattern.',
        },
        {
          id: 'fail2ban-ssh', observed_at: '2026-08-13T07:38:00.000Z', sensor: 'fail2ban', severity: 'medium',
          category: 'Authentication abuse', action: 'blocked', source_ip: 'src-b6d229ac3e45',
          source: { country_code: 'DE', country: 'Germany', region: 'Hesse', latitude: 50, longitude: 9, accuracy_radius_km: 110 },
          target: { service: 'sshd' }, count: 4,
          evidence: 'Fail2Ban jail sshd blocked a source after its local policy threshold.',
        },
        {
          id: 'suricata-protocol-alert', observed_at: '2026-08-13T07:31:00.000Z', sensor: 'suricata', severity: 'low',
          category: 'Protocol anomaly', action: 'observed', source_ip: 'src-c7e33abd4f56', source: {},
          target: { service: 'https', port: 443, protocol: 'TCP' }, count: 2,
          evidence: 'Suricata signature: unusual protocol transaction.',
        },
      ]
      const requestedSensor = url.searchParams.get('sensor') ?? 'all'
      const requestedSeverity = url.searchParams.get('severity') ?? 'all'
      const filtered = observations.filter((observation) =>
        (requestedSensor === 'all' || observation.sensor === requestedSensor)
        && (requestedSeverity === 'all' || observation.severity === requestedSeverity))
      const totalEvents = filtered.reduce((sum, observation) => sum + observation.count, 0)
      const geolocatedEvents = filtered.reduce((sum, observation) =>
        sum + (Number.isFinite(observation.source.latitude) && Number.isFinite(observation.source.longitude) ? observation.count : 0), 0)
      return json({ data: {
        generated_at: FIXED_NOW,
        window: url.searchParams.get('window') ?? '24h',
        privacy: { ip_mode: 'hashed', geo_precision: 'region', retention_hours: 168 },
        sensors: [
          { id: 'suricata', status: 'healthy', last_event_at: '2026-08-13T07:42:00.000Z', last_success_at: FIXED_NOW, message: 'Representative EVE alert collector is current.' },
          { id: 'fail2ban', status: 'healthy', last_event_at: '2026-08-13T07:38:00.000Z', last_success_at: FIXED_NOW, message: 'Representative ban-event collector is current.' },
          { id: 'geoip', status: 'healthy', last_success_at: FIXED_NOW, message: 'Representative local MMDB enrichment is available.' },
        ],
        summary: {
          total_events: totalEvents,
          geolocated_events: geolocatedEvents,
          unlocated_events: totalEvents - geolocatedEvents,
          unique_sources: new Set(filtered.map((observation) => observation.source_ip)).size,
        },
        observations: filtered,
      } })
    }

    if (path === '/v2/app_management/categories') {
      return json(envelope([
        { id: 1, name: 'AI', description: 'Local AI and inference', count: 18 },
        { id: 2, name: profile.long ? 'Productivity and Knowledge Management' : 'Productivity', description: 'Team workflows', count: 12 },
        { id: 3, name: 'Developer', description: 'Developer tools', count: 9 },
        { id: 4, name: 'Media', description: 'Media services', count: 14 },
        { id: 5, name: 'Automation', description: 'Home and workflow automation', count: 7 },
        { id: 6, name: 'Database', description: 'Data services', count: 6 },
      ]))
    }
    if (path === '/v2/app_management/apps') {
      const list = url.searchParams.get('recommend') === 'true'
        ? Object.fromEntries(Object.entries(catalogRecords).filter(([id]) => id === 'private-rag' || id === 'home-assistant'))
        : catalogRecords
      return json(envelope({ installed: ['llama-lab', 'jupyter-lab'], list }))
    }
    if (path === '/v2/app_management/appstore') {
      return json(envelope([{ id: 1, url: 'https://catalog.invalid/representative' }, { id: 2, url: 'https://catalog.invalid/community' }]))
    }

    if (path === '/v1/file/peers') {
      return json(envelope([
        { id: 'peer-1', display_name: profile.long ? 'Editorial Workstation with an Intentionally Long Device Name' : 'Editing Workstation', device_name: 'studio-mac', model: 'Mac Studio', ip: '10.0.0.41', os: 'macOS', browser: 'Desktop Client', online: true, Updated: FIXED_NOW },
        { id: 'peer-2', display_name: 'Field Laptop', device_name: 'field-laptop', model: 'ThinkPad', ip: '10.0.0.52', os: 'Linux', browser: 'Firefox', online: true, Updated: '2026-08-13T07:37:00.000Z' },
        { id: 'peer-3', display_name: 'Archive Node', device_name: 'archive-node', model: 'Mini PC', ip: '10.0.0.63', os: 'Linux', browser: 'Agent', online: false, Updated: '2026-08-12T19:10:00.000Z' },
        { id: 'peer-4', display_name: 'Tablet Review Station', device_name: 'review-tablet', model: 'Tablet', ip: '10.0.0.71', os: 'Android', browser: 'Chrome', online: false, Updated: '2026-08-11T09:30:00.000Z' },
      ]))
    }
    if (path === '/v1/samba/connections') {
      return json(envelope([
        { id: 1, username: 'archive-reader', host: '10.0.0.22', port: 445, mount_point: '/redacted', shares: ['Archive', 'Media'] },
        { id: 2, username: profile.long ? 'representative-backup-automation-account' : 'backup-agent', host: 'nas-backup.local', port: 445, mount_point: '/redacted', shares: [] },
      ]))
    }
    if (path === '/v1/samba/shares') {
      return json(envelope([
        { id: 41, path: '/DATA/Team', anonymous: false },
        { id: 42, path: '/DATA/Shared-Team-Workspace', anonymous: profile.warning },
        { id: 43, path: '/DATA/Archive/Deliverables', anonymous: false },
      ]))
    }
    if (path === '/v1/samba/shares/status') return json(envelope({ running: true }))

    if (path === '/v1/file-manager') {
      return json(envelope({ content: entries, total: entries.length }))
    }

    return null
  }
}
