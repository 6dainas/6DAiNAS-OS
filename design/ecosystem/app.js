{
const E = window.ECO;
const $ = s => document.querySelector(s);
const esc = v => String(v).replace(/[&<>"']/g, c => ({ '&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;' }[c]));
const clone = o => JSON.parse(JSON.stringify(o));
const IC = {
  dashboard:'<rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/>',
  files:'<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  apps:'<rect x="3" y="3" width="7" height="7" rx="2"/><rect x="14" y="3" width="7" height="7" rx="2"/><rect x="3" y="14" width="7" height="7" rx="2"/><rect x="14" y="14" width="7" height="7" rx="2"/>',
  analytics:'<path d="M4 20V11M10 20V5M16 20v-6M21 20H3"/>',
  alert:'<path d="M6 9a6 6 0 1 1 12 0c0 6 3 8 3 8H3s3-2 3-8"/><path d="M10 21a2 2 0 0 0 4 0"/>',
  security:'<path d="M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z"/><path d="M9 12l2 2 4-4"/>',
  shield:'<path d="M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z"/><circle cx="12" cy="10" r="2.5"/><path d="M8 17c1-2 2.4-3 4-3s3 1 4 3"/>',
  network:'<circle cx="12" cy="5" r="2"/><circle cx="5" cy="19" r="2"/><circle cx="19" cy="19" r="2"/><path d="M12 7v5M12 12l-6 5M12 12l6 5"/>',
  store:'<path d="M4 9l1.5-5h13L20 9M4 9v11h16V9M4 9h16M9 13h6"/>',
  marketplace:'<path d="M3 10h18l-2-6H5zM5 10v10h14V10M10 20v-5h4v5"/>',
  connect:'<circle cx="6" cy="12" r="3"/><circle cx="18" cy="6" r="3"/><circle cx="18" cy="18" r="3"/><path d="M9 11l6-4M9 13l6 4"/>',
  settings:'<circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M5 19l2-2M17 7l2-2"/>',
  users:'<circle cx="9" cy="8" r="3.5"/><path d="M2 20c1-4 4-6 7-6s6 2 7 6"/><path d="M16 4.5a3.5 3.5 0 0 1 0 7M18 14c2 .8 3.5 2.8 4 6"/>',
  invite:'<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3 7l9 6 9-6"/>',
  log:'<path d="M6 3h9l4 4v14H6z"/><path d="M9 11h7M9 15h7M9 7h3"/>',
  device:'<rect x="6" y="2" width="12" height="20" rx="2.5"/><path d="M11 18h2"/>',
  lock:'<rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>',
  sync:'<path d="M20 11a8 8 0 0 0-14-5L4 8M4 13a8 8 0 0 0 14 5l2-2"/><path d="M4 3v5h5M20 21v-5h-5"/>',
  backup:'<rect x="3" y="5" width="18" height="15" rx="2"/><circle cx="9" cy="11" r="2"/><path d="M21 16l-5-5-8 9"/>',
  more:'<circle cx="5" cy="12" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="19" cy="12" r="1.6"/>',
  search:'<circle cx="11" cy="11" r="7"/><path d="M20 20l-4-4"/>'
};
const ic = k => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${IC[k] || ''}</svg>`;
const SC = Object.fromEntries(E.screens.map(s => [s.id, s]));
const PL = Object.fromEntries(E.platforms.map(p => [p.id, p]));
const SZ = { desktop:[1060,700], tablet:[1080,790], phone:[392,800] };
const ROLE = { owner:'Owner', admin:'Admin', member:'Member', guest:'Guest' };
const RPILL = { owner:'vi', admin:'in', member:'ok', guest:'mu' };
const ADMIN_TABS = [['admin','Overview'],['users','Users'],['invites','Invitations'],['roles','Roles'],['audit','Audit log'],['sessions','Sessions']];
const NAV = [['Workspace',['dashboard','files','apps','analytics','alerts']],['6D AI',['security','network','store','marketplace','connect']],['This device',['sync','backup']],['System',['settings','admin']]];
const SHORT = { dashboard:'Home',files:'Files',apps:'Apps',analytics:'Stats',alerts:'Alerts',security:'Security',network:'Network',store:'Store',marketplace:'Market',connect:'Connect',sync:'Sync',backup:'Backup',settings:'Settings',admin:'Admin' };

let saved = {};
try { saved = JSON.parse(localStorage.getItem('eco-bench') || '{}') || {}; } catch (e) { saved = {}; }
if (saved.ver === 'v1') saved.ver = 'rel';
const RL = window.REL, RS = Object.fromEntries(RL.screens.map(s => [s.id, s]));
const U2 = window.UI2, US = Object.fromEntries(U2.screens.map(s => [s.id, s]));
const S = Object.assign({ ver:'rel', plat:'web', dev:'desktop', scr:'dashboard', rs:'home', us:'dashboard', flow:'invite', nav:'rel', hs:true }, saved, {
  users:clone(E.users), invites:clone(E.invites), audit:clone(E.audit), sessions:clone(E.sessions), perms:clone(E.perms),
  dirty:false, q:'', rf:'all', sf:'all', af:'all', itab:'pending', modal:null, drawer:null, toast:'', step:0, form:{}, req:true, v1tab:'users', v1err:''
});
let tt = 0;

/* ---------- helpers ---------- */
const devsFor = p => p === 'web' ? ['desktop','tablet','phone'] : PL[p].devices;
const avail = () => E.screens.filter(s => (!s.only || s.only.includes(S.plat)) && (!s.hidden || S.dev === 'phone'));
const cur = () => SC[S.scr];
function normalize() {
  if (!PL[S.plat]) S.plat = 'windows';
  if (S.ver === 'rel' || S.ver === 'u2') S.plat = 'web';
  if (!US[S.us]) S.us = 'dashboard';
  if (!RS[S.rs] || (RS[S.rs].only && RS[S.rs].only !== S.dev)) S.rs = 'home';
  if (!['v2','u2'].includes(S.nav)) S.nav = 'rel';
  if (!devsFor(S.plat).includes(S.dev)) S.dev = devsFor(S.plat)[0];
  if (!avail().some(s => s.id === S.scr)) S.scr = 'dashboard';
}
function hm() { const d = new Date(); return String(d.getHours()).padStart(2,'0') + ':' + String(d.getMinutes()).padStart(2,'0'); }
function log(action, detail) { S.audit.unshift([hm(), 'Admin', action, detail]); }
function toast(m) { S.toast = m; renderBench(); clearTimeout(tt); tt = setTimeout(() => { S.toast = ''; renderBench(); }, 2200); }
function seeded(n) { let s = n * 9301 + 49297; return () => (s = s * 16807 % 2147483647) / 2147483647; }
function spark(seed, col, h = 26) {
  const r = seeded(seed); let y = 50; const pts = [];
  for (let i = 0; i <= 40; i++) { y = Math.max(8, Math.min(92, y + (r() - .5) * 26)); pts.push(`${i * 2.5},${y.toFixed(1)}`); }
  return `<svg viewBox="0 0 100 100" preserveAspectRatio="none" style="width:100%;height:${h}px;display:block"><polyline points="${pts.join(' ')}" fill="none" stroke="${col}" stroke-width="3" vector-effect="non-scaling-stroke"/></svg>`;
}
function qr(seed) {
  const r = seeded(seed.split('').reduce((a, c) => a + c.charCodeAt(0), 7)); let h = '';
  const fin = (x, y, ox, oy) => { const dx = x - ox, dy = y - oy; if (dx < 0 || dy < 0 || dx > 6 || dy > 6) return null; return dx === 0 || dy === 0 || dx === 6 || dy === 6 || (dx > 1 && dx < 5 && dy > 1 && dy < 5); };
  for (let y = 0; y < 17; y++) for (let x = 0; x < 17; x++) {
    let f = fin(x, y, 0, 0); if (f === null) f = fin(x, y, 10, 0); if (f === null) f = fin(x, y, 0, 10);
    h += `<i class="${(f === null ? r() > .52 : f) ? 'k' : ''}"></i>`;
  }
  return `<div class="qr" role="img" aria-label="Sample QR code">${h}</div>`;
}
const gc = (d, t, p) => `grid-template-columns:repeat(${S.dev === 'phone' ? p : S.dev === 'tablet' ? t : d},minmax(0,1fr))`;
const card = (t, body, extra = '') => `<div class="c"><h5>${t}<span>${extra}</span></h5>${body}</div>`;
const kpi = (l, v, d, seed, col = '#2c9dff') => `<div class="c kpi"><div class="l">${l}</div><div class="v">${v}</div><div class="d">${d}</div>${spark(seed, col, 22)}</div>`;
const btn = (t, cls = '', attr = '') => `<button type="button" class="btn ${cls}" ${attr}>${t}</button>`;
const title = (t, sub, act = '') => `<div class="ttl"><div><h4>${t}</h4><p>${sub}</p></div><div class="row">${act}</div></div>`;
const meter = (p, col = '#2c9dff') => `<div class="meter"><i style="width:${Math.min(100, p)}%;background:${col}"></i></div>`;
const av = n => `<span class="av">${esc(n.split(' ').map(w => w[0]).join('').slice(0, 2).toUpperCase())}</span>`;
const isP = () => S.dev === 'phone';
const nativeP = () => S.plat !== 'web';
const bio = () => ({ windows:'Windows Hello', ios:'Face ID', android:'fingerprint', linux:'' })[S.plat] || '';

/* ---------- V2 shell ---------- */
function header() {
  const pend = S.invites.filter(i => i.s === 'pending').length;
  return `<div class="hd"><div class="logo"><i></i>6DAiNAS-OS</div><div class="search">${ic('search')}&nbsp; Search apps, files, settings or ask 6D AI…</div>
  <div class="hicons"><button class="ico" data-go="alerts" aria-label="Alerts">${ic('alert')}<b>${S.req ? 3 : 2}</b></button><button class="ico" data-go="invites" aria-label="Invitations">${ic('invite')}${pend ? `<b>${pend}</b>` : ''}</button><button class="av" data-go="settings" aria-label="Account">AD</button></div></div>`;
}
const navOn = id => S.scr === id || (id === 'admin' && cur().g === 'admin') || (id === 'settings' && S.scr === 'settings');
function side() {
  const ids = avail().map(s => s.id);
  return `<nav class="side" aria-label="Main">${NAV.map(([g, list]) => {
    const l = list.filter(i => ids.includes(i)); if (!l.length) return '';
    return `<div class="gl">${g}</div>` + l.map(i => `<button class="ni ${navOn(i) ? 'on' : ''}" data-go="${i}">${ic(SC[i].icon)}${esc(SC[i].t)}</button>`).join('');
  }).join('')}<div class="pool">Main storage pool<div style="font-size:16px;color:#fff;font-weight:700;margin:2px 0">78%</div>${meter(78)}<div style="margin-top:4px">5.56 of 7.14 TB</div></div></nav>`;
}
function rail() {
  const ids = avail().map(s => s.id);
  return `<nav class="rail" aria-label="Main">${NAV.flatMap(x => x[1]).filter(i => ids.includes(i)).map(i => `<button class="${navOn(i) ? 'on' : ''}" data-go="${i}">${ic(SC[i].icon)}${SHORT[i]}</button>`).join('')}</nav>`;
}
function tabbar() {
  const t = [['dashboard','Home'],['files','Files'],['apps','Apps'],['alerts','Alerts'],['more','More']];
  const inFour = t.slice(0, 4).some(x => x[0] === S.scr);
  return `<nav class="tabbar" aria-label="Tabs">${t.map(([i, l]) => `<button class="${S.scr === i || (i === 'more' && !inFour) ? 'on' : ''}" data-go="${i}">${ic(SC[i].icon)}${l}</button>`).join('')}</nav>`;
}
function copilot() {
  return `<aside class="cop"><h5 style="margin:0;font-size:13px">6D AI Copilot <span class="pill vi">Local</span></h5><div style="color:#c5d5ea">Hello Admin. Ollama is running on this NAS; nothing leaves the box.</div><div class="q">Ask about your system…</div>
  ${[['Explain this spike','CPU 78% at 06:45'],['Forecast storage','Full around 28 Jun'],['Who has access to Projects?','3 users, 1 pending invite'],['Review weak accounts','2 members without 2FA']].map(([a, b]) => `<div class="sugg">${a}<small>${b}</small></div>`).join('')}</aside>`;
}
function v2() {
  const s = cur(), d = S.dev;
  if (['login','pair','accept'].includes(s.id)) return `<div class="w ${d}">${R[s.id]()}${overlays()}</div>`;
  const main = `<div class="main">${s.g === 'admin' ? adminTabs() : ''}${R[s.id]()}</div>`;
  let h;
  if (d === 'phone') h = `<div class="hd"><div class="logo"><i></i>${esc(s.t)}</div><span class="sp"></span><button class="ico" data-go="alerts" aria-label="Alerts">${ic('alert')}<b>${S.req ? 3 : 2}</b></button><button class="av" data-go="settings" aria-label="Account">AD</button></div><div class="body">${main}</div>${tabbar()}`;
  else if (d === 'tablet') h = `${header()}<div class="body">${rail()}${main}</div>`;
  else h = `${header()}<div class="body">${side()}${main}${['dashboard','analytics'].includes(s.id) ? copilot() : ''}</div><div class="foot"><span><i></i>System online</span><span>6DAiNAS-OS v2.0 · ${esc(PL[S.plat].shell)}</span><span class="sp"></span><span>LAN 192.168.1.100</span></div>`;
  return `<div class="w ${d}">${h}${overlays()}</div>`;
}
function adminTabs() { return `<div class="tabs" style="overflow-x:auto">${ADMIN_TABS.map(([i, l]) => `<button class="${S.scr === i ? 'on' : ''}" data-go="${i}" style="flex:none">${l}</button>`).join('')}</div>`; }

/* ---------- V2 screens ---------- */
const APPS = [['Jellyfin','#7b4fd8','running'],['Immich','#e8743b','running'],['Home Assistant','#18a7e0','running'],['qBittorrent','#2f67ba','stopped'],['Portainer','#0f9ec9','running'],['Nextcloud','#0082c9','update']];
const appTile = ([n, c, st], extra = '') => `<div class="tile"><span class="appi" style="background:${c}">${n[0]}</span><b style="font-size:11px">${n}</b>${st ? `<span class="pill ${st === 'running' ? 'ok' : st === 'update' ? 'in' : 'mu'}">${st}</span>` : ''}${extra}</div>`;
const R = {
  dashboard: () => title('Good morning, Admin', 'Everything is running. 3 items need a look.', btn('Ask 6D AI','pri')) +
    `<div class="g" style="${gc(4,4,2)}">${kpi('CPU','18%','5% below 7-day avg',1)}${kpi('Memory','42%','13.4 of 32 GB',2,'#27dd8b')}${kpi('Storage pool','78%','5.56 of 7.14 TB',3,'#f2a52a')}${kpi('Network','9.6 MB/s','LAN in',4,'#a08cff')}</div>
    <div class="g" style="${gc(3,2,1)}">${card('Main storage pool', `<div style="font-size:22px;font-weight:700">5.56 TB</div><p style="margin:0 0 6px;color:#8fa7c3">of 7.14 TB · full around 28 Jun at 88 GB/day</p>${meter(78,'#f2a52a')}`, 'mergerfs')}
    ${card('System health', ['gateway','user-service','app-management','storage-service','core-api','message-bus'].map(n => `<div class="row" style="justify-content:space-between;padding:2px 0"><span>${n}</span><span class="pill ok">healthy</span></div>`).join('') + `<div class="row" style="justify-content:space-between;padding:2px 0"><span>suricata</span><span class="pill wa">rules 2 d old</span></div>`)}
    ${card('Favourite apps', `<div class="g" style="grid-template-columns:repeat(3,minmax(0,1fr));gap:6px">${APPS.slice(0, 6).map(a => appTile([a[0], a[1], ''])).join('')}</div>`, `<button class="btn" data-go="apps">All</button>`)}</div>
    ${card('AI insights', `<div class="row" style="justify-content:space-between"><span>Arjun asked to install Plex. Approve or deny in Alerts.</span>${btn('Review','', 'data-go="alerts"')}</div><div class="row" style="justify-content:space-between;margin-top:6px"><span>2 members have no two-factor sign-in.</span>${btn('Open users','', 'data-go="users"')}</div>`, 'from 6D AI Copilot')}`,
  files: () => {
    const rows = [['Photos','—','Today 08:12','Family · 4'],['Projects','—','Yesterday','Studio · 3'],['Media','—','Mon','Everyone'],['Backups','—','Sun','Admins'],['tax-2026.pdf','2.4 MB','30 Nov','Only me'],['holiday-goa.mp4','1.8 GB','28 Nov','Family · 4']];
    const tb = `<div class="tbar"><span class="pill mu">/DATA</span>›<span class="pill in">Users</span>›<b>admin</b><span class="sp"></span>${btn('New folder')}${btn('Share','','data-act="toast" data-arg="Share sheet: Samba share or link, choose users"')}${btn('Upload','pri','data-act="toast" data-arg="Chunked upload started (resumable)"')}</div>`;
    const list = isP() ? `<div class="list">${rows.map(r => `<div class="li"><span class="appi" style="background:${r[1] === '—' ? '#1d4a80' : '#24194d'};width:30px;height:30px">${r[1] === '—' ? ic('files') : '·'}</span><div class="sp">${r[0]}<small>${r[2]} · ${r[3]}</small></div></div>`).join('')}</div>`
      : `<div class="c"><table><thead><tr><th>Name</th><th>Size</th><th>Modified</th><th>Shared with</th></tr></thead><tbody>${rows.map(r => `<tr><td>${r[0]}</td><td>${r[1]}</td><td>${r[2]}</td><td><span class="pill ${r[3] === 'Only me' ? 'mu' : 'in'}">${r[3]}</span></td></tr>`).join('')}</tbody></table></div>`;
    return title('File Manager', 'Members see their home and folders shared with them.') + tb + list + card('Upload queue', `<div class="row" style="justify-content:space-between"><span>IMG_2041.HEIC</span><span>78%</span></div>${meter(78)}<div class="row" style="justify-content:space-between;margin-top:6px"><span>drone-footage.mov</span><span class="pill mu">paused on metered</span></div>`, '2 items');
  },
  apps: () => title('Apps', '6 installed · 1 update', btn('Open Store','pri','data-go="store"')) + `<div class="g" style="${gc(6,4,3)}">${APPS.map(a => appTile(a, `<div class="row">${btn('Open')}${isP() ? '' : btn('Logs')}</div>`)).join('')}</div>` +
    card('Logs · jellyfin', `<pre style="margin:0;font:10px ui-monospace,monospace;color:#8fa7c3;white-space:pre-wrap">[09:40:12] Transcode started h264 → hevc\n[09:40:13] Hardware acceleration: VAAPI\n[09:41:02] Client connected 192.168.1.44</pre>`, 'compose/jellyfin/logs'),
  analytics: () => title('Analytics', 'System performance and resource use', `<span class="pill mu">12–19 May</span>`) + `<div class="g" style="${gc(5,3,2)}">${kpi('CPU trend','18%','avg, 5% below',5)}${kpi('Memory','42%','avg',6,'#27dd8b')}${kpi('Storage growth','+1.24 TB','this week',7,'#f2a52a')}${kpi('Network','9.6 KB/s','avg in',8,'#a08cff')}${isP() ? '' : kpi('Containers','92%','healthy',9,'#a08cff')}</div>` +
    card('System performance over time', spark(11,'#2c9dff',90) + spark(12,'#27dd8b',40), 'CPU · Memory') + `<div class="g" style="${gc(2,2,1)}">${card('Container usage', APPS.slice(0,5).map((a, i) => `<div class="row" style="justify-content:space-between"><span>${a[0]}</span><span>${[1.62,1.24,.98,.76,.64][i]} GB</span></div>${meter([90,70,55,42,35][i],'#a08cff')}`).join(''))}${card('Uptime this week', `<div style="font-size:24px;font-weight:700;color:#27dd8b">99.98%</div><p style="color:#8fa7c3;margin:0">Downtime 8 m 32 s · 0 incidents</p>`)}</div>`,
  alerts: () => title('Alerts', 'System, security, updates and access requests', btn('Mark all read')) + `<div class="list">${S.req ? `<div class="li" style="border-color:#1d4a80;cursor:default">${av('Arjun Raman')}<div class="sp"><b>Arjun Raman asks to install Plex</b><small>Member · needs apps.manage · 4 min ago</small></div>${btn('Deny','dan','data-act="req" data-arg="0"')}${btn('Approve','pri','data-act="req" data-arg="1"')}</div>` : ''}
    ${[['er','Blocked 203.0.113.7','SSH brute force · fail2ban · 08:57','security'],['wa','Suricata rules are 2 days old','Run update in 6D AI Security','security'],['in','Nextcloud 29.0.4 available','Apps · 1 update','apps'],['ok','Meera K accepted your invitation','Member · 4 days ago','users']].map(([c, t, s, g]) => `<div class="li" data-go="${g}"><span class="pill ${c}" style="width:10px;height:10px;padding:0;border-radius:50%"></span><div class="sp">${t}<small>${s}</small></div></div>`).join('')}</div>`,
  security: () => title('6D AI Security', 'Suricata + fail2ban telemetry · last 7 days', `<span class="pill er">12 high</span><span class="pill wa">48 medium</span>`) +
    card('Attack map', `<svg viewBox="0 0 400 150" style="width:100%;height:${isP() ? 120 : 170}px;display:block">${(() => { const r = seeded(4); let o = ''; for (let i = 0; i < 260; i++) { const x = r() * 400, y = 20 + r() * 110; if (Math.sin(x / 40) + Math.cos(y / 30) > .2) o += `<circle cx="${x.toFixed(0)}" cy="${y.toFixed(0)}" r="1.2" fill="#18304f"/>`; } return o + [[60,50],[120,90],[300,40],[340,100],[210,120]].map(([x, y]) => `<path d="M${x} ${y} Q${(x + 250) / 2} 10 250 70" fill="none" stroke="#ff5d73" stroke-width="1" opacity=".8"/><circle cx="${x}" cy="${y}" r="3" fill="#ff5d73"/>`).join('') + '<circle cx="250" cy="70" r="5" fill="#2c9dff"/>'; })()}</svg>`, 'window 7d') +
    `<div class="c"><table><thead><tr><th>Source</th><th>Signature</th><th>Hits</th>${isP() ? '' : '<th></th>'}</tr></thead><tbody>${[['203.0.113.7','SSH brute force',412],['198.51.100.23','SMB scan',96],['192.0.2.55','HTTP path traversal',31]].map(r => `<tr><td>${r[0]}</td><td>${r[1]}</td><td>${r[2]}</td>${isP() ? '' : `<td>${btn('Block','dan','data-act="toast" data-arg="Blocked ' + r[0] + ' · audit written"')}</td>`}</tr>`).join('')}</tbody></table></div>`,
  network: () => title('6D AI Network', 'Interfaces, ZeroTier, Samba') + `<div class="g" style="${gc(3,2,1)}">${card('Interfaces', [['eth0','192.168.1.100','1 Gb/s'],['eth1','—','down'],['zt0','10.147.17.5','ZeroTier']].map(r => `<div class="row" style="justify-content:space-between"><span>${r[0]}</span><span>${r[1]}</span><span class="pill ${r[2] === 'down' ? 'mu' : 'ok'}">${r[2]}</span></div>`).join(''))}${card('Samba connections', '<div style="font-size:22px;font-weight:700">4</div><p style="margin:0;color:#8fa7c3">Priya (Windows), Arjun (iPad), TV, Admin</p>')}${card('Open ports', '<div class="row" style="justify-content:space-between"><span>80, 443</span><span class="pill ok">gateway</span></div><div class="row" style="justify-content:space-between"><span>8096</span><span class="pill wa">exposed: Jellyfin</span></div>')}</div>`,
  store: () => title('6D AI Store', 'Curated apps · installs run a dry run first') + `<div class="tabs">${['All','Media','AI','Backup','Home'].map((t, i) => `<button class="${i ? '' : 'on'}">${t}</button>`).join('')}</div><div class="g" style="${gc(4,4,2)}">${[['Plex','#e5a00d'],['Ollama WebUI','#111827'],['Syncthing','#0891b2'],['Paperless','#17541f'],['Vaultwarden','#175ddc'],['Frigate','#334155'],['Photoprism','#5b3fd0'],['Kavita','#4ac694']].map(a => appTile([a[0], a[1], ''], btn('Install', 'pri', `data-act="install" data-arg="${a[0]}"`))).join('')}</div>`,
  marketplace: () => title('6D AI Marketplace', 'App sources and local AI models') + `<div class="g" style="${gc(2,2,1)}">${card('App sources', ['6DAiNAS official · 142 apps','CasaOS community · 310 apps','BigBear · 180 apps'].map(t => `<div class="row" style="justify-content:space-between;padding:3px 0"><span>${t}</span><span class="pill ok">synced</span></div>`).join('') + btn('Add source'))}${card('Local AI models (Ollama)', ['llama3.2 3B · installed','qwen2.5 7B · available','nomic-embed · installed'].map(t => `<div class="row" style="justify-content:space-between;padding:3px 0"><span>${t}</span>${t.includes('available') ? btn('Pull') : '<span class="pill vi">ready</span>'}</div>`).join(''))}</div>`,
  connect: () => title('6D AI Connect', 'Reach this NAS from anywhere') + card('Peers', `<svg viewBox="0 0 400 170" style="width:100%;height:${isP() ? 140 : 190}px;display:block"><circle cx="200" cy="85" r="26" fill="#0f2c52" stroke="#2c9dff" stroke-width="2"/><text x="200" y="89" fill="#fff" font-size="11" text-anchor="middle">NAS</text>${[[60,40,'Pixel 8'],[340,40,'iPhone'],[60,135,'Laptop'],[340,135,'Office NAS']].map(([x, y, t]) => `<line x1="200" y1="85" x2="${x}" y2="${y}" stroke="#27dd8b" stroke-dasharray="4 4"/><circle cx="${x}" cy="${y}" r="16" fill="#08182e" stroke="#27dd8b"/><text x="${x}" y="${y + 30}" fill="#c5d5ea" font-size="10" text-anchor="middle">${t}</text>`).join('')}</svg>`, '4 online') + `<div class="g" style="${gc(2,2,1)}">${card('Remote access', '<div class="row" style="justify-content:space-between"><span>Relay</span><span class="pill ok">on</span></div><div class="row" style="justify-content:space-between"><span>Direct P2P when possible</span><span class="pill ok">on</span></div>')}${card('Pair a device', `<div class="row">${qr('pair')}<span style="flex:1">Scan with the 6DAiNAS app on a phone or tablet. Code rotates every 5 minutes.</span></div>`)}</div>`,
  settings: () => title('Settings', 'Profile, security, AI and updates') + `<div class="g" style="${gc(2,2,1)}">${card('Profile', '<div class="row">' + av('Admin') + '<div class="sp">Admin<br><span style="color:#8fa7c3">admin@home.lan · Owner</span></div>' + btn('Edit') + '</div>')}${card('Sign-in & security', `<div class="row" style="justify-content:space-between"><span>Password</span>${btn('Reset')}</div><div class="row" style="justify-content:space-between;margin-top:4px"><span>Two-factor (TOTP)</span><span class="pill ok">on</span></div>`)}${card('6D AI Copilot', '<div class="row" style="justify-content:space-between"><span>Model llama3.2 3B on CPU</span><span class="pill ok">ready</span></div>')}${card('Updates', '<div class="row" style="justify-content:space-between"><span>v2.0.0 · Stable channel</span><span class="pill ok">up to date</span></div>')}${card('Pair a device', `<div class="row">${qr('pair2')}<span style="flex:1">Desktop and mobile apps scan or type this code.</span>${btn('Pair','', 'data-go="' + (nativeP() ? 'pair' : 'connect') + '"')}</div>`)}${card('Administration', `<p style="margin:0 0 6px;color:#c5d5ea">${S.users.length} users · ${S.invites.filter(i => i.s === 'pending').length} pending invitations</p><div class="row">${btn('Admin console','pri','data-go="admin"')}${btn('Invite user','','data-act="newinv"')}</div>`)}</div>`,
  admin: () => {
    const act = S.users.filter(u => u.s === 'active').length, pend = S.invites.filter(i => i.s === 'pending').length;
    return title('Admin console', 'People, access and activity on Home-NAS', btn('Invite user','pri','data-act="newinv"')) +
      `<div class="g" style="${gc(4,4,2)}">${kpi('Users', S.users.length, act + ' active', 21)}${kpi('Pending invites', pend, 'oldest 6 d left', 22, '#f2a52a')}${kpi('Signed-in devices', S.sessions.length, 'across 5 users', 23, '#27dd8b')}${kpi('Storage allocated', '2.0 TB', '759 GB used', 24, '#a08cff')}</div>
      <div class="g" style="${gc(2,2,1)}">${card('Recent activity', S.audit.slice(0, 5).map(a => `<div class="row" style="justify-content:space-between;padding:2px 0"><span>${esc(a[1])} · ${esc(a[2])}</span><span style="color:#8fa7c3">${esc(a[0])}</span></div>`).join(''), `<button class="btn" data-go="audit">All</button>`)}
      ${card('Needs attention', `<div class="row" style="justify-content:space-between;padding:3px 0"><span>Karthik S suspended 21 days</span>${btn('Review','', 'data-go="users"')}</div><div class="row" style="justify-content:space-between;padding:3px 0"><span>2 members without 2FA</span>${btn('Remind','', 'data-act="toast" data-arg="Reminder sent to 2 members"')}</div><div class="row" style="justify-content:space-between;padding:3px 0"><span>SMTP not set: invites are links only</span>${btn('Set up')}</div><div class="row" style="justify-content:space-between;padding:3px 0"><span>Only 1 owner</span>${btn('Roles','', 'data-go="roles"')}</div>`)}</div>
      ${card('Storage per user', S.users.filter(u => u.q[1]).map(u => `<div class="row" style="justify-content:space-between"><span>${esc(u.n)}</span><span>${u.q[0]} of ${u.q[1]} GB</span></div>${meter(u.q[0] / u.q[1] * 100, '#a08cff')}`).join(''))}`;
  },
  users: () => {
    const q = S.q.toLowerCase();
    const list = S.users.filter(u => (S.rf === 'all' || u.r === S.rf) && (S.sf === 'all' || u.s === S.sf) && (u.n + ' ' + u.e).toLowerCase().includes(q));
    const tb = `<div class="tbar"><input id="w-q" data-in="q" placeholder="Search name or email" value="${esc(S.q)}" style="flex:1;min-width:120px" aria-label="Search users">
      <select data-chg="rf" aria-label="Role filter"><option value="all">All roles</option>${E.roles.map(r => `<option value="${r}" ${S.rf === r ? 'selected' : ''}>${ROLE[r]}</option>`).join('')}</select>
      <select data-chg="sf" aria-label="Status filter">${['all','active','suspended'].map(s => `<option value="${s}" ${S.sf === s ? 'selected' : ''}>${s === 'all' ? 'Any status' : s[0].toUpperCase() + s.slice(1)}</option>`).join('')}</select>${btn('Invite user','pri','data-act="newinv"')}</div>`;
    const roleSel = u => u.r === 'owner' ? `<span class="pill vi">Owner</span>` : `<select data-chg="role" data-id="${u.id}" aria-label="Role for ${esc(u.n)}">${['admin','member','guest'].map(r => `<option value="${r}" ${u.r === r ? 'selected' : ''}>${ROLE[r]}</option>`).join('')}</select>`;
    const st = u => `<span class="pill ${u.s === 'active' ? 'ok' : 'er'}">${u.s}</span>`;
    if (!list.length) return title('Users', `${S.users.length} people`) + tb + `<div class="c ctr" style="flex:0"><b>No users match</b><span style="color:#8fa7c3">Try another name, role or status.</span>${btn('Clear filters','', 'data-act="clearf"')}</div>`;
    const body = isP() ? `<div class="list">${list.map(u => `<div class="li" data-act="drawer" data-arg="${u.id}">${av(u.n)}<div class="sp">${esc(u.n)}<small>${esc(u.e)} · ${u.last}</small></div><span class="pill ${RPILL[u.r]}">${ROLE[u.r]}</span>${u.s === 'suspended' ? st(u) : ''}</div>`).join('')}</div>`
      : `<div class="c" style="padding:4px"><table><thead><tr><th>User</th><th>Role</th><th>Status</th><th>2FA</th><th>Last active</th>${S.dev === 'tablet' ? '' : '<th>Storage</th>'}<th></th></tr></thead><tbody>${list.map(u => `<tr class="cl" data-act="drawer" data-arg="${u.id}"><td><div class="who">${av(u.n)}<div>${esc(u.n)}<small>${esc(u.e)}</small></div></div></td><td>${roleSel(u)}</td><td>${st(u)}</td><td>${u.mfa ? '<span class="pill ok">on</span>' : '<span class="pill wa">off</span>'}</td><td>${u.last}</td>${S.dev === 'tablet' ? '' : `<td style="min-width:90px">${u.q[1] ? `${u.q[0]} / ${u.q[1]} GB${meter(u.q[0] / u.q[1] * 100, '#a08cff')}` : '<span style="color:#8fa7c3">no quota</span>'}</td>`}<td>${u.r === 'owner' ? '' : btn(u.s === 'active' ? 'Suspend' : 'Reactivate', u.s === 'active' ? 'dan' : '', `data-act="susp" data-arg="${u.id}"`)}</td></tr>`).join('')}</tbody></table></div>`;
    return title('Users', `${S.users.length} people · ${S.users.filter(u => u.s === 'active').length} active`) + tb + body;
  },
  invites: () => {
    const cnt = s => S.invites.filter(i => i.s === s).length;
    const list = S.invites.filter(i => i.s === S.itab);
    const acts = i => i.s === 'pending' ? btn('Link / QR','', `data-act="showlink" data-arg="${i.id}"`) + btn('Resend','', `data-act="resend" data-arg="${i.id}"`) + btn('Revoke','dan', `data-act="revoke" data-arg="${i.id}"`)
      : i.s === 'expired' ? btn('Resend','', `data-act="resend" data-arg="${i.id}"`) : i.s === 'accepted' ? btn('View user','', 'data-go="users"') : '';
    return title('Invitations', 'Invite by email, link or QR. Links expire and work once.', btn('New invitation','pri','data-act="newinv"')) +
      `<div class="tabs">${['pending','accepted','expired','revoked'].map(s => `<button class="${S.itab === s ? 'on' : ''}" data-act="itab" data-arg="${s}">${s[0].toUpperCase() + s.slice(1)} ${cnt(s)}</button>`).join('')}</div>` +
      (list.length ? `<div class="list">${list.map(i => `<div class="li" style="cursor:default;flex-wrap:wrap">${av(i.e)}<div class="sp" style="min-width:140px">${esc(i.e)} <span class="pill ${RPILL[i.r]}">${ROLE[i.r]}</span><small>${esc(i.scope)} · by ${esc(i.by)} · ${esc(i.exp)}</small></div><div class="row">${acts(i)}</div></div>`).join('')}</div>`
        : `<div class="c ctr" style="flex:0"><b>No ${S.itab} invitations</b>${S.itab === 'pending' ? btn('Invite someone','pri','data-act="newinv"') : ''}</div>`);
  },
  roles: () => title('Roles & permissions', 'Owner is locked. Click a level to change it.', S.dirty ? btn('Discard','', 'data-act="pdiscard"') + btn('Save changes','pri','data-act="psave"') : '<span class="pill ok">saved</span>') +
    `<div class="c" style="padding:4px;overflow-x:auto"><table class="mtx"><thead><tr><th>Area</th>${E.roles.map(r => `<th style="text-align:center">${ROLE[r]}</th>`).join('')}</tr></thead><tbody>${S.perms.map(([a, l], i) => `<tr><td>${a}</td>${l.map((v, j) => `<td><button class="lv l${v}" ${j === 0 ? 'disabled' : `data-act="perm" data-arg="${i},${j}"`}>${E.levels[v]}</button></td>`).join('')}</tr>`).join('')}</tbody></table></div>`,
  audit: () => {
    const kinds = ['all','auth','user','invite','role','session','security'];
    const list = S.audit.filter(a => S.af === 'all' || a[2].startsWith(S.af + '.'));
    return title('Audit log', 'Append-only. Kept 365 days.', `<select data-chg="af" aria-label="Action filter">${kinds.map(k => `<option value="${k}" ${S.af === k ? 'selected' : ''}>${k === 'all' ? 'All actions' : k}</option>`).join('')}</select>` + btn('Export CSV','', 'data-act="toast" data-arg="GET /v2/audit.csv started"')) +
      `<div class="c" style="padding:4px"><table><thead><tr><th>Time</th><th>Actor</th><th>Action</th>${isP() ? '' : '<th>Detail</th>'}</tr></thead><tbody>${list.map(a => `<tr><td style="white-space:nowrap">${esc(a[0])}</td><td>${esc(a[1])}</td><td><span class="pill ${a[2].startsWith('security') ? 'er' : a[2].startsWith('invite') ? 'in' : 'mu'}">${esc(a[2])}</span>${isP() ? `<div style="color:#8fa7c3">${esc(a[3])}</div>` : ''}</td>${isP() ? '' : `<td>${esc(a[3])}</td>`}</tr>`).join('') || '<tr><td colspan="4">No events for this filter.</td></tr>'}</tbody></table></div>`;
  },
  sessions: () => title('Devices & sessions', `${S.sessions.length} signed in`, btn('Sign out all others','dan','data-act="revall"')) +
    `<div class="list">${S.sessions.map((s, i) => `<div class="li" style="cursor:default">${av(s[0])}<div class="sp">${esc(s[1])}<small>${esc(s[0])} · ${esc(s[2])} · ${esc(s[3])}</small></div>${s[4] ? '<span class="pill ok">this device</span>' : btn('Revoke','dan', `data-act="revoke-s" data-arg="${i}"`)}</div>`).join('')}</div>`,
  sync: () => {
    const win = S.plat === 'windows';
    return title('Sync & drive', 'Runs in the background from the ' + (win ? 'system tray' : 'top-bar indicator'), btn('Add folder pair','pri')) +
      `<div class="c" style="padding:4px"><table><thead><tr><th>On this computer</th><th>On the NAS</th><th>Status</th></tr></thead><tbody>${[[win ? 'C:\\Users\\Admin\\Documents' : '~/Documents','/DATA/Users/admin/Documents','ok','Up to date'],[win ? 'D:\\Camera' : '~/Pictures','/DATA/Photos/Admin','in','Syncing 214 files'],[win ? 'C:\\Users\\Admin\\Desktop' : '~/Desktop','/DATA/Users/admin/Desktop','wa','1 conflict copy']].map(r => `<tr><td class="mono">${r[0]}</td><td class="mono">${r[1]}</td><td><span class="pill ${r[2]}">${r[3]}</span></td></tr>`).join('')}</tbody></table></div>
      <div class="g" style="${gc(3,2,1)}">${card('Network drive', `<div style="font-size:20px;font-weight:700">${win ? 'Z:' : '~/6DAiNAS'}</div><p style="margin:0;color:#8fa7c3">${win ? 'SMB on LAN, WebDAV via Connect' : 'gvfs SMB mount, WebDAV via Connect'}</p>`, 'mounted')}${card('Bandwidth', '<div class="row" style="justify-content:space-between"><span>Upload limit</span><span>20 MB/s</span></div><div class="row" style="justify-content:space-between"><span>Pause on metered</span><span class="pill ok">on</span></div>')}${card((win ? 'Tray' : 'Indicator') + ' menu', '<div>Open 6DAiNAS<br>Pause sync<br>Open Z: drive<br>Quit</div>')}</div>`;
  },
  backup: () => title('Photo backup', 'To /DATA/Users/priya/Camera') + `<div class="c ctr" style="flex:0"><svg viewBox="0 0 120 120" width="130" height="130"><circle cx="60" cy="60" r="50" fill="none" stroke="#14294a" stroke-width="10"/><circle cx="60" cy="60" r="50" fill="none" stroke="#27dd8b" stroke-width="10" stroke-dasharray="314" stroke-dashoffset="8" transform="rotate(-90 60 60)" stroke-linecap="round"/><text x="60" y="58" fill="#fff" font-size="15" font-weight="700" text-anchor="middle">Up to date</text><text x="60" y="76" fill="#8fa7c3" font-size="10" text-anchor="middle">12,480 photos</text></svg><span style="color:#8fa7c3">1,106 videos · last run 07:12 on Wi-Fi</span></div>` +
    card('Rules', [['Wi-Fi only',1],['Only while charging',0],['Include videos',1],['Keep HEIC originals',1]].map(([t, on]) => `<label class="chk" style="justify-content:space-between;padding:4px 0"><span>${t}</span><input type="checkbox" ${on ? 'checked' : ''}></label>`).join('')) + card('Albums', ['Camera · 11,920','WhatsApp Images · 1,402','Screenshots · 264'].map(t => `<div style="padding:2px 0">${t}</div>`).join('')),
  more: () => title('More', 'Everything else') + `<div class="g" style="grid-template-columns:repeat(3,minmax(0,1fr))">${['analytics','security','network','store','marketplace','connect','backup','settings','admin'].filter(i => avail().some(s => s.id === i)).map(i => `<button class="tile" data-go="${i}" style="border:1px solid #18304f">${ic(SC[i].icon).replace('<svg', '<svg width="22" height="22"')}<span>${SHORT[i]}</span></button>`).join('')}</div>`,
  login: () => `<div class="ctr"><div class="c" style="width:min(320px,100%);display:grid;gap:9px;text-align:left;padding:18px"><div class="logo" style="font-size:16px"><i></i>6DAiNAS-OS</div><h4 style="margin:4px 0 0;font-size:18px">Sign in to Home-NAS</h4><span class="pill in" style="justify-self:start">6dainas.local · 192.168.1.100</span>
    <label class="fld"><span>Username</span><input value="admin" autocomplete="off"></label><label class="fld"><span>Password</span><input type="password" value="sample-pass"></label>${btn('Sign in','pri','data-go="dashboard"')}
    ${nativeP() && bio() ? btn('Unlock with ' + bio(), '', 'data-go="dashboard"') : ''}${btn('I have an invitation','', 'data-go="accept"')}${nativeP() ? btn('Use another NAS','', 'data-go="pair"') : ''}</div></div>`,
  pair: () => `<div class="ctr"><div class="stepper"><i class="on"></i><i></i><i></i></div><h4 style="margin:0;font-size:20px">Find your NAS</h4><p style="margin:0;color:#8fa7c3">Searching this network for 6DAiNAS-OS…</p>
    <div class="list" style="width:min(340px,100%);text-align:left">${[['Home-NAS','192.168.1.100 · v2.0 · ready'],['Studio-NAS','10.0.0.12 · v2.0 · needs setup']].map(([n, d]) => `<div class="li" data-go="login"><span class="appi" style="background:#123a6b;width:30px;height:30px">${ic('device')}</span><div class="sp">${n}<small>${d}</small></div>›</div>`).join('')}</div>
    <div class="row" style="justify-content:center">${S.plat === 'android' || S.plat === 'ios' ? btn('Scan QR code','pri','data-act="toast" data-arg="Camera opens: scan Settings › Pair a device"') : ''}${btn('Enter address')}</div></div>`,
  accept: () => {
    const st = S.step;
    const head = `<div class="stepper">${[0,1,2].map(i => `<i class="${i <= st ? 'on' : ''}"></i>`).join('')}</div>`;
    const box = inner => `<div class="ctr">${head}<div class="c" style="width:min(360px,100%);display:grid;gap:9px;text-align:left;padding:16px">${inner}</div></div>`;
    if (st === 0) return box(`<div class="row">${av('Priya Raman')}<div class="sp"><b>Priya Raman invited you</b><br><span style="color:#8fa7c3">to Home-NAS · expires in 6 days</span></div></div>
      <div class="row" style="justify-content:space-between"><span>Role</span><span class="pill ok">Member</span></div><div class="row" style="justify-content:space-between"><span>Folders</span><span>Family Photos, Projects</span></div><div class="row" style="justify-content:space-between"><span>Apps</span><span>Jellyfin, Immich</span></div><div class="row" style="justify-content:space-between"><span>Storage</span><span>250 GB</span></div>${btn('Continue','pri','data-act="astep" data-arg="1"')}${btn('This is not me','', 'data-go="login"')}`);
    if (st === 1) return box(`<h4 style="margin:0;font-size:16px">Create your account</h4><label class="fld"><span>Name</span><input value="Ravi Kumar"></label><label class="fld"><span>Email (from invitation)</span><input value="ravi@studio.in" readonly></label><label class="fld"><span>Password</span><input type="password" value="sample-pass"></label><label class="chk"><input type="checkbox" checked> Turn on two-factor sign-in</label><div class="row">${btn('Back','', 'data-act="astep" data-arg="0"')}<span class="sp"></span>${btn('Create account','pri','data-act="astep" data-arg="2"')}</div>`);
    return box(`<h4 style="margin:0;font-size:18px;color:#27dd8b">You are in</h4><p style="margin:0;color:#c5d5ea">Your account is ready. Get the app on your phone to back up photos.</p><div class="row">${qr('app')}<span class="sp" style="color:#8fa7c3">Android, iPhone, iPad, Windows, Linux</span></div>${btn('Go to dashboard','pri','data-act="adone"')}`);
  }
};

/* ---------- overlays: modal, drawer, toast ---------- */
function overlays() {
  let o = '';
  const m = S.modal;
  if (m && m.k === 'inv') {
    const f = S.form;
    const ck = (name, list) => list.map(x => `<label class="chk"><input type="checkbox" name="${name}" value="${x}" ${(f[name] || []).includes(x) ? 'checked' : ''}>${x}</label>`).join('');
    o += `<div class="modal" role="dialog" aria-label="New invitation"><div class="box"><h4>Invite someone to Home-NAS</h4>
      <label class="fld"><span>Email</span><input id="f-email" type="email" value="${esc(f.email || '')}" placeholder="name@example.com"></label>
      <div class="row"><label class="fld" style="flex:1"><span>Role</span><select id="f-role">${['admin','member','guest'].map(r => `<option value="${r}" ${(f.role || 'member') === r ? 'selected' : ''}>${ROLE[r]}</option>`).join('')}</select></label>
      <label class="fld" style="flex:1"><span>Link expires</span><select id="f-exp">${['24 hours','7 days','30 days'].map(r => `<option ${(f.exp || '7 days') === r ? 'selected' : ''}>${r}</option>`).join('')}</select></label>
      <label class="fld" style="flex:1"><span>Storage quota</span><select id="f-quota">${['50 GB','250 GB','500 GB','1 TB','No limit'].map(r => `<option ${(f.quota || '250 GB') === r ? 'selected' : ''}>${r}</option>`).join('')}</select></label></div>
      <div class="fld"><span>Shared folders</span><div class="row">${ck('fold', ['Family Photos','Projects','Media','Backups'])}</div></div>
      <div class="fld"><span>Apps they can open</span><div class="row">${ck('apps', ['Jellyfin','Immich','Home Assistant','Nextcloud'])}</div></div>
      <label class="fld"><span>Personal note (optional)</span><textarea id="f-note" rows="2">${esc(f.note || '')}</textarea></label>
      ${m.err ? `<div style="color:#ff5d73">${esc(m.err)}</div>` : ''}
      <div class="row"><span class="sp" style="color:#8fa7c3">SMTP not set: you will get a link and QR</span>${btn('Cancel','', 'data-act="close"')}${btn('Create invitation','pri','data-act="createinv"')}</div></div></div>`;
  }
  if (m && m.k === 'link') {
    const i = S.invites.find(x => x.id === m.id); if (i) {
      const link = `https://6dainas.local/ui-v2/#/invite/${i.id}${i.tok || 'Xk29fQ'}`;
      o += `<div class="modal" role="dialog" aria-label="Invitation link"><div class="box"><h4>Invitation ready for ${esc(i.e)}</h4><p style="margin:0;color:#8fa7c3">${ROLE[i.r]} · ${esc(i.scope)} · ${esc(i.exp)}</p>
      <div class="row">${qr(i.id)}<div class="sp" style="display:grid;gap:6px"><input readonly value="${esc(link)}" aria-label="Invitation link">${btn('Copy link','pri', `data-act="copy" data-arg="${esc(link)}"`)}<span style="color:#8fa7c3">Works once. Apps open it as 6dainas://invite.</span></div></div>
      <div class="row"><span class="sp"></span>${btn('Preview as invitee','', 'data-act="preview"')}${btn('Done','', 'data-act="close"')}</div></div></div>`;
    }
  }
  if (S.drawer != null) {
    const u = S.users.find(x => x.id === S.drawer);
    if (u) o += `<aside class="drawer" aria-label="User details"><div class="row">${av(u.n)}<div class="sp"><b>${esc(u.n)}</b><br><span style="color:#8fa7c3">${esc(u.e)}</span></div><button class="btn" data-act="closed" aria-label="Close">Close</button></div>
      <div class="row" style="justify-content:space-between"><span>Role</span>${u.r === 'owner' ? '<span class="pill vi">Owner</span>' : `<select data-chg="role" data-id="${u.id}">${['admin','member','guest'].map(r => `<option value="${r}" ${u.r === r ? 'selected' : ''}>${ROLE[r]}</option>`).join('')}</select>`}</div>
      <div class="row" style="justify-content:space-between"><span>Status</span><span class="pill ${u.s === 'active' ? 'ok' : 'er'}">${u.s}</span></div>
      <div class="row" style="justify-content:space-between"><span>Two-factor</span><span class="pill ${u.mfa ? 'ok' : 'wa'}">${u.mfa ? 'on' : 'off'}</span></div>
      <div class="fld"><span>Shared folders</span>${['Family Photos','Projects','Media'].map((x, k) => `<label class="chk"><input type="checkbox" ${(u.id + k) % 2 || u.r === 'admin' || u.r === 'owner' ? 'checked' : ''}> ${x}</label>`).join('')}</div>
      <div class="fld"><span>Storage</span>${u.q[1] ? `${u.q[0]} of ${u.q[1]} GB${meter(u.q[0] / u.q[1] * 100, '#a08cff')}` : 'No quota'}</div>
      <div class="row" style="justify-content:space-between"><span>${u.dev} signed-in device${u.dev === 1 ? '' : 's'}</span>${btn('Sessions','', 'data-go="sessions"')}</div>
      ${u.r === 'owner' ? '<p style="color:#8fa7c3;margin:0">The only owner cannot be suspended or removed.</p>' : `<div class="row">${btn('Reset password','', `data-act="toast" data-arg="Reset link created for ${esc(u.n)}"`)}${btn(u.s === 'active' ? 'Suspend' : 'Reactivate', u.s === 'active' ? 'dan' : '', `data-act="susp" data-arg="${u.id}"`)}</div>
      ${S.confirm === u.id ? `<div class="c" style="border-color:#5a2030">Remove ${esc(u.n)}? Their files move to /DATA/Archive/${esc(u.n.split(' ')[0].toLowerCase())}.<div class="row" style="margin-top:6px">${btn('Cancel','', 'data-act="noconf"')}${btn('Remove user','dan', `data-act="del" data-arg="${u.id}"`)}</div></div>` : btn('Remove user…','dan', `data-act="askdel" data-arg="${u.id}"`)}`}</aside>`;
  }
  if (S.toast) o += `<div class="toast" role="status">${esc(S.toast)}</div>`;
  return o;
}

