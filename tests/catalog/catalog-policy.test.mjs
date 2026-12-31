// The rules behind the catalog's review gate and the install warnings (#38).
import assert from 'node:assert/strict'
import test from 'node:test'
import { appRisks, riskSummary } from '../../apps/shared/app-risks.mjs'
import { accessProblems, imageProblems, riskKey } from '../../scripts/lib/catalog-policy.mjs'

const keys = (service, rest = {}) => appRisks({ services: { app: service }, ...rest }).map(riskKey)
const DIGEST = `@sha256:${'a'.repeat(64)}`

test('an ordinary app has no risks', () => {
  assert.deepEqual(keys({
    image: 'a:1.0', privileged: false, network_mode: 'bridge', cap_add: ['CHOWN', 'CAP_NET_RAW'],
    security_opt: ['no-new-privileges:true'], devices: ['/dev/dri:/dev/dri', 'nvidia.com/gpu=all'],
    volumes: [
      'data:/data', './conf:/conf', '/DATA/AppData/$AppID:/config', '/media/usb:/usb', '/etc/localtime:/etc/localtime:ro', '/anonymous',
      { type: 'bind', source: '/DATA/Media', target: '/media' }, { type: 'volume', source: 'cache', target: '/cache' }, { type: 'tmpfs', target: '/tmp' },
    ],
  }), [])
  assert.deepEqual(appRisks(null), [])
})

test('finds each kind of extra access', () => {
  assert.deepEqual(keys({ privileged: true }), ['privileged'])
  assert.deepEqual(keys({ privileged: '${PRIV:-true}' }), ['privileged'])
  assert.deepEqual(keys({ cap_add: ['CAP_SYS_ADMIN', 'all'] }), ['capability:SYS_ADMIN', 'capability:ALL'])
  assert.deepEqual(keys({ network_mode: 'host', pid: 'host', userns_mode: 'host' }), ['host-network', 'host-namespace:pid', 'host-namespace:userns'])
  assert.deepEqual(keys({ security_opt: ['seccomp=unconfined', 'label:disable'] }), ['unconfined:seccomp=unconfined', 'unconfined:label:disable'])
  assert.deepEqual(keys({ devices: ['/dev/sda:/dev/sda', { source: '/dev/kvm', target: '/dev/kvm' }] }), ['device:/dev/sda', 'device:/dev/kvm'])
  assert.deepEqual(keys({ use_api_socket: true }), ['docker-socket'])
})

test('finds system folders however the path is written', () => {
  assert.deepEqual(keys({ volumes: [
    '/var/run/docker.sock:/var/run/docker.sock', '/run//docker.sock:/s:ro', '/:/host', '/etc/:/etc', '/DATA/../etc:/x', '/DATABASE:/x', '~/x:/x',
    '${ROOT:-/etc}:/x', '../../etc:/x', { type: 'bind', source: '/root', target: '/x' }, '/dev/sda:/disk',
  ] }), [
    'docker-socket', 'docker-socket', 'host-path:/', 'host-path:/etc', 'host-path:/DATA/../etc', 'host-path:/DATABASE', 'host-path:~/x',
    'host-path:${ROOT:-/etc}', 'host-path:../../etc', 'host-path:/root', 'device:/dev/sda',
  ])
  assert.deepEqual(keys({}, {
    volumes: { root: { driver_opts: { type: 'none', o: 'bind', device: '/' } }, plain: null },
    secrets: { s: { file: '/etc/shadow' } }, networks: { n: { name: 'host', external: true } },
  }), ['host-path:/', 'host-path:/etc/shadow', 'host-network'])
})

test('the dialogs get one line per kind, worst first', () => {
  assert.deepEqual(riskSummary({ services: { a: { cap_add: ['SYS_ADMIN'] }, b: { cap_add: ['SYS_ADMIN', 'NET_ADMIN'], privileged: true } } })
    .map(({ code, details }) => [code, details]), [['privileged', []], ['capability', ['SYS_ADMIN', 'NET_ADMIN']]])
})

test('the catalog check refuses unapproved access and stale approvals', () => {
  const app = { services: { web: { privileged: true } } }
  assert.match(accessProblems('App', app, {})[0], /web asks for privileged/)
  assert.deepEqual(accessProblems('App', app, { App: { access: ['privileged'], reason: 'why' } }), [])
  assert.match(accessProblems('App', app, { App: { access: ['privileged'], reason: '' } })[0], /without a reason/)
  assert.match(accessProblems('App', { services: {} }, { App: { access: ['privileged'], reason: 'why' } })[0], /not needed any more/)
})

test('the catalog check refuses images that can change', () => {
  const problems = image => imageProblems({ services: { app: { image } } }).length
  for (const image of ['a', 'a:latest', 'ghcr.io:443/a/b', 'a:main', 'a:lts-jdk17', 'a:stable']) assert.equal(problems(image), 1, image)
  for (const image of ['a:1.2', 'a:v1', 'a:latest' + DIGEST, 'a' + DIGEST, 'a:2024-01-01']) assert.equal(problems(image), 0, image)
})
