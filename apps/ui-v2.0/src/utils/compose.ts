/**
 * Lightweight, dependency-free hints read from Docker Compose YAML. The backend's dry run is the
 * authority on validity; these helpers only drive UI affordances (app name tracking, port preview).
 */

/** Top-level `name:` of the compose project, which app-management uses as the app id. */
export function composeAppName(yaml: string): string | undefined {
  const match = /^name\s*:\s*["']?([A-Za-z0-9][A-Za-z0-9_.-]*)["']?\s*(?:#.*)?$/m.exec(yaml)
  return match?.[1]
}

export function hasServicesSection(yaml: string): boolean {
  return /^services\s*:/m.test(yaml)
}

/** Host ports published by short (`"8080:80"`) or long (`published: 8080`) port syntax. */
export function publishedPorts(yaml: string): string[] {
  const ports = new Set<string>()
  for (const line of yaml.split(/\r?\n/)) {
    const long = /^\s*published\s*:\s*["']?(\d{1,5})["']?/.exec(line)
    if (long?.[1]) {
      ports.add(long[1])
      continue
    }
    // `- "127.0.0.1:8080:80/tcp"`, `- 8080:80`, `- "8443:443"`
    const short = /^\s*-\s*["']?(?:[\d.]+:|\[[^\]]+\]:)?(\d{1,5})(?:-\d{1,5})?:\d{1,5}(?:-\d{1,5})?(?:\/(?:tcp|udp))?["']?\s*(?:#.*)?$/.exec(line)
    if (short?.[1]) ports.add(short[1])
  }
  return [...ports].sort((left, right) => Number(left) - Number(right))
}