/* ---------- Release v0.6.0-beta.7: real screenshots with click areas ---------- */
const relDev = s => (s[S.dev] || (S.dev === 'desktop' && !s.only)) ? S.dev : (s.only || 'desktop');
const relImg = (s, d) => d === 'desktop' ? s.id : s[d];
function rel() {
  const s = RS[S.rs], d = relDev(s), [w, h] = RL.dims[d];
  const hs = (s.hs[d] || []).map(([x, y, ww, hh, to, l]) => `<button type="button" class="hs" data-rs="${to}" title="${esc(l)}" aria-label="${esc(l)}" style="left:${x / w * 100}%;top:${y / h * 100}%;width:${ww / w * 100}%;height:${hh / h * 100}%"><span>${esc(l)}</span></button>`).join('');
  return `<div class="shot ${S.hs ? 'show' : ''}"><div class="pic" style="aspect-ratio:${w}/${h}"><img src="release/${relImg(s, d)}.webp" alt="${esc(s.t)} in release ${RL.version}" width="${w}" height="${h}">${hs}</div></div>`;
}
/* ---------- UI 2.0 as built (apps/ui-v2.0): real screenshots with click areas ---------- */
const u2Dev = s => s.dev[S.dev] ? S.dev : Object.keys(s.dev)[0];
function u2() {
  const s = US[S.us], d = u2Dev(s), v = s.dev[d];
  const hs = v.hs.map(([x, y, ww, hh, to, l]) => `<button type="button" class="hs" data-us="${to}" title="${esc(l)}" aria-label="${esc(l)}" style="left:${x / v.w * 100}%;top:${y / v.h * 100}%;width:${ww / v.w * 100}%;height:${hh / v.h * 100}%"><span>${esc(l)}</span></button>`).join('');
  return `<div class="shot ${S.hs ? 'show' : ''}"><div class="pic" style="aspect-ratio:${v.w}/${v.h}"><img src="ui2/${v.img}.webp" alt="${esc(s.t)} in UI 2.0" width="${v.w}" height="${v.h}">${hs}</div></div>`;
}
/* ---------- frame + bench ---------- */
const sig = '<svg width="44" height="11" viewBox="0 0 44 11" aria-hidden="true"><rect x="0" y="7" width="3" height="4" fill="#f2f7ff"/><rect x="5" y="5" width="3" height="6" fill="#f2f7ff"/><rect x="10" y="2" width="3" height="9" fill="#f2f7ff"/><rect x="20" y="1" width="20" height="9" rx="2.5" fill="none" stroke="#f2f7ff"/><rect x="22" y="3" width="13" height="5" rx="1" fill="#f2f7ff"/></svg>';
function url() { return S.ver === 'u2' ? '6dainas.local/ui-v2/' + (US[S.us].route.startsWith('#') ? US[S.us].route.split(' ')[0] : '#/') : S.ver === 'rel' ? '6dainas.local/' + (RS[S.rs].route.startsWith('#') ? RS[S.rs].route.split(' ')[0] : '#/') : `6dainas.local/ui-v2/${SC[S.scr].r.startsWith('#') ? SC[S.scr].r : '#/'}`; }
const ed = () => S.ver === 'rel' ? relDev(RS[S.rs]) : S.ver === 'u2' ? u2Dev(US[S.us]) : S.dev;
function frame() {
  const D = ed(), [w, h] = SZ[D], inner = S.ver === 'rel' ? rel() : S.ver === 'u2' ? u2() : v2();
  if (D === 'desktop') {
    const top = S.plat === 'web' ? `<div class="chrome"><div class="dots"><i></i><i></i><i></i></div><div class="url">${esc(url())}</div></div>`
      : S.plat === 'windows' ? '<div class="chrome win"><span>6DAiNAS</span><div class="wc"><span>–</span><span>□</span><span>×</span></div></div>'
      : '<div class="chrome lin"><span>6DAiNAS</span><div class="wc"><i></i><i></i><i></i></div></div>';
    return `<div class="dev desktop" id="dev" style="width:${w}px;height:${h}px">${top}<div class="glass">${inner}</div></div>`;
  }
  const sb = `<div class="sbar"><span>9:41</span>${S.plat === 'ios' ? (D === 'phone' ? '<span class="isl"></span>' : '') : D === 'phone' ? '<span class="cam"></span>' : ''}<span>${sig}</span></div>`;
  return `<div class="dev ${D}" id="dev" style="width:${w}px;height:${h}px"><div class="glass">${sb}${S.plat === 'web' ? `<div class="chrome"><div class="url">${esc(url())}</div></div>` : ''}${inner}<div class="homebar"><i></i></div></div></div>`;
}
function fit() {
  const st = $('#stage'), dv = $('#dev'); if (!st || !dv) return;
  const [w, h] = SZ[ed()], sc = Math.min(1, (st.clientWidth - 36) / w);
  const ho = $('#holder'); ho.style.width = w * sc + 'px'; ho.style.height = h * sc + 'px';
  dv.style.transform = `scale(${sc})`;
}
function seg(el, items, curv, key) { el.innerHTML = items.map(([v, l, dis]) => `<button type="button" data-k="${key}" data-v="${v}" aria-pressed="${v === curv}" ${dis ? `disabled title="${dis}"` : ''}>${l}</button>`).join(''); }
const PNOTE = {
  'web-desktop':'Served by the gateway; no install. Push is in-page only; sync and drive mount need the desktop app.',
  'web-tablet':'Mobile browser: the rail layout kicks in from 700 to 1099 px. Suggest the native app with a smart banner.',
  'web-phone':'Mobile browser: tab bar layout. Background backup and push need the native app.',
  'windows-desktop':'Tauri 2 window on WebView2. Tray icon, Windows Hello unlock, toast notifications, Z: drive, MSI and winget.',
  'linux-desktop':'Tauri 2 on WebKitGTK. Top-bar indicator, libsecret, libnotify, gvfs SMB mount; AppImage, deb, rpm, Flatpak.',
  'android-phone':'Capacitor 6. Five-slot tab bar, fingerprint unlock, FCM push, share-sheet upload, WorkManager photo backup.',
  'android-tablet':'Capacitor 6 on large screens: icon rail, two-pane lists, keyboard and mouse support, same push and backup.',
  'ios-phone':'Capacitor 6 on WKWebView. Face ID, APNs push, BGProcessingTask backup, Files app provider, share extension.',
  'ios-tablet':'iPadOS: icon rail, Stage Manager friendly, pointer and keyboard shortcuts, drag files from Files.'
};
function spec() {
  if (S.ver === 'u2') {
    const s = US[S.us], d = u2Dev(s), links = [...new Set(Object.values(s.dev).flatMap(v => v.hs.map(x => x[4])))];
    const li = l => `<ul style="margin:0;padding-left:18px">${l.map(x => `<li>${esc(x)}</li>`).join('')}</ul>`;
    return `<h3>${esc(s.t)}</h3><p class="note">UI 2.0 as built · branch ui-v2.0 (${U2.commit}, PR #125) · ${esc(s.g)} · not in a release yet${d !== S.dev ? ` · no ${S.dev} capture, ${d} shown` : ''}</p>
      <dl><dt>Route</dt><dd><code>${s.route.startsWith('#') ? '/ui-v2/' : ''}${esc(s.route)}</code></dd><dt>On screen</dt><dd>${li(s.el)}</dd><dt>Actions</dt><dd>${li(s.act)}</dd>
      ${s.api.length ? `<dt>API calls</dt><dd><ul class="api">${s.api.map(([m, p]) => `<li><span class="m">${m}</span><code>${esc(p)}</code></li>`).join('')}</ul></dd>` : ''}
      <dt>Source</dt><dd><code>apps/ui-v2.0/src/${esc(s.src)}</code></dd>${s.note ? `<dt>Note</dt><dd>${esc(s.note)}</dd>` : ''}
      <dt>Captured on</dt><dd>${Object.keys(s.dev).join(', ')}</dd>
      <dt>In the proposed design</dt><dd class="chips">${SC[s.id] ? `<button class="chip" data-act="tov2" data-arg="${s.id}">See proposed ${esc(SC[s.id].t)}</button>` : 'Covered by the proposed shell'}</dd>
      <dt>Click areas lead to</dt><dd class="chips">${links.map(i => `<button class="chip" data-us="${i}">${esc(US[i].t)}</button>`).join('')}</dd></dl>`;
  }
  if (S.ver === 'rel') {
    const s = RS[S.rs], d = relDev(s), links = [...new Set(Object.values(s.hs).flat().map(x => x[4]))];
    const li = l => `<ul style="margin:0;padding-left:18px">${l.map(x => `<li>${esc(x)}</li>`).join('')}</ul>`;
    return `<h3>${esc(s.t)}</h3><p class="note">Released in ${RL.version} · ${esc(s.g)} · screenshot of the release build${d !== S.dev ? ` · no separate ${S.dev} layout, ${d} shown` : ''}</p>
      <dl><dt>Route</dt><dd><code>${esc(s.route)}</code></dd><dt>How to open</dt><dd>${esc(s.open)}</dd><dt>On screen</dt><dd>${li(s.el)}</dd><dt>Actions</dt><dd>${li(s.act)}</dd>
      ${s.api.length ? `<dt>API calls seen</dt><dd><ul class="api">${s.api.map(([m, p]) => `<li><span class="m">${m}</span><code>${esc(p)}</code><span class="tag t-live">Live</span></li>`).join('')}</ul></dd>` : ''}
      <dt>Source</dt><dd><code>apps/ui/src/${esc(s.src)}</code></dd>${s.note ? `<dt>Note</dt><dd>${esc(s.note)}</dd>` : ''}
      <dt>Click areas lead to</dt><dd class="chips">${links.map(i => `<button class="chip" data-rs="${i}">${esc(RS[i].t)}</button>`).join('')}</dd>
      <dt>In the proposed V2</dt><dd class="chips"><button class="chip" data-act="tov2" data-arg="${s.v2}">${esc(SC[s.v2].t)}</button></dd></dl>`;
  }
  const s = cur();
  return `<h3>${esc(s.t)}</h3><p class="note">${E.groups[s.g]} · ${s.role ? 'needs ' + ROLE[s.role] + ' role' : s.g === 'entry' ? 'public' : 'any signed-in user, scoped by role'}</p>
    <dl><dt>Route</dt><dd><code>${esc(s.r)}</code></dd><dt>In release v0.6.0-beta.7</dt><dd><code>${esc(s.v1)}</code></dd><dt>UI 2.0 as built</dt><dd class="chips">${US[s.id] ? `<button class="chip" data-act="tou2" data-arg="${s.id}">See ${esc(US[s.id].t)} as built</button>` : 'Not built yet'}</dd><dt>Purpose</dt><dd>${esc(s.p)}</dd>
    ${s.api.length ? `<dt>Data and actions</dt><dd><ul class="api">${s.api.map(([m, p, t]) => `<li><span class="m">${m}</span><code>${esc(p)}</code><span class="tag t-${t}">${t === 'live' ? 'Live' : t === 'new' ? 'New' : 'Native'}</span></li>`).join('')}</ul></dd>` : ''}
    ${s.st.length ? `<dt>States to design</dt><dd><ul style="margin:0;padding-left:18px">${s.st.map(x => `<li>${esc(x)}</li>`).join('')}</ul></dd>` : ''}
    <dt>Links to</dt><dd class="chips">${s.ln.filter(i => avail().some(a => a.id === i)).map(i => `<button class="chip" data-go="${i}">${esc(SC[i].t)}</button>`).join('')}</dd>
    <dt>On ${esc(PL[S.plat].name)} ${S.dev}</dt><dd>${PNOTE[S.plat + '-' + S.dev] || ''}</dd></dl>`;
}
function renderBench() {
  normalize();
  seg($('#c-ver'), [['rel','Released ' + RL.version],['u2','UI 2.0 as built'],['v2','Proposed design']], S.ver, 'ver');
  $('#c-hs').hidden = S.ver === 'v2'; $('#c-hs input').checked = S.hs;
  seg($('#c-plat'), E.platforms.map(p => [p.id, p.name, S.ver !== 'v2' && p.id !== 'web' ? 'Web only today; native apps are proposed' : '']), S.plat, 'plat');
  seg($('#c-dev'), devsFor(S.plat).map(d => [d, d[0].toUpperCase() + d.slice(1)]), S.dev, 'dev');
  const sel = $('#c-scr');
  if (S.ver === 'u2') sel.innerHTML = [...new Set(U2.screens.map(s => s.g))].map(g => `<optgroup label="${g}">${U2.screens.filter(s => s.g === g && s.dev[S.dev]).map(s => `<option value="${s.id}" ${s.id === S.us ? 'selected' : ''}>${esc(s.t)}</option>`).join('')}</optgroup>`).join('');
  else if (S.ver === 'rel') sel.innerHTML = [...new Set(RL.screens.map(s => s.g))].map(g => `<optgroup label="${g}">${RL.screens.filter(s => s.g === g && (!s.only || s.only === S.dev)).map(s => `<option value="${s.id}" ${s.id === S.rs ? 'selected' : ''}>${esc(s.t)}</option>`).join('')}</optgroup>`).join('');
  else sel.innerHTML = Object.keys(E.groups).map(g => { const l = avail().filter(s => s.g === g); return l.length ? `<optgroup label="${E.groups[g]}">${l.map(s => `<option value="${s.id}" ${s.id === S.scr ? 'selected' : ''}>${esc(s.t)}</option>`).join('')}</optgroup>` : ''; }).join('');
  $('#holder').innerHTML = frame();
  $('#spec').innerHTML = spec();
  fit();
  try { localStorage.setItem('eco-bench', JSON.stringify({ ver:S.ver, plat:S.plat, dev:S.dev, scr:S.scr, rs:S.rs, us:S.us, hs:S.hs, flow:S.flow, nav:S.nav })); } catch (e) {}
}
function go(id) {
  if (!SC[id]) return;
  if (!avail().some(s => s.id === id)) { toast(`${SC[id].t} is not part of the ${PL[S.plat].name} ${S.dev} build`); return; }
  S.scr = id; S.modal = null; S.drawer = null; S.confirm = null; if (id !== 'accept') S.step = S.step; renderBench();
}
function openOnBench(ver, id) {
  S.ver = ver; if (ver === 'u2') { S.us = id; S.plat = 'web'; if (!US[id].dev[S.dev]) S.dev = Object.keys(US[id].dev)[0]; } else if (ver === 'rel') { S.rs = id; S.plat = 'web'; if (RS[id].only) S.dev = RS[id].only; } else { S.scr = id; if (!avail().some(s => s.id === id)) S.plat = SC[id].only ? SC[id].only[0] : S.plat; }
  S.modal = null; S.drawer = null; renderBench(); $('#bench').scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
}

/* ---------- actions ---------- */
function readForm() {
  const box = $('#holder'); const q = s => box.querySelector(s);
  return { email: (q('#f-email') || {}).value || '', role: (q('#f-role') || {}).value, exp: (q('#f-exp') || {}).value, quota: (q('#f-quota') || {}).value, note: (q('#f-note') || {}).value || '',
    fold: [...box.querySelectorAll('input[name=fold]:checked')].map(x => x.value), apps: [...box.querySelectorAll('input[name=apps]:checked')].map(x => x.value) };
}
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
function inviteCheck(e) {
  if (!EMAIL.test(e)) return 'Enter a valid email address.';
  if (S.users.some(u => u.e.toLowerCase() === e.toLowerCase())) return 'That person already has an account.';
  if (S.invites.some(i => i.s === 'pending' && i.e.toLowerCase() === e.toLowerCase())) return 'There is already a pending invitation for this email.';
  return '';
}
function addInvite(e, r, exp, scope) {
  const id = 'inv_' + Math.random().toString(16).slice(2, 6);
  S.invites.unshift({ id, e, r, s:'pending', by:'Admin', exp: exp + ' left', scope: scope || 'No folders yet', tok: Math.random().toString(36).slice(2, 8) });
  log('invite.create', `${e} as ${ROLE[r]}`); return id;
}
const ACT = {
  toast: a => toast(a),
  newinv: () => { S.form = { role:'member', exp:'7 days', quota:'250 GB', fold:['Family Photos'], apps:['Jellyfin'] }; S.modal = { k:'inv' }; S.drawer = null; if (cur().g !== 'admin' && S.scr !== 'settings') S.scr = 'invites'; renderBench(); setTimeout(() => { const f = $('#f-email'); if (f) f.focus(); }, 0); },
  createinv: () => {
    const f = readForm(); S.form = f; const err = inviteCheck(f.email.trim());
    if (err) { S.modal = { k:'inv', err }; renderBench(); return; }
    const id = addInvite(f.email.trim(), f.role, f.exp, [f.fold.join(', '), f.apps.join(', ')].filter(Boolean).join(' · '));
    S.itab = 'pending'; S.modal = { k:'link', id }; if (S.scr !== 'invites') S.scr = 'invites'; renderBench();
  },
  showlink: a => { S.modal = { k:'link', id:a }; renderBench(); },
  copy: a => { try { navigator.clipboard.writeText(a).then(() => toast('Link copied'), () => toast('Copy blocked: select the link and copy it')); } catch (e) { toast('Copy blocked: select the link and copy it'); } },
  preview: () => { S.modal = null; S.step = 0; S.scr = 'accept'; renderBench(); },
  close: () => { S.modal = null; renderBench(); },
  resend: a => { const i = S.invites.find(x => x.id === a); if (!i) return; i.s = 'pending'; i.exp = '7 d left'; i.tok = Math.random().toString(36).slice(2, 8); log('invite.resend', i.e); S.itab = 'pending'; toast(`New link for ${i.e}; the old one stops working`); },
  revoke: a => { const i = S.invites.find(x => x.id === a); if (!i) return; i.s = 'revoked'; i.exp = 'revoked just now'; log('invite.revoke', i.e); toast(`Invitation for ${i.e} revoked`); },
  itab: a => { S.itab = a; renderBench(); },
  drawer: a => { S.drawer = +a; S.confirm = null; renderBench(); },
  closed: () => { S.drawer = null; renderBench(); },
  susp: a => { const u = S.users.find(x => x.id === +a); if (!u || u.r === 'owner') return; u.s = u.s === 'active' ? 'suspended' : 'active'; log(u.s === 'active' ? 'user.reactivate' : 'user.suspend', u.n); if (u.s === 'suspended') S.sessions = S.sessions.filter(s => s[0] !== u.n); toast(u.s === 'active' ? `${u.n} can sign in again` : `${u.n} suspended; their sessions were signed out`); },
  askdel: a => { S.confirm = +a; renderBench(); },
  noconf: () => { S.confirm = null; renderBench(); },
  del: a => { const u = S.users.find(x => x.id === +a); if (!u) return; S.users = S.users.filter(x => x !== u); S.sessions = S.sessions.filter(s => s[0] !== u.n); S.drawer = null; S.confirm = null; log('user.delete', u.n); toast(`${u.n} removed; files archived`); },
  clearf: () => { S.q = ''; S.rf = 'all'; S.sf = 'all'; renderBench(); },
  perm: a => { const [i, j] = a.split(',').map(Number); S.perms[i][1][j] = (S.perms[i][1][j] + 1) % 4; S.dirty = true; renderBench(); },
  psave: () => { S.dirty = false; log('role.update', 'permission matrix'); toast('Roles saved · PUT /v2/roles'); },
  pdiscard: () => { S.perms = clone(E.perms); S.dirty = false; renderBench(); },
  'revoke-s': a => { const s = S.sessions[+a]; if (!s) return; S.sessions.splice(+a, 1); log('session.revoke', `${s[0]} · ${s[1]}`); toast(`${s[1]} signed out within a second (message-bus)`); },
  revall: () => { const n = S.sessions.filter(s => !s[4]).length; S.sessions = S.sessions.filter(s => s[4]); log('session.revoke', `${n} sessions`); toast(`${n} sessions signed out`); },
  req: a => { S.req = false; log('user.approve', a === '1' ? 'Plex install for Arjun Raman approved' : 'Plex install for Arjun Raman denied'); toast(a === '1' ? 'Approved · install starts on Arjun\u2019s behalf' : 'Denied · Arjun is notified'); },
  install: a => toast(`${a}: dry run passed, compose up started`),
  astep: a => { S.step = +a; renderBench(); },
  adone: () => { S.step = 0; S.scr = 'dashboard'; renderBench(); },
  tov2: a => { S.ver = 'v2'; S.plat = 'web'; S.scr = a; renderBench(); },
  tou2: a => { S.ver = 'u2'; S.plat = 'web'; S.us = a; if (!US[a].dev[S.dev]) S.dev = Object.keys(US[a].dev)[0]; renderBench(); }
};

document.addEventListener('click', e => {
  const t = e.target.closest('[data-k],[data-go],[data-act],[data-rs],[data-us],[data-jump],[data-open],[data-flow],[data-nav]');
  if (!t || t.disabled) return;
  if (t.matches('tr,.li') && e.target.closest('select,input,textarea,button:not(.li)') && e.target.closest('select,input,textarea,button') !== t) return;
  if (t.dataset.k) { S[t.dataset.k] = t.dataset.v; S.modal = null; S.drawer = null; renderBench(); return; }
  if (t.dataset.go) return go(t.dataset.go);
  if (t.dataset.us) { if (t.closest('#ui2sec')) return openOnBench('u2', t.dataset.us); S.us = t.dataset.us; if (!US[S.us].dev[S.dev]) S.dev = Object.keys(US[S.us].dev)[0]; renderBench(); return; }
  if (t.dataset.rs) { if (t.closest('#release')) return openOnBench('rel', t.dataset.rs); S.rs = t.dataset.rs; renderBench(); return; }
  if (t.dataset.act && ACT[t.dataset.act]) return ACT[t.dataset.act](t.dataset.arg);
  if (t.dataset.jump) return openOnBench('v2', t.dataset.jump);
  if (t.dataset.open) { const [v, id] = t.dataset.open.split(':'); return openOnBench(v, id); }
  if (t.dataset.flow) { S.flow = t.dataset.flow; drawFlow(); return; }
  if (t.dataset.nav) { S.nav = t.dataset.nav; drawSitemap(); }
});
document.addEventListener('keydown', e => {
  if ((e.key === 'Enter' || e.key === ' ') && e.target.matches('g[data-open]')) { e.preventDefault(); const [v, id] = e.target.dataset.open.split(':'); openOnBench(v, id); }
  if (e.key === 'Escape' && (S.modal || S.drawer != null)) { S.modal = null; S.drawer = null; renderBench(); }
});
document.addEventListener('change', e => {
  const t = e.target;
  if (t.id === 'c-hsin') { S.hs = t.checked; renderBench(); return; }
  if (t.id === 'c-scr') { if (S.ver === 'u2') S.us = t.value; else if (S.ver === 'rel') S.rs = t.value; else S.scr = t.value; S.modal = null; S.drawer = null; renderBench(); return; }
  const k = t.dataset.chg; if (!k) return;
  if (k === 'role') { const u = S.users.find(x => x.id === +t.dataset.id); if (u) { const was = u.r; u.r = t.value; log('user.role', `${u.n} ${ROLE[was]} → ${ROLE[u.r]}`); toast(`${u.n} is now ${ROLE[u.r]}`); } return; }
  S[k] = t.value; renderBench();
});
document.addEventListener('input', e => {
  const t = e.target; if (t.dataset.in !== 'q') return;
  S.q = t.value; const p = t.selectionStart; renderBench();
  const n = document.getElementById('w-q'); if (n) { n.focus(); n.setSelectionRange(p, p); }
});

/* ---------- static diagrams ---------- */
function svgEl(w, h, label, inner, minw) { return `<svg viewBox="0 0 ${w} ${h}" role="img" aria-label="${esc(label)}" style="${minw ? `min-width:${minw}px` : ''}"><defs><marker id="ah" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0L10 5L0 10z" class="f-mute"/></marker><marker id="ahA" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0L10 5L0 10z" class="f-acc"/></marker></defs>${inner}</svg>`; }
const T = (x, y, s, cls = 't-ink', size = 12, anchor = 'start', w = 400) => `<text x="${x}" y="${y}" class="${cls}" font-size="${size}" font-weight="${w}" text-anchor="${anchor}">${esc(s)}</text>`;
function ecomap() {
  let o = '';
  const scr = (x, y, w, h) => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="4" class="f-p2"/><rect x="${x + 4}" y="${y + 4}" width="${Math.max(6, w * .18)}" height="${h - 8}" rx="2" class="f-acc" opacity=".35"/>${[0,1,2].map(i => `<rect x="${x + w * .26}" y="${y + 6 + i * (h - 12) / 3}" width="${w * .66}" height="${(h - 12) / 3 - 4}" rx="2" class="f-acc" opacity=".14"/>`).join('')}`;
  const line = (x1, y1, x2, y2, dash) => `<path d="M${x1} ${y1} L${x2} ${y2}" class="${dash ? 's-mute' : 's-acc'}" stroke-width="2" ${dash ? 'stroke-dasharray="6 5"' : ''} fill="none" marker-end="url(#ahA)"/>`;
  o += line(200, 86, 298, 186) + line(206, 252, 298, 252) + line(200, 410, 298, 330) + line(560, 82, 472, 186) + line(560, 290, 472, 280) + line(640, 432, 472, 340, 1) + line(690, 362, 668, 412, 1);
  o += `<rect x="300" y="138" width="170" height="232" rx="14" class="f-panel s-acc" stroke-width="2"/>` + T(385, 164, '6DAiNAS-OS', 't-ink', 15, 'middle', 700);
  ['gateway','user-service','app-management','storage-service','core-api + copilot','message-bus'].forEach((n, i) => { o += `<rect x="314" y="${178 + i * 26}" width="142" height="21" rx="5" class="${i ? 'f-p2' : 'f-acc'}"/>` + T(385, 193 + i * 26, n, i ? 't-ink' : 't-w', 11.5, 'middle', i ? 500 : 650); });
  [0,1,2,3].forEach(i => { o += `<circle cx="${352 + i * 22}" cy="${352}" r="4" class="f-ok"/>`; });
  o += `<rect x="40" y="30" width="160" height="104" rx="8" class="f-panel s-line" stroke-width="1.5"/><rect x="40" y="30" width="160" height="18" rx="8" class="f-p2"/>${[0,1,2].map(i => `<circle cx="${52 + i * 10}" cy="39" r="3" class="f-mute"/>`).join('')}${scr(48, 54, 144, 72)}` + T(120, 154, 'Web: V1 and V2', 't-ink', 13, 'middle', 600);
  o += `${`<rect x="32" y="196" width="174" height="110" rx="7" class="f-panel s-line" stroke-width="1.5"/>`}${scr(40, 204, 158, 94)}<path d="M18 306H220L208 320H30Z" class="f-p2 s-line"/>` + T(119, 342, 'Windows: Tauri 2', 't-ink', 13, 'middle', 600);
  o += `<rect x="40" y="370" width="160" height="94" rx="7" class="f-panel s-line" stroke-width="1.5"/>${scr(48, 378, 144, 78)}<rect x="113" y="464" width="14" height="12" class="f-p2"/><rect x="92" y="476" width="56" height="5" rx="2" class="f-p2"/>` + T(120, 500, 'Linux: Tauri 2', 't-ink', 13, 'middle', 600);
  const phone = (x, y) => `<rect x="${x}" y="${y}" width="46" height="92" rx="10" class="f-panel s-line" stroke-width="1.5"/>${scr(x + 4, y + 10, 38, 70)}`;
  const tab = (x, y) => `<rect x="${x}" y="${y}" width="124" height="88" rx="10" class="f-panel s-line" stroke-width="1.5"/>${scr(x + 8, y + 8, 108, 72)}`;
  o += phone(562, 34) + tab(620, 38) + T(651, 150, 'Android phone + tablet', 't-ink', 13, 'middle', 600);
  o += phone(562, 238) + tab(620, 242) + T(651, 354, 'iPhone + iPad', 't-ink', 13, 'middle', 600);
  o += `<path d="M600 462a22 22 0 0 1 8-40 30 30 0 0 1 56-8 24 24 0 0 1 36 22 18 18 0 0 1-4 26z" class="f-panel s-mute" stroke-width="1.5" stroke-dasharray="5 4"/>` + T(650, 492, '6D AI Connect relay', 't-ink', 13, 'middle', 600);
  o += `<path d="M300 404h34" class="s-acc" stroke-width="2"/>` + T(342, 408, 'On the home LAN: HTTPS + WebSocket', 't-mute lab2', 12) + `<path d="M300 428h34" class="s-mute" stroke-width="2" stroke-dasharray="6 5"/>` + T(342, 432, 'Away from home: through Connect', 't-mute lab2', 12);
  $('#ecomap').innerHTML = svgEl(760, 510, 'Seven client types connect to one 6DAiNAS-OS server: directly on the LAN, or through the 6D AI Connect relay when away', o);
}
function arch() {
  const W = 1200, X0 = 160, CW = 1010; let o = '';
  const lane = (y, h, t) => `<rect x="10" y="${y}" width="${W - 20}" height="${h}" rx="12" class="f-p2" opacity=".55"/>` + T(24, y + 22, t, 't-mute', 12.5, 'start', 600);
  const box = (x, y, w, h, t, sub, cls = '') => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="10" class="f-panel ${cls === 'new' ? 's-acc' : 's-line'}" stroke-width="1.5" ${cls === 'new' ? 'stroke-dasharray="6 4"' : ''}/>` + T(x + 12, y + 22, t, 't-ink', 13.5, 'start', 650) + sub.split('|').map((l, i) => T(x + 12, y + 40 + i * 15, l, 't-mute', 11.5)).join('');
  const ar = (d, lab, lx, ly, acc) => `<path d="${d}" fill="none" class="${acc ? 's-acc' : 's-mute'}" stroke-width="1.6" marker-end="url(#${acc ? 'ahA' : 'ah'})"/>` + (lab ? T(lx, ly, lab, 't-mute lab', 11.5) : '');
  o += lane(24, 116, 'Clients') + lane(152, 72, 'Shared core') + lane(240, 76, 'Edge') + lane(332, 128, 'Services') + lane(476, 120, 'Host');
  const cx = i => X0 + i * 205;
  [['Web V1','apps/ui · Vue 2|web only'],['Web V2','apps/ui-v2.0 · Vue 3|served at /ui-v2/'],['Desktop app','Tauri 2|Windows · Linux'],['Mobile app','Capacitor 6|Android · iOS, phone + tab'],['CLI','apps/cli · Go|scripts, headless']].forEach(([t, s], i) => o += box(cx(i), 40, 190, 84, t, s, i === 2 || i === 3 ? 'new' : ''));
  o += box(cx(1), 162, 600, 52, 'packages/client-core (new)', 'http · tokenStore · services · types · offline cache · native-bridge', 'new');
  o += box(X0, 252, CW, 52, 'gateway', 'routes /v1 and /v2 · reverse proxy · JWT check · serves / and /ui-v2/ · WebSocket upgrade');
  const sv = [['user-service','users, roles*, invites*,|sessions*, audit*'],['app-management','compose, app store,|categories, logs'],['storage-service','disks, merges,|samba shares'],['core-api','sys, file-manager,|copilot, security'],['message-bus','events, actions,|WebSocket fan-out']];
  sv.forEach(([t, s], i) => o += box(cx(i), 352, 190, 92, t, s));
  const hs = [['SQLite','user.db'],['Docker engine','compose stacks'],['/DATA disks','mergerfs, samba'],['Ollama','local LLM'],['Suricata','+ fail2ban'],['ZeroTier','6D AI Connect']];
  const hx = i => X0 + i * 170.4;
  hs.forEach(([t, s], i) => o += box(hx(i), 506, 158, 72, t, s, ''));
  o += ar(`M${cx(0) + 95} 124V252`, 'REST /v1', cx(0) + 101, 200) + ar(`M${cx(4) + 95} 124V252`, 'REST', cx(4) + 101, 200);
  [1,2,3].forEach(i => o += ar(`M${cx(i) + 95} 124V162`, '', 0, 0, 1));
  o += ar(`M${cx(2) + 95} 214V252`, 'HTTPS + WS', cx(2) + 101, 238, 1);
  sv.forEach((_, i) => o += ar(`M${cx(i) + 95} 304V352`, i === 0 ? 'proxy' : '', cx(i) + 101, 334));
  o += `<path d="M${cx(4) + 150} 352V304" fill="none" class="s-acc" stroke-width="1.6" stroke-dasharray="5 4" marker-end="url(#ahA)"/>` + T(cx(4) + 156, 334, 'events out', 't-mute lab', 11.5);
  const dn = (sx, tx, lab) => ar(`M${sx} 444V476H${tx}V506`, lab, tx + 6, 498);
  o += dn(cx(0) + 95, hx(0) + 79, '') + dn(cx(1) + 95, hx(1) + 79, '') + dn(cx(2) + 95, hx(2) + 79, '') + dn(cx(3) + 70, hx(3) + 79, 'chat') + dn(cx(3) + 95, hx(4) + 79, 'eve.json') + dn(cx(3) + 120, hx(5) + 79, 'peers');
  o += T(X0, 618, 'Dashed boxes are new in this design. * marks tables and routes added to user-service.', 't-mute', 12);
  $('#arch').innerHTML = svgEl(W, 630, 'Clients share a TypeScript core, call the gateway, which proxies to five Go services backed by SQLite, Docker, disks, Ollama, Suricata and ZeroTier', o, 760);
}
function drawFlow() {
  const F = E.flows[S.flow], CWd = 160, RH = 96, NW = 134, NH = 50, PX = 16, PY = 18;
  seg($('#c-flow'), Object.entries(E.flows).map(([k, f]) => [k, f.t]), S.flow, 'x');
  $('#c-flow').querySelectorAll('button').forEach(b => { b.removeAttribute('data-k'); b.dataset.flow = b.dataset.v; });
  const N = Object.fromEntries(F.n.map(([id, lane, step, k, t]) => [id, { lane, step, k, t, x: PX + step * CWd, y: PY + lane * RH }]));
  const ms = Math.max(...F.n.map(n => n[2])), ml = Math.max(...F.n.map(n => n[1]));
  const W = PX * 2 + ms * CWd + NW, H = PY * 2 + ml * RH + NH + 30;
  let o = '';
  F.e.forEach(([a, b, lab, off = 0]) => {
    const A = N[a], B = N[b]; const acx = A.x + NW / 2, bcx = B.x + NW / 2, acy = A.y + NH / 2, bcy = B.y + NH / 2;
    let d, lx, ly, an = 'middle';
    if (A.lane === B.lane && B.step > A.step) { d = `M${A.x + NW} ${acy}H${B.x}`; lx = (A.x + NW + B.x) / 2; ly = acy - 7; }
    else if (A.step === B.step) { const x = acx + off; d = B.lane > A.lane ? `M${x} ${A.y + NH}V${B.y}` : `M${x} ${A.y}V${B.y + NH}`; lx = x + 6; ly = (acy + bcy) / 2 + 4; an = 'start'; }
    else if (B.step > A.step) { const mx = A.x + NW + (CWd - NW) / 2; d = `M${A.x + NW} ${acy}H${mx}V${bcy}H${B.x}`; lx = mx + 5; ly = (acy + bcy) / 2 + 4; an = 'start'; }
    else { const sx = A.x + 18, gy = Math.max(A.y, B.y) + NH + (RH - NH) / 2; d = `M${sx} ${A.y + NH}V${gy}H${bcx}V${B.y + NH}`; lx = (sx + bcx) / 2; ly = gy - 5; }
    o += `<path d="${d}" fill="none" class="s-mute" stroke-width="1.6" marker-end="url(#ah)"/>` + (lab ? T(lx, ly, lab, 't-mute lab', 11.5, an, 600) : '');
  });
  Object.values(N).forEach(n => {
    const { x, y } = n;
    o += n.k === 'd' ? `<path d="M${x + 14} ${y}H${x + NW - 14}L${x + NW} ${y + NH / 2}L${x + NW - 14} ${y + NH}H${x + 14}L${x} ${y + NH / 2}Z" class="f-warns s-warn" stroke-width="1.5"/>`
      : `<rect x="${x}" y="${y}" width="${NW}" height="${NH}" rx="${n.k === 'p' ? 9 : NH / 2}" class="${n.k === 's' ? 'f-accs s-acc' : n.k === 'e' ? 'f-oks s-ok' : 'f-p2 s-line'}" stroke-width="1.5"/>`;
    const ls = n.t.split('|'); ls.forEach((l, i) => o += T(x + NW / 2, y + NH / 2 + 4 + (i - (ls.length - 1) / 2) * 14, l, 't-ink', 12, 'middle', i ? 400 : 600));
  });
  $('#flowfig').innerHTML = svgEl(W, H, F.t + ' flowchart', o, Math.min(W, 900));
  $('#flowsteps').innerHTML = F.s.map(s => `<li>${esc(s)}</li>`).join('');
}
function drawSitemap() {
  seg($('#c-nav'), [['rel','Released ' + RL.version],['u2','UI 2.0 as built'],['v2','Proposed design + native']], S.nav, 'x');
  $('#c-nav').querySelectorAll('button').forEach(b => { b.removeAttribute('data-k'); b.dataset.nav = b.dataset.v; });
  let groups, entry, shell;
  if (S.nav === 'v2') {
    const gl = ['core','ai','system','admin','native'];
    groups = gl.map(g => ({ t: E.groups[g], leaves: E.screens.filter(s => s.g === g && !s.hidden).map(s => ({ t: s.t, sub: s.r + (s.only ? '  (' + s.only.map(p => PL[p].name.split(' ')[0]).join(', ') + ')' : ''), open: 'v2:' + s.id })) }));
    entry = [['Find your NAS','v2:pair'],['Sign in','v2:login'],['Accept invitation','v2:accept']]; shell = ['App shell','sidebar · rail · tab bar'];
  } else if (S.nav === 'u2') {
    const L = (id, sub) => ({ t: US[id].t, sub: sub || '/ui-v2/' + US[id].route, open: 'u2:' + id });
    groups = [{ t:'Main', leaves:['dashboard','files','storage','apps','analytics','alerts','system'].map(i => L(i)) },
      { t:'6D AI', leaves:['security','network','store','marketplace','connect'].map(i => L(i)) },
      { t:'Header & shell', leaves:[L('settings','gear in header and status bar'),L('account','avatar menu'),L('copilot','right column · header button on phone'),L('nav','More in the phone tab bar'),{ t:'Notifications, theme, activity', sub:'disabled (planned)' }] },
      { t:'Tabs & dialogs', leaves:[L('storage-drives','Storage › Drives'),L('storage-create','Storage › Create Storage'),L('system-logs','Terminal & Logs › Logs'),L('apps-install','Apps › + Add App'),L('apps-confirm','Apps › Restart / Stop'),L('apps-logs','Apps › Logs'),L('store-detail','Store › Review Install'),L('alerts-dismiss','Alerts › dismiss'),L('files-newfolder','Files › New Folder'),L('profile','Account › Edit profile')] }];
    entry = [['First-run setup','u2:welcome'],['Sign in','u2:login']]; shell = ['App shell','header · sidebar · Copilot · status bar'];
  } else {
    const L = (id, sub) => ({ t: RS[id].t, sub: sub || RS[id].route, open: 'rel:' + id });
    groups = [{ t:'Top bar', leaves:[L('account','popover'),L('dashsettings','popover (sliders icon)'),L('wallpaper','from Settings popover'),L('terminal','modal'),L('logs','modal tab'),L('settings')] },
      { t:'Widgets', leaves:[L('sysstatus','expand arrow'),L('storage','storage gear'),L('storage-drive','Drive tab'),L('widgets','Widget settings row'),L('menu','phone ☰ drawer')] },
      { t:'App grid', leaves:[L('appstore','App Store card'),L('files','Files card'),L('cardmenu','⋮ on an app card'),L('addmenu','+ button'),L('extlink','+ › Add external link'),{ t:'Installed apps', sub:'open in a new tab' }] }];
    entry = [['Welcome (first run)','rel:welcome'],['Login','rel:login']]; shell = ['Dashboard','#/ · views/Home.vue'];
  }
  const RH = 30, GG = 16, X = [20, 250, 480, 720], NWs = [170, 170, 170, 200];
  let y = 20; const leafPos = [];
  groups.forEach(g => { g.ys = []; g.leaves.forEach(l => { l.y = y; g.ys.push(y); y += RH; leafPos.push(l); }); g.y = (g.ys[0] + g.ys[g.ys.length - 1]) / 2; y += GG; });
  const H = y + 10, midY = (groups[0].y + groups[groups.length - 1].y) / 2;
  let o = '';
  const node = (x, yy, w, t, open, cls = 'f-p2 s-line', bold = 500) => `<g ${open ? `class="nl" data-open="${open}" tabindex="0" role="link" aria-label="Open ${esc(t)}"` : ''}><rect x="${x}" y="${yy - 11}" width="${w}" height="22" rx="6" class="${cls}" stroke-width="1.3"/>${T(x + 10, yy + 4, t, 't-ink', 12, 'start', bold)}</g>`;
  const curve = (x1, y1, x2, y2) => `<path d="M${x1} ${y1}C${(x1 + x2) / 2} ${y1} ${(x1 + x2) / 2} ${y2} ${x2} ${y2}" fill="none" class="s-mute" stroke-width="1.2" opacity=".7"/>`;
  entry.forEach(([t, op], i) => { const ey = midY + (i - (entry.length - 1) / 2) * 44; o += curve(X[0] + NWs[0], ey, X[1], midY) + node(X[0], ey, NWs[0], t, op, 'f-accs s-acc', 600); });
  o += node(X[1], midY, NWs[1], shell[0], '', 'f-acc s-acc', 700).replace('t-ink', 't-w') + T(X[1] + 10, midY + 26, shell[1], 't-mute', 11);
  groups.forEach(g => { o += curve(X[1] + NWs[1], midY, X[2], g.y) + node(X[2], g.y, NWs[2], g.t, '', 'f-panel s-acc', 650); g.leaves.forEach(l => { o += curve(X[2] + NWs[2], g.y, X[3], l.y) + node(X[3], l.y, NWs[3], l.t, l.open, l.open ? 'f-p2 s-line' : 'f-panel s-line') + T(X[3] + NWs[3] + 10, l.y + 4, l.sub, 't-mute', 11); }); });
  $('#sitemap').innerHTML = svgEl(1160, H, (S.nav === 'v2' ? 'Proposed design' : S.nav === 'u2' ? 'UI 2.0 as built' : 'Release ' + RL.version) + ' navigation map', o, 900);
}
function invstate() {
  let o = '';
  const st = (x, y, t, cls) => `<rect x="${x}" y="${y}" width="140" height="44" rx="22" class="${cls}" stroke-width="1.5"/>` + T(x + 70, y + 27, t, 't-ink', 13, 'middle', 650);
  o += `<circle cx="18" cy="112" r="7" class="f-acc"/><path d="M25 112H58" class="s-mute" stroke-width="1.6" fill="none" marker-end="url(#ah)"/>`;
  o += st(60, 90, 'Pending', 'f-accs s-acc') + st(450, 14, 'Accepted', 'f-oks s-ok') + st(450, 90, 'Expired', 'f-warns s-warn') + st(60, 176, 'Revoked', 'f-p2 s-line');
  const e = (d, lab, lx, ly, an = 'start') => `<path d="${d}" fill="none" class="s-mute" stroke-width="1.6" marker-end="url(#ah)"/>` + T(lx, ly, lab, 't-mute lab', 12, an);
  o += e('M200 106H320V36H450', 'invitee accepts', 330, 30) + e('M200 112H450', 'TTL passes', 330, 106) + e('M130 134V176', 'admin revokes', 138, 160);
  o += e('M520 134C520 190 260 190 196 132', 'resend: new token', 380, 198, 'middle');
  o += `<path d="M110 90C100 54 160 54 150 88" fill="none" class="s-mute" stroke-width="1.6" marker-end="url(#ah)"/>` + T(130, 50, 'resend rotates token', 't-mute lab', 12, 'middle');
  $('#invstate').innerHTML = svgEl(610, 230, 'Invitation states: pending moves to accepted, expired or revoked; resend returns expired to pending with a new token', o);
}
function tables() {
  const cls = ['n','p','y','y'];
  $('#permtab').innerHTML = `<thead><tr><th>Area</th>${E.roles.map(r => `<th class="c">${ROLE[r]}</th>`).join('')}</tr></thead><tbody>${E.perms.map(([a, l]) => `<tr><td>${a}</td>${l.map(v => `<td class="c ${cls[v]}">${v ? E.levels[v] : '—'}</td>`).join('')}</tr>`).join('')}</tbody>`;
  const seen = new Set(), rows = [];
  E.screens.forEach(s => s.api.forEach(([m, p, t]) => { if (t === 'native' || !/users|invitations|roles|audit|sessions|admin|devices|access-requests|shares/.test(p)) return; const k = m + p; if (seen.has(k)) return; seen.add(k); rows.push([m, p, s.t, t]); }));
  rows.push(['POST','/v1/users/register','Welcome wizard','live']);
  $('#apitab').innerHTML = `<thead><tr><th>Method</th><th>Endpoint</th><th>First used by</th><th>Status</th></tr></thead><tbody>${rows.map(r => `<tr><td data-l="Method"><span class="m">${r[0]}</span></td><td data-l="Endpoint"><code>${esc(r[1])}</code></td><td data-l="Used by">${esc(r[2])}</td><td data-l="Status"><span class="tag t-${r[3]}">${r[3] === 'live' ? 'Live' : 'New'}</span></td></tr>`).join('')}</tbody>`;
  const model = [['o_users (extend)','id, username, password, role, email, nickname, avatar, created_at, updated_at','status, mfa_secret, quota_gb, invited_by, last_seen_at'],['invitations','','id, email, role, token_sha256, scopes json, quota_gb, expires_at, status, created_by, accepted_user_id, created_at'],['roles','','id, name, preset, permissions json (area → level), locked'],['sessions','','id, user_id, device_name, platform, ip, via (lan | connect), refresh_sha256, last_seen_at, revoked_at'],['audit_events','','id, at, actor_id, action, target_type, target_id, detail json, ip (append-only)'],['share_members','','share_id, user_id, level (read | write), granted_by, granted_at']];
  $('#model').innerHTML = model.map(([t, have, add]) => `<div class="card"><h3><code style="font-size:15px">${t}</code></h3>${have ? `<p class="note" style="margin:4px 0">Has: ${have}</p>` : ''}<p style="margin:4px 0;font-size:14px"><span class="tag t-new">New</span> ${add}</p></div>`).join('');
  const P = ['Web','Windows','Linux','Android phone','Android tablet','iPhone','iPad'];
  const cell = v => { const [k, ...n] = v.split(':'); const note = n.join(':'); return k === 'y' ? `<span class="y">Yes</span>${note ? `<div class="note">${note}</div>` : ''}` : k === 'p' ? `<span class="p">${note || 'Partial'}</span>` : '<span class="n">—</span>'; };
  $('#feattab').innerHTML = `<thead><tr><th>Feature</th>${P.map(p => `<th class="c">${p}</th>`).join('')}</tr></thead><tbody>${E.features.map(([f, ...v]) => `<tr><td>${f}</td>${v.map(x => `<td class="c">${cell(x)}</td>`).join('')}</tr>`).join('')}</tbody>`;
  const ph = ['Target','Shell','Package','Store','Minimum','Secrets','Push'];
  $('#packtab').innerHTML = `<thead><tr>${ph.map(h => `<th>${h}</th>`).join('')}</tr></thead><tbody>${E.packaging.map(r => `<tr>${r.map((c, i) => `<td data-l="${ph[i]}">${i ? esc(c) : `<b>${esc(c)}</b>`}</td>`).join('')}</tr>`).join('')}</tbody>`;
  const ih = ['Area','Release v0.6.0-beta.7 · apps/ui','V2 · apps/ui-v2.0','Status'];
  $('#invtab').innerHTML = `<thead><tr>${ih.map(h => `<th>${h}</th>`).join('')}</tr></thead><tbody>${E.inventory.map(r => `<tr>${r.map((c, i) => `<td data-l="${ih[i]}">${i === 3 ? `<span class="${/Done|V2 only/.test(c) ? 'y' : /New/.test(c) ? 'p' : 'p'}">${esc(c)}</span>` : i === 0 ? `<b>${esc(c)}</b>` : esc(c)}</td>`).join('')}</tr>`).join('')}</tbody>`;
  $('#rm').innerHTML = `<div class="wk"><span></span>${Array.from({ length: 16 }, (_, i) => `<span>${i + 1}</span>`).join('')}</div>` + E.roadmap.map(([t, d, s, l, c]) => `<div class="row"><div class="lbl"><b>${t}</b><span>Weeks ${s + 1}–${s + l}</span></div><div class="track"><div class="bar" style="left:${s / 16 * 100}%;width:${l / 16 * 100}%;background:${c};color:${c === '#f2a52a' || c === '#27dd8b' || c === '#8fa7c3' ? '#031225' : '#fff'}" title="${esc(d)}">${esc(d)}</div></div></div>`).join('');
  const live = new Set(), nw = new Set();
  E.screens.forEach(s => s.api.forEach(([m, p, t]) => (t === 'live' ? live : t === 'new' ? nw : new Set()).add(m + p)));
  $('#facts').innerHTML = [[RL.screens.length,'screens in release ' + RL.version + ', captured'],[U2.screens.length,'UI 2.0 screens as built, captured'],[E.screens.filter(s => !s.hidden).length,'screens in the proposed design'],[nw.size,'new endpoints proposed']].map(([b, s]) => `<div class="fact"><b>${b}</b><span>${s}</span></div>`).join('');
}

function ui2Section() {
  $('#u2gallery').innerHTML = U2.screens.map(s => { const d = Object.keys(s.dev)[0], v = s.dev[d]; return `<figure class="gal"><button type="button" class="galimg" data-us="${s.id}" aria-label="Open ${esc(s.t)} on the bench"><img loading="lazy" src="ui2/${v.img}.webp" alt="${esc(s.t)}" width="${v.w}" height="${v.h}"></button>
    <figcaption><h3>${esc(s.t)}</h3><p class="note"><code>${esc(s.route)}</code> · ${esc(s.g)} · captured on ${Object.keys(s.dev).join(', ')}</p><ul>${s.el.map(x => `<li>${esc(x)}</li>`).join('')}</ul>${s.note ? `<p class="note"><b>Limit:</b> ${esc(s.note)}</p>` : ''}${s.api.length ? `<p class="note">API: ${s.api.map(x => `<code>${x[0]} ${esc(x[1])}</code>`).join(', ')}</p>` : ''}</figcaption></figure>`; }).join('');
  $('#u2cmp').innerHTML = `<thead><tr><th>Area</th><th>Release ${RL.version}</th><th>UI 2.0 as built</th><th>My earlier proposal adds</th></tr></thead><tbody>${window.U2CMP.map(r => `<tr>${r.map((c, i) => `<td data-l="${['Area','Release','UI 2.0','Proposal adds'][i]}">${i ? esc(c) : `<b>${esc(c)}</b>`}</td>`).join('')}</tr>`).join('')}</tbody>`;
  $('#u2diff').innerHTML = window.U2DIFF.map(([t, d, id]) => `<li><b>${esc(t)}.</b> ${esc(d)}${id ? ` <button class="chip" data-us="${id}">See as built</button>` : ''}${id && SC[id] ? ` <button class="chip" data-jump="${id}">See proposed</button>` : ''}</li>`).join('');
  $('#u2gaps').innerHTML = window.U2GAPS.map(([t, d, id]) => `<li><b>${esc(t)}.</b> ${esc(d)}${id ? ` <button class="chip" data-us="${id}">See ${esc(US[id].t)}</button>` : ''}</li>`).join('');
}
function releaseSection() {
  $('#cmptab').innerHTML = `<thead><tr><th>Area</th><th>Release ${RL.version} today</th><th>Proposed design</th><th>What changes</th></tr></thead><tbody>${RL.compare.map(r => `<tr>${r.map((c, i) => `<td data-l="${['Area','Release','Proposed design','Change'][i]}">${i ? esc(c) : `<b>${esc(c)}</b>`}</td>`).join('')}</tr>`).join('')}</tbody>`;
  $('#findings').innerHTML = RL.findings.map(([t, d, id]) => `<li><b>${esc(t)}.</b> ${esc(d)} <button class="chip" data-rs="${id}">See ${esc(RS[id].t)}</button></li>`).join('');
  $('#gallery').innerHTML = RL.screens.map(s => { const d = s.only || 'desktop'; return `<figure class="gal"><button type="button" class="galimg" data-rs="${s.id}" aria-label="Open ${esc(s.t)} on the bench"><img loading="lazy" src="release/${relImg(s, d)}.webp" alt="${esc(s.t)}" width="${RL.dims[d][0]}" height="${RL.dims[d][1]}"></button>
    <figcaption><h3>${esc(s.t)}</h3><p class="note"><code>${esc(s.route)}</code> · ${esc(s.open)}</p><ul>${s.el.map(x => `<li>${esc(x)}</li>`).join('')}</ul>${s.api.length ? `<p class="note">API: ${s.api.map(x => `<code>${x[0]} ${esc(x[1])}</code>`).join(', ')}</p>` : ''}${s.tablet || s.phone ? `<p class="note">Also captured on ${[s.tablet && 'tablet', s.phone && 'phone'].filter(Boolean).join(' and ')}.</p>` : ''}</figcaption></figure>`; }).join('');
}

/* ---------- boot ---------- */
releaseSection(); ui2Section(); tables(); ecomap(); arch(); invstate(); drawFlow(); drawSitemap(); renderBench();
const ro = new ResizeObserver(fit); ro.observe($('#stage'));
const links = [...document.querySelectorAll('#secnav a')];
const io = new IntersectionObserver(es => es.forEach(en => { if (en.isIntersecting) links.forEach(a => a.classList.toggle('on', a.getAttribute('href') === '#' + en.target.id)); }), { rootMargin: '-45% 0px -50% 0px' });
document.querySelectorAll('section[id]').forEach(s => io.observe(s));
}
