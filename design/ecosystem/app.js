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
  search:'<circle cx="11" cy="11" r="7"/><path d="M20 20l-4-4"/>',
  spark:'<path d="M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8z"/><path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z"/>',
  exit:'<path d="M10 4H4v16h6M10 12h11m-4-4 4 4-4 4"/>',
  disk:'<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01M12 7.5h5M12 16.5h5"/>',
  term:'<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 9 3 3-3 3M13 15h4"/>',
  trash:'<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6"/>',
  collapse:'<path d="M5 5v14M20 12H10m4-4-4 4 4 4"/>',
  expand:'<path d="M19 5v14M4 12h10m-4-4 4 4-4 4"/>',
  power:'<path d="M12 3v9"/><path d="M6.3 6.8a8 8 0 1 0 11.4 0"/>'
};
const ic = k => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${IC[k] || ''}</svg>`;
const SC = Object.fromEntries(E.screens.map(s => [s.id, s]));
const PL = Object.fromEntries(E.platforms.map(p => [p.id, p]));
const SZ = { desktop:[1100,836], tablet:[1080,790], phone:[392,800] };
const ROLE = { owner:'Owner', admin:'Admin', member:'Member', guest:'Guest' };
const RPILL = { owner:'vi', admin:'in', member:'ok', guest:'mu' };
const ADMIN_TABS = [['admin','Overview'],['users','Users'],['invites','Invitations'],['roles','Roles'],['audit','Audit log'],['sessions','Sessions']];
const NAV = [['Workspace',['dashboard','files','storage','apps']],['Monitor',['analytics','alerts','logs']],['6D AI',['security','network','connect','marketplace']],['This device',['sync','backup']]];

let saved = {};
try { saved = JSON.parse(localStorage.getItem('eco-bench') || '{}') || {}; } catch (e) { saved = {}; }
if (saved.ver !== 'rel') saved.ver = 'v2';
if (saved.thv !== 2) saved.th = 'silver';
const RL = window.REL, RS = Object.fromEntries(RL.screens.map(s => [s.id, s]));
/* Everything Settings > Appearance can change. Reset appearance goes back to this. */
const LOOK0 = { th:'silver', wp:'black', glass:'full', blur:22, gop:null, rad:14, glow:'on', gint:60, gpat:'corners', gcol:'theme', tsz:'m', mo:'on', sb:'open' };
const NOTES0 = [
  { id:1, sev:'wa', cat:'access', t:'Arjun Raman asks to install Audiobookshelf', s:'Member, needs apps.manage', at:'4 min ago', u:1, req:1 },
  { id:2, sev:'er', cat:'security', t:'Blocked 203.0.113.7', s:'SSH brute force, fail2ban', at:'08:57', u:1, go:'security' },
  { id:3, sev:'wa', cat:'storage', t:'sdb reports 8 reallocated sectors', s:'Seagate IronWolf 4 TB, SMART', at:'07:30', u:1, go:'storage', tab:'drives' },
  { id:4, sev:'wa', cat:'security', t:'Suricata rules are 2 days old', s:'Update them in Security', at:'Yesterday', u:0, go:'security' },
  { id:5, sev:'in', cat:'apps', t:'Nextcloud 29.0.4 is available', s:'1 app update', at:'Yesterday', u:0, go:'apps' },
  { id:6, sev:'ok', cat:'backup', t:'Photo backup finished', s:'Pixel 8, 214 photos', at:'Yesterday', u:0, go:'files' },
  { id:7, sev:'ok', cat:'access', t:'Meera K accepted your invitation', s:'Member', at:'4 days ago', u:0, go:'users' }
];
const FS0 = [[1,0,'Photos',1,'','Today 08:12','Family · 4'],[2,0,'Projects',1,'','Yesterday','Studio · 3'],[3,0,'Media',1,'','Mon','Everyone'],[4,0,'Backups',1,'','Sun','Admins'],[5,0,'tax-2026.pdf',0,'2.4 MB','30 Nov','Only me'],[6,0,'holiday-goa.mp4',0,'1.8 GB','28 Nov','Family · 4'],[7,0,'notes.md',0,'4 KB','27 Nov','Only me'],[8,1,'2026-Goa',1,'','28 Nov','Family · 4'],[9,1,'IMG_2041.HEIC',0,'3.1 MB','Today 08:12','Family · 4'],[10,2,'studio-site',1,'','Yesterday','Studio · 3'],[11,2,'invoice-template.docx',0,'48 KB','12 Nov','Studio · 3'],[12,3,'Films',1,'','Mon','Everyone'],[13,4,'nas-config-2026-12-07.tar.gz',0,'18 MB','Sun','Admins']].map(([id, p, n, d, z, m, sh]) => ({ id, p, n, d, z, m, sh }));
const ANSWERS = {
  'What is using my storage?':'Media is the largest at 3.1 TB, 56% of the pool. It grew 610 GB this week, mostly in Media/Films. Photos is next at 1.4 TB.',
  'Why did CPU spike at 06:45?':'Jellyfin transcoded a 4K film for the living-room TV from 06:41 to 06:52. CPU peaked at 78% and is back to 18%.',
  'Who can see the Projects folder?':'Three people: Priya Raman, Arjun Raman and you. One pending invitation also includes Projects.',
  'Find files larger than 1 GB':'I found 14 files over 1 GB in Home. The largest here is holiday-goa.mp4 at 1.8 GB.',
  'Which apps have updates?':'One: Nextcloud 29.0.4. It is a patch release, and the app stays up until the new image is ready.',
  'Is sdb failing?':'sdb reports 8 reallocated sectors. That is a warning, not a failure yet. Keep a second copy of anything stored only there and check again in a week.'
};
const CTXQ = { files:['Find files larger than 1 GB','Who can see the Projects folder?'], storage:['What is using my storage?','Is sdb failing?'], apps:['Which apps have updates?','Why did CPU spike at 06:45?'] };
const S = Object.assign({ ver:'v2', plat:'web', dev:'desktop', scr:'dashboard', rs:'home', flow:'invite', nav:'v2', hs:true, ...LOOK0 }, saved, {
  aimode:'local', aifb:true, aid:null, lmods:['lite'], sysver:'2.0.0', sysup:'2.0.1', pw:false, appm:null, links:[], asort:'own', wstep:0, pwshow:false, sq:'',
  gen:{ lang:'English', port:80, usb:true, rec:true, news:true }, dcards:{ attention:1, storage:1, health:1, apps:1, activity:1 },
  notes:clone(NOTES0), fs:clone(FS0), cwd:0, sel:[], clip:null, ren:null, renv:null, fh:[], fview:'list', fdet:true, menu:null, ctx:null, am:false, np:false, cop:false, pal:false, chat:[], sbt:'mini', open:null,
  ntab:'all', nsev:'all', ncat:'all', nprefs:[[1,1,1,1],[1,1,1,0],[1,0,0,0],[1,1,1,1],[1,0,1,0],[1,0,0,0]], stab:'profile', sttab:'pools', afil:'all', alog:'', llev:'all', ltab:'system', stor:'apps', scat:'All', mtab:'ai', plan:'free', addons:[], devs:[['Admin-PC','Windows','2 min ago'],['Pixel 8','Android','07:12']], hx:false,
  users:clone(E.users), invites:clone(E.invites), audit:clone(E.audit), sessions:clone(E.sessions), perms:clone(E.perms),
  dirty:false, q:'', rf:'all', sf:'all', af:'all', itab:'pending', modal:null, drawer:null, toast:'', step:0, form:{}, req:true, v1tab:'users', v1err:''
});
let tt = 0, rendering = false, lastScr = '';
const SET = k => a => { S[k] = a; renderBench(); };
function setClip(mode) { if (!S.sel.length || S.cwd === -1) return; S.clip = { mode, ids:[...S.sel] }; S.ctx = null; toast(`${S.sel.length} item${S.sel.length === 1 ? '' : 's'} ${mode === 'cut' ? 'cut' : 'copied'}. Open a folder and paste.`); }

/* ---------- helpers ---------- */
const devsFor = p => p === 'web' ? ['desktop','tablet','phone'] : PL[p].devices;
const avail = () => E.screens.filter(s => (!s.only || s.only.includes(S.plat)) && (!s.hidden || S.dev === 'phone'));
const cur = () => SC[S.scr];
function normalize() {
  if (!PL[S.plat]) S.plat = 'windows';
  if (S.ver !== 'rel') S.ver = 'v2';
  if (S.ver === 'rel') S.plat = 'web';
  if (!RS[S.rs] || (RS[S.rs].only && RS[S.rs].only !== S.dev)) S.rs = 'home';
  if (S.nav !== 'v2') S.nav = 'rel';
  if (!devsFor(S.plat).includes(S.dev)) S.dev = devsFor(S.plat)[0];
  if (!avail().some(s => s.id === S.scr)) S.scr = 'dashboard';
  if (!['silver','arctic','violet','emerald','day'].includes(S.th)) S.th = 'silver';
  if (!['black','gray','ribbons','aurora','dunes','grid','night'].includes(S.wp)) S.wp = 'black';
  if (S.glow !== 'off') S.glow = 'on';
  if (!['full','reduced','off','custom'].includes(S.glass)) S.glass = 'full';
  const num = (k, lo, hi, d) => { S[k] = Number.isFinite(+S[k]) && S[k] !== null ? Math.max(lo, Math.min(hi, +S[k])) : d; };
  num('blur', 0, 40, 22); num('rad', 2, 26, 14); num('gint', 0, 100, 60); if (S.gop !== null) num('gop', 2, 90, null);
  if (!['corners','rim','top','pulse'].includes(S.gpat)) S.gpat = 'corners';
  if (S.gcol !== 'theme' && !/^#[0-9a-f]{6}$/i.test(S.gcol)) S.gcol = 'theme';
  if (!['s','m','l'].includes(S.tsz)) S.tsz = 'm';
  if (S.mo !== 'off') S.mo = 'on';
  if (S.plan === 'free' && S.aimode === 'cloud') S.aimode = 'local';
}
function hm() { const d = new Date(); return String(d.getHours()).padStart(2,'0') + ':' + String(d.getMinutes()).padStart(2,'0'); }
function log(action, detail) { S.audit.unshift([hm(), 'Admin', action, detail]); }
function toast(m, act) { S.toast = m; S.tact = act || null; renderBench(); clearTimeout(tt); tt = setTimeout(() => { S.toast = ''; S.tact = null; renderBench(); }, act ? 6000 : 2600); }
function seeded(n) { let s = n * 9301 + 49297; return () => (s = s * 16807 % 2147483647) / 2147483647; }
function spark(seed, col, h = 26) {
  const r = seeded(seed); let y = 50; const pts = [];
  for (let i = 0; i <= 40; i++) { y = Math.max(8, Math.min(92, y + (r() - .5) * 26)); pts.push(`${i * 2.5},${y.toFixed(1)}`); }
  return `<svg viewBox="0 0 100 100" preserveAspectRatio="none" style="width:100%;height:${h}px;display:block"><polyline points="${pts.join(' ')}" fill="none" style="stroke:${col}" stroke-width="2.4" vector-effect="non-scaling-stroke"/></svg>`;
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
const kpi = (l, v, d, seed, col = 'var(--wa)') => `<div class="c kpi"><div class="l">${l}</div><div class="v">${v}</div><div class="d">${d}</div>${spark(seed, col, 22)}</div>`;
const btn = (t, cls = '', attr = '') => `<button type="button" class="btn ${cls}" ${attr}>${t}</button>`;
const title = (t, sub, act = '') => `<div class="ttl"><div><h4>${t}</h4><p>${sub}</p></div><div class="row">${act}</div></div>`;
const meter = (p, col = 'var(--wa)') => `<div class="meter"><i style="width:${Math.min(100, p)}%;background:${col}"></i></div>`;
const av = n => `<span class="av">${esc(n.split(' ').map(w => w[0]).join('').slice(0, 2).toUpperCase())}</span>`;
const isP = () => S.dev === 'phone';
const nativeP = () => S.plat !== 'web';
const bio = () => ({ windows:'Windows Hello', ios:'Face ID', android:'fingerprint', linux:'' })[S.plat] || '';

/* ---------- V2 shell: curved glass sidebar, header, tab bar ---------- */
const THEMES = [['silver','Silver Glass','Neutral frosted glass. The default.'],['arctic','Arctic Glass','Slate with a cyan accent.'],['violet','Violet Nebula','Deep indigo, violet accent.'],['emerald','Emerald Circuit','Dark teal, green accent.'],['day','Daylight','Light frosted glass.']];
const WALLS = [['black','Plain black'],['gray','Plain gray'],['ribbons','Ribbons'],['aurora','Aurora'],['dunes','Dunes'],['grid','Grid'],['night','Night sky']];
const CURVE = 'M .07 .012 L .9 0 Q .995 0 .985 .035 C .91 .29 .88 .58 .985 .965 Q .995 1 .9 1 L .07 .988 Q 0 .988 0 .962 V .038 Q 0 .012 .07 .012 Z';
const CURVEM = 'M .24 .006 H .76 Q 1 .006 .965 .04 C .86 .3 .86 .7 .965 .96 Q 1 .994 .76 .994 H .24 Q 0 .994 .035 .96 C .14 .7 .14 .3 .035 .04 Q 0 .006 .24 .006 Z';
const GEM = '<svg viewBox="0 0 60 80" aria-hidden="true"><defs><linearGradient id="wgem" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#f2fbff"/><stop offset=".45" stop-color="#8fb6ff"/><stop offset="1" stop-color="#6b4fd9"/></linearGradient></defs><ellipse cx="30" cy="48" rx="27" ry="7" fill="none" stroke="rgba(255,255,255,.28)" stroke-width=".7" transform="rotate(-16 30 48)"/><polygon points="30,6 45,38 30,74 15,38" fill="url(#wgem)"/><polygon points="30,6 30,74 15,38" fill="rgba(255,255,255,.22)"/><polygon points="30,6 45,38 30,45 15,38" fill="rgba(255,255,255,.38)"/><path d="M15 38l15 7 15-7M30 45v29" fill="none" stroke="rgba(255,255,255,.75)" stroke-width=".6"/><circle cx="8" cy="14" r=".9" fill="#fff"/><circle cx="52" cy="22" r=".7" fill="#fff"/><circle cx="50" cy="66" r=".8" fill="#fff"/><circle cx="11" cy="62" r=".6" fill="#fff"/></svg>';
const LBL = { dashboard:'Dashboard',files:'Files',storage:'Storage',apps:'Apps',analytics:'Analytics',alerts:'Alerts',logs:'Logs',security:'Security',network:'Network',connect:'Connect',marketplace:'Marketplace',store:'App Store',sync:'Sync & drive',backup:'Photo backup',settings:'Settings',admin:'Admin' };
const SUB = { storage:[['storage','pools','Storage pools'],['storage','drives','Drives and health']], apps:[['apps','','Installed apps'],['store','','App Store · free']] };
const unread = () => S.notes.filter(n => n.u).length;
const sbMini = () => S.dev === 'tablet' ? S.sbt !== 'open' : S.sb === 'mini';
const navOn = id => S.scr === id || (id === 'admin' && cur().g === 'admin') || (id === 'apps' && S.scr === 'store');
function side() {
  const mini = sbMini(), ids = avail().map(s => s.id), n = unread(), an = S.sban || ''; S.sban = '';
  const tip = l => mini ? `data-tip="${l}"` : '';
  const nb = i => {
    const has = !!SUB[i], open = !mini && has && (S.open === i || (S.open == null && navOn(i))), on = navOn(i);
    return `<button class="nb ${on ? 'on' : ''} ${open ? 'par' : ''}" ${has ? `data-act="sub" data-arg="${i}" aria-expanded="${open}"` : `data-go="${i}"`} ${tip(LBL[i])} aria-label="${LBL[i]}" ${on ? 'aria-current="page"' : ''}><span class="nic">${ic(SC[i].icon)}</span><span class="lb">${LBL[i]}</span>${i === 'alerts' && n ? `<b class="cnt">${n}</b>` : ''}${i === 'settings' && S.sysup ? '<i class="dot" title="A system update is ready"></i>' : ''}${has ? `<span class="car">${open ? '⌄' : '›'}</span>` : ''}</button>` +
      (open ? `<div class="subm">${SUB[i].map(([scr, tab, l]) => `<button class="${S.scr === scr && (!tab || S.sttab === tab) ? 'on' : ''}" data-act="nav" data-arg="${scr}:${tab}">${l}</button>`).join('')}</div>` : '');
  };
  const head = mini ? `<div class="cst"><button class="nic tg" data-act="sb" aria-label="Expand sidebar" aria-expanded="false" data-tip="Expand">${ic('expand')}</button></div>`
    : `<div class="cst"><span class="nic lg6" aria-hidden="true">6D</span><span class="lb bnd">6DAINAS</span><span class="sp"></span><button class="nic tg" data-act="sb" aria-label="Collapse sidebar" aria-expanded="true" title="Collapse">${ic('collapse')}</button></div>`;
  const notice = mini ? `<button class="ntc m" data-act="news" data-tip="What is new in 2.0" aria-label="Notice: what is new in 2.0">${GEM}</button>`
    : `<button class="ntc" data-act="news" aria-label="Notice: what is new in 2.0. Read more"><span class="ntl"><small>Bulletin · 2.0</small><b>NOTICE</b><small>What is new</small><u>Read more</u></span><span class="ntr">${GEM}</span></button>`;
  return `<aside class="cs ${mini ? 'mini' : ''} ${an ? 'an-' + an : ''}" aria-label="Main navigation"><div class="surface"></div><svg class="outline" viewBox="0 0 1 1" preserveAspectRatio="none" aria-hidden="true"><defs><linearGradient id="wrim" x1="0" y1="0" x2="1" y2="1"><stop offset="0" style="stop-color:var(--rim1)"/><stop offset=".3" style="stop-color:var(--rim1);stop-opacity:.3"/><stop offset=".62" style="stop-color:var(--rim2);stop-opacity:.75"/><stop offset="1" style="stop-color:var(--rim1)"/></linearGradient></defs><path d="${mini ? CURVEM : CURVE}"/></svg>
  <div class="csin">${head}
  <button class="prof" data-act="stab" data-arg="profile" ${tip('Admin · Owner')} aria-label="Admin, Owner. Open profile"><span class="avt">AD</span><span class="lb"><span class="pn">Admin <i class="bdg">Owner</i></span><small>Home-NAS · 192.168.1.100</small></span></button>
  <nav class="nv">${NAV.map(([g, list]) => { const l = list.filter(i => ids.includes(i)); return l.length ? `<div class="gl">${g}</div>` + l.map(nb).join('') : ''; }).join('')}</nav>
  <div class="bot">${S.gen.news ? notice : ''}${['settings','admin'].filter(i => ids.includes(i)).map(nb).join('')}<button class="nb" data-go="login" ${tip('Sign out')} aria-label="Sign out"><span class="nic">${ic('exit')}</span><span class="lb">Sign out</span></button></div></div></aside>`;
}
function header() {
  const n = unread();
  return `<div class="hd"><button class="search" data-act="pal" aria-label="Search files, apps and settings">${ic('search')}<span>Search files, apps and settings</span><kbd>Ctrl K</kbd></button><span class="sp"></span>
  <button class="ask" data-act="cop" aria-expanded="${!!S.cop}">${ic('spark')}Ask 6D AI</button><button class="ico" data-act="np" aria-label="Notifications, ${n} unread" aria-expanded="${!!S.np}">${ic('alert')}${n ? `<b>${n}</b>` : ''}</button><button class="ico" data-act="pw" aria-label="Power: restart or shut down" title="Restart or shut down" aria-expanded="${!!S.pw}">${ic('power')}</button><button class="av" data-act="am" aria-label="Account menu" aria-expanded="${!!S.am}">AD</button></div>`;
}
function tabbar() {
  const t = [['dashboard','Home'],['files','Files'],['apps','Apps'],['alerts','Alerts'],['more','More']];
  const inFour = t.slice(0, 4).some(x => x[0] === S.scr), n = unread();
  return `<nav class="tabbar" aria-label="Tabs">${t.map(([i, l]) => `<button class="${S.scr === i || (i === 'more' && !inFour) ? 'on' : ''}" data-go="${i}">${ic(SC[i].icon)}${l}${i === 'alerts' && n ? `<b>${n}</b>` : ''}</button>`).join('')}</nav>`;
}
function v2() {
  const s = cur(), d = S.dev;
  if (['login','pair','accept','welcome'].includes(s.id)) return `<div class="w ${d}">${R[s.id]()}${overlays()}</div>`;
  const main = `<div class="main" id="w-main">${s.g === 'admin' ? adminTabs() : ''}${R[s.id]()}</div>`;
  const defs = `<svg width="0" height="0" style="position:absolute" aria-hidden="true"><defs><clipPath id="wcurve" clipPathUnits="objectBoundingBox"><path d="${CURVE}"/></clipPath><clipPath id="wcurvem" clipPathUnits="objectBoundingBox"><path d="${CURVEM}"/></clipPath></defs></svg>`;
  let h;
  if (d === 'phone') h = `<div class="shell"><div class="col"><div class="hd"><div class="logo"><i></i>${esc(LBL[s.id] || s.t)}</div><span class="sp"></span><button class="ico" data-act="cop" aria-label="Ask 6D AI">${ic('spark')}</button><button class="ico" data-act="np" aria-label="Notifications">${ic('alert')}${unread() ? `<b>${unread()}</b>` : ''}</button><button class="av" data-act="am" aria-label="Account menu">AD</button></div>${main}</div></div>${tabbar()}`;
  else h = `${defs}<div class="shell">${side()}<div class="col">${header()}${main}<div class="foot"><span><i></i>Connected</span><span>6DAiNAS-OS ${S.sysver}</span><span class="sp"></span><span>${S.plat === 'web' ? 'Web' : esc(PL[S.plat].name) + ' app'} · 192.168.1.100</span></div></div></div>`;
  return `<div class="w ${d}">${h}${overlays()}</div>`;
}
function adminTabs() { return `<div class="tabs" style="overflow-x:auto">${ADMIN_TABS.map(([i, l]) => `<button class="${S.scr === i ? 'on' : ''}" data-go="${i}" style="flex:none">${l}</button>`).join('')}</div>`; }

/* ---------- V2 screens ---------- */
const APPS = [['Jellyfin','#7b4fd8','running','3.1%','1.3 GB'],['Immich','#e8743b','running','1.9%','829 MB'],['Home Assistant','#18a7e0','running','0.8%','410 MB'],['qBittorrent','#2f67ba','stopped','0%','0 MB'],['Portainer','#0f9ec9','running','0.2%','96 MB'],['Nextcloud','#0082c9','running','2.4%','1.0 GB','29.0.4']];
const TIPS = { Jellyfin:'Web port 8096. Libraries read from /DATA/Media.', Immich:'Phones back up through the Immich app. Use the NAS address and port 2283.', 'Home Assistant':'First visit creates the owner account for Home Assistant itself.', qBittorrent:'Default sign-in is printed once in the app log. Change it on first use.', Portainer:'Create the admin user within 5 minutes of the first start.', Nextcloud:'Data lives in /DATA/AppData/nextcloud. The first sign-in creates its admin user.' };
const appBy = n => APPS.find(a => a[0] === n);
const STORE = [['Jellyfin','#7b4fd8','Media','Stream your films and music','GPL-2.0'],['Immich','#e8743b','Photos','Back up photos and videos','AGPL-3.0'],['Audiobookshelf','#b5651d','Media','Audiobooks and podcasts','GPL-3.0'],['Syncthing','#0891b2','Tools','Sync folders between devices','MPL-2.0'],['Paperless-ngx','#17541f','Tools','Scan and search paperwork','GPL-3.0'],['Vaultwarden','#175ddc','Security','Password manager server','AGPL-3.0'],['Frigate','#334155','Home','Camera recorder with detection','MIT'],['PhotoPrism','#5b3fd0','Photos','Browse and tag photos','AGPL-3.0'],['Kavita','#4ac694','Media','Comics and e-books','GPL-3.0'],['Uptime Kuma','#3ba55d','Tools','Uptime monitoring','MIT'],['Pi-hole','#96060c','Security','Network-wide ad blocking','EUPL-1.2'],['Home Assistant','#18a7e0','Home','Home automation','Apache-2.0']];
const PLANS = [['free','Free','Local AI only',['About 50 cloud messages to try it','2 sync devices','3 users']],['plus','Plus','Haiku 5.5',['About 3,000 messages a month','5 sync devices','10 users','Remote access relay']],['pro','Pro','Haiku and Sonnet 5.5',['About 500 Sonnet messages a month','15 sync devices','25 users','Access levels and sync control']],['max','Max','Adds Opus 5.5',['About 300 Opus messages a month','Unlimited sync devices','Unlimited users','Priority support']]];
const LMOD = { lite:['Lite','qwen3 0.6B','0.5 GB','any NAS'], std:['Standard','llama3.2 3B','2.0 GB','8 GB of RAM'], full:['Full','gemma3 12B','8.1 GB','a GPU with 12 GB of VRAM and 32 GB of RAM'] };
const CLOUDM = { plus:'Haiku 5.5', pro:'Sonnet 5.5', max:'Opus 5.5' };
const CLOUDQ = { plus:['about 3,000 messages a month', 214, 3000], pro:['about 500 Sonnet messages a month', 61, 500], max:['about 300 Opus messages a month', 17, 300] };
const bestLocal = () => S.lmods.includes('std') ? 'std' : 'lite';
/* The AI access router follows the saved choice in Settings > 6D AI. Without a plan there is nothing to route to in the cloud. */
const aiRoute = () => S.aimode === 'cloud' && S.plan !== 'free' ? 'cloud' : 'local';
const GCOLS = [['theme','Theme colour'],['#ffffff','White'],['#ff9ecb','Pink'],['#6fe6fa','Cyan'],['#b6a5ff','Violet'],['#5ff0b5','Green'],['#ffc56b','Amber']];
const gopNow = () => S.gop != null ? S.gop : S.th === 'day' ? (S.glass === 'reduced' ? 80 : 56) : (S.glass === 'reduced' ? 30 : 13);
function lookStyle() {
  const solid = S.glass === 'off';
  return `--gb:${solid ? 0 : S.blur}px;--rad:${S.rad}px;--gi:${S.glow === 'off' ? 0 : S.gint / 100};` + (S.gop != null && !solid ? `--ga:${S.gop / 100};` : '') + (S.gcol !== 'theme' ? `--rim2:${S.gcol};--glow:color-mix(in srgb,${S.gcol} 46%,transparent);` : '');
}
const ADDONS = [['access','Access levels pack','Custom roles, per-folder permissions and guest links that expire.','pro'],['syncctl','Sync control','Selective sync, schedules, bandwidth limits and file version history.','pro'],['devices','Extra sync devices','Five more devices that can sync with this NAS.',''],['mail','Connect Mail','Send and receive mail in the built-in mail app through the 6DAiNAS relay.',''],['cloud','Connect Cloud','Encrypted off-site copy of the folders you choose, and two-way links to cloud drives.',''],['remote','Connect Remote access','Reach the NAS away from home without opening ports.','plus']];
const PRANK = { free:0, plus:1, pro:2, max:3 };
const DEVLIM = { free:2, plus:5, pro:15, max:Infinity };
const PNAME = { free:'Free', plus:'Plus', pro:'Pro', max:'Max' };
const devLimit = () => DEVLIM[S.plan] + (S.addons.includes('devices') ? 5 : 0);
const hasAddon = a => S.addons.includes(a[0]) || (a[3] && PRANK[S.plan] >= PRANK[a[3]]);
const appTile = ([n, c, st], extra = '') => `<div class="tile"><span class="appi" style="background:${c}">${n[0]}</span><b style="font-size:11px">${n}</b>${st ? `<span class="pill ${st === 'running' ? 'ok' : st === 'update' ? 'in' : 'mu'}">${st}</span>` : ''}${extra}</div>`;
const kv = (l, r) => `<div class="kv"><span>${l}</span><span>${r}</span></div>`;
const segc = (items, curv, act) => `<div class="segc" role="group">${items.map(([v, l]) => `<button class="${v === curv ? 'on' : ''}" data-act="${act}" data-arg="${v}" aria-pressed="${v === curv}">${l}</button>`).join('')}</div>`;
const chips = (items, curv, act) => `<div class="chipset">${items.map(([v, l]) => `<button class="${v === curv ? 'on' : ''}" data-act="${act}" data-arg="${v}" aria-pressed="${v === curv}">${l}</button>`).join('')}</div>`;
const SEVG = { er:'!', wa:'▲', in:'i', ok:'✓' };
const SEVN = { er:'Critical', wa:'Warning', in:'Info', ok:'Done' };
const noteRow = (n, big) => `<div class="nt ${n.u ? 'u' : ''}"><span class="sv ${n.sev}" title="${SEVN[n.sev]}">${SEVG[n.sev]}</span><div class="sp"><b>${esc(n.t)}</b><small>${SEVN[n.sev]} · ${esc(n.s)} · ${esc(n.at)}</small>${n.req ? `<div class="row">${btn('Deny','dan','data-act="req" data-arg="0"')}${btn('Approve','pri','data-act="req" data-arg="1"')}</div>` : ''}</div>${n.req ? '' : btn(big ? 'Open ' + (LBL[n.go] || '') : 'Open','', `data-act="nopen" data-arg="${n.id}"`)}<button class="x" data-act="ndis" data-arg="${n.id}" aria-label="Dismiss ${esc(n.t)}" title="Dismiss">×</button></div>`;
/* file manager model: an in-memory tree so cut, copy, paste, rename and delete really work on the bench */
const kids = p => S.fs.filter(f => f.p === p && !f.bin).sort((a, b) => b.d - a.d || a.n.localeCompare(b.n));
const fnode = id => S.fs.find(f => f.id === id);
const fpath = id => { const o = []; for (let n = fnode(id); n; n = fnode(n.p)) o.unshift(n); return o; };
const fext = f => f.n.includes('.') ? f.n.split('.').pop().toLowerCase() : '';
const ftype = f => f.d ? 'Folder' : ({ pdf:'PDF document', mp4:'MP4 video', md:'Markdown file', txt:'Text file', heic:'HEIC image', docx:'Word document', gz:'Archive' })[fext(f)] || 'File';
const ficon = f => f.d ? `<span class="fi">${ic('files')}</span>` : `<span class="fi f">${esc((fext(f) || 'file').slice(0, 3).toUpperCase())}</span>`;
const fuid = () => Math.max(0, ...S.fs.map(f => f.id)) + 1;
function funiq(name, p, skip) {
  const names = kids(p).filter(f => f.id !== skip).map(f => f.n.toLowerCase()); if (!names.includes(name.toLowerCase())) return name;
  const dot = name.lastIndexOf('.'), base = dot > 0 ? name.slice(0, dot) : name, ext = dot > 0 ? name.slice(dot) : ''; let i = 2;
  while (names.includes(`${base} (${i})${ext}`.toLowerCase())) i++; return `${base} (${i})${ext}`;
}
const fwhere = () => S.cwd === -1 ? 'Recycle bin' : S.cwd === 0 ? 'Home' : fnode(S.cwd).n;
const R = {
  dashboard: () => {
    const todo = S.notes.filter(n => n.u).slice(0, 3), dc = S.dcards, now = new Date();
    const when = now.toLocaleDateString('en-GB', { weekday:'short', day:'numeric', month:'short' }) + ' · ' + hm();
    const row = cards => cards.length ? `<div class="g" style="${gc(cards.length, Math.min(2, cards.length), 1)}">${cards.join('')}</div>` : '';
    const a = dc.attention ? card('Needs attention', todo.length ? `<div class="nl">${todo.map(n => noteRow(n)).join('')}</div>` : '<div class="empty">Nothing is waiting for you.</div>', `<button class="btn" data-go="alerts">All alerts</button>`) : '';
    const st = dc.storage ? card('Main storage pool', `<div style="font-size:22px;font-weight:700">5.56 TB <span style="font-size:12px;font-weight:500;color:var(--wm)">of 7.14 TB</span></div>${meter(78,'var(--wy)')}<p style="margin:6px 0 8px;color:var(--wt2)">At 88 GB a day it fills up around 28 June.</p>${[['Media','3.1 TB'],['Photos','1.4 TB'],['Backups','0.7 TB'],['Projects','0.36 TB']].map(([n, v]) => kv(n, v)).join('')}`, `<button class="btn" data-go="storage">Open Storage</button>`) : '';
    const he = dc.health ? card('System health', kv('Core services', `<button class="pill ok" data-act="hx" style="border:0" aria-expanded="${!!S.hx}">✓ 6 of 6 running ${S.hx ? '⌃' : '⌄'}</button>`) + (S.hx ? `<div style="color:var(--wm);padding:0 0 4px">gateway, user-service, app-management, storage-service, core-api, message-bus</div>` : '') + kv('Security sensors', '<span class="pill wa">▲ rules 2 days old</span>') + kv('Temperature', '<span class="pill ok">✓ 52 °C</span>') + kv('Uptime', '14 days')) : '';
    const ap = dc.apps ? card('Favourite apps', `<div class="fav">${APPS.slice(0, 6).map(x => appTile([x[0], x[1], ''])).join('')}</div>`, `<button class="btn" data-go="apps">All apps</button>`) : '';
    const ac = dc.activity ? card('Recent activity', S.audit.slice(0, 5).map(x => kv(`${esc(x[1])} · ${esc(x[2])}`, `<span style="color:var(--wm)">${esc(x[0])}</span>`)).join('')) : '';
    return title('Good morning, Admin', todo.length ? `Everything is running. ${unread()} item${unread() === 1 ? '' : 's'} need${unread() === 1 ? 's' : ''} a look.` : 'Everything is running. Nothing needs you right now.', `<span class="pill mu">${when}</span><button class="btn" data-act="stab" data-arg="general">Customise</button>`) +
    `<div class="g" style="${gc(4,4,2)}">${kpi('CPU','18%','5% below the 7-day average',1)}${kpi('Memory','42%','13.4 of 32 GB',2,'var(--wg)')}${kpi('Storage pool','78%','5.56 of 7.14 TB',3,'var(--wy)')}${kpi('Network','9.6 MB/s','incoming on LAN',4,'var(--wv)')}</div>` + row([a, st].filter(Boolean)) + row([he, ap, ac].filter(Boolean));
  },
  files: () => {
    const inBin = S.cwd === -1, items = inBin ? S.fs.filter(f => f.bin) : kids(S.cwd), sel = S.sel.filter(id => items.some(f => f.id === id)), one = sel.length === 1 ? fnode(sel[0]) : null, can = sel.length > 0, clip = S.clip;
    const tb = (l, act, on, cls = '', tip = '') => `<button class="btn ${cls}" data-act="${act}" ${tip ? `title="${tip}"` : ''} ${on ? '' : 'disabled'}>${l}</button>`;
    const newMenu = S.menu === 'new' ? `<div class="menu" role="menu">${[['fnew','dir','Folder',''],['fnew','txt','Text file','.txt'],['fnew','md','Markdown file','.md']].map(([a, g, l, k]) => `<button role="menuitem" data-act="${a}" data-arg="${g}">${l}<span>${k}</span></button>`).join('')}<hr><button role="menuitem" data-act="toast" data-arg="Upload started: chunked and resumable">Upload files</button><button role="menuitem" data-act="toast" data-arg="Folder upload started">Upload a folder</button></div>` : '';
    const cmd = `<div class="cmd"><div class="mw"><button class="btn pri" data-act="menu" data-arg="new" aria-haspopup="menu" aria-expanded="${S.menu === 'new'}" ${inBin ? 'disabled' : ''}>+ New ⌄</button>${newMenu}</div><i class="vr"></i>${tb('Cut','fcut',can && !inBin,'','Ctrl+X')}${tb('Copy','fcopy',can && !inBin,'','Ctrl+C')}${tb('Paste','fpaste',!!clip && !inBin,'','Ctrl+V')}<i class="vr"></i>${tb('Rename','fren',!!one && !inBin,'','F2')}${isP() ? '' : tb('Share','fshare',!!one && !inBin)}${isP() ? '' : tb('Download','fdl',can && !inBin)}${inBin ? tb('Restore','frest',can) : ''}${tb(inBin ? 'Delete forever' : 'Delete','fdel',can,'dan','Delete')}<span class="sp"></span>${isP() ? '' : segc([['list','List'],['grid','Tiles']], S.fview, 'fview') + tb(S.fdet ? 'Hide details' : 'Details','fdett',true)}</div>`;
    const crumb = inBin ? '<button data-act="fgo" data-arg="-1">Recycle bin</button>' : `<button data-act="fgo" data-arg="0">Home</button>` + fpath(S.cwd).map(n => `<span>›</span><button data-act="fgo" data-arg="${n.id}">${esc(n.n)}</button>`).join('');
    const addr = `<div class="addr"><button class="ib" data-act="fback" aria-label="Back" title="Back" ${S.fh.length ? '' : 'disabled'}>←</button><button class="ib" data-act="fup" aria-label="Up one level" title="Up one level" ${S.cwd > 0 ? '' : 'disabled'}>↑</button><div class="crumb">${crumb}</div>${isP() ? '' : `<div class="fsearch">${ic('search')}Search in ${esc(fwhere())}</div>`}</div>`;
    const nameCell = f => S.ren === f.id ? `<div class="fname">${ficon(f)}<input id="w-ren" data-ren="${f.id}" value="${esc(S.renv != null ? S.renv : f.n)}" aria-label="New name" style="flex:1;min-width:60px"></div>` : `<div class="fname">${ficon(f)}<span>${esc(f.n)}</span></div>`;
    const cutIds = clip && clip.mode === 'cut' ? clip.ids : [];
    const share = f => `<span class="pill ${f.sh === 'Only me' ? 'mu' : 'in'}">${esc(f.sh)}</span>`;
    const emptyMsg = inBin ? 'The recycle bin is empty.' : 'This folder is empty. Use New to add a folder or a file, or drop files here.';
    let list;
    if (!items.length) list = `<div class="empty" style="flex:1;display:grid;place-items:center">${emptyMsg}</div>`;
    else if (isP()) list = `<div class="list">${items.map(f => `<div class="li ${sel.includes(f.id) ? 'sel' : ''}" data-act="${f.d ? 'fopen' : 'fsel'}" data-arg="${f.id}" data-fid="${f.id}" style="${sel.includes(f.id) ? 'border-color:var(--wa)' : ''}${cutIds.includes(f.id) ? ';opacity:.5' : ''}"><input type="checkbox" data-act="fchk" data-arg="${f.id}" ${sel.includes(f.id) ? 'checked' : ''} aria-label="Select ${esc(f.n)}">${ficon(f)}<div class="sp">${S.ren === f.id ? `<input id="w-ren" data-ren="${f.id}" value="${esc(S.renv != null ? S.renv : f.n)}" aria-label="New name" style="width:100%">` : esc(f.n)}<small>${f.d ? 'Folder' : esc(f.z)} · ${esc(f.m)} · ${esc(f.sh)}</small></div>${f.d ? '›' : ''}</div>`).join('')}</div>`;
    else if (S.fview === 'grid') list = `<div class="fgrid">${items.map(f => `<div class="tile ${sel.includes(f.id) ? 'sel' : ''}" data-act="fsel" data-arg="${f.id}" data-fid="${f.id}" tabindex="0" style="${cutIds.includes(f.id) ? 'opacity:.5' : ''}">${ficon(f)}${S.ren === f.id ? `<input id="w-ren" data-ren="${f.id}" value="${esc(S.renv != null ? S.renv : f.n)}" aria-label="New name" style="width:100%">` : `<span>${esc(f.n)}</span>`}</div>`).join('')}</div>`;
    else list = `<table><thead><tr><th style="width:22px"><input type="checkbox" data-act="fall" ${sel.length === items.length ? 'checked' : ''} aria-label="Select all"></th><th>Name</th><th>Modified</th><th>Type</th><th>Size</th><th>Shared with</th></tr></thead><tbody>${items.map(f => `<tr class="fr ${sel.includes(f.id) ? 'sel' : ''} ${cutIds.includes(f.id) ? 'cut' : ''}" data-act="fsel" data-arg="${f.id}" data-fid="${f.id}" tabindex="0" aria-selected="${sel.includes(f.id)}"><td><input type="checkbox" data-act="fchk" data-arg="${f.id}" ${sel.includes(f.id) ? 'checked' : ''} aria-label="Select ${esc(f.n)}"></td><td>${nameCell(f)}</td><td>${esc(f.m)}</td><td>${ftype(f)}</td><td>${f.d ? '—' : esc(f.z)}</td><td>${share(f)}</td></tr>`).join('')}</tbody></table>`;
    const roots = kids(0).filter(f => f.d), binN = S.fs.filter(f => f.bin).length;
    const nav = `<div class="c fnav"><div class="gl">This NAS</div><button class="${S.cwd === 0 ? 'on' : ''}" data-act="fgo" data-arg="0">${ic('dashboard')}Home</button>${roots.map(f => `<button class="lv2 ${S.cwd === f.id || fpath(S.cwd).some(n => n.id === f.id) ? 'on' : ''}" data-act="fgo" data-arg="${f.id}">${ic('files')}${esc(f.n)}</button>`).join('')}<div class="gl">Locations</div><button data-act="toast" data-arg="Main pool: 5.56 of 7.14 TB">${ic('disk')}Main pool</button><button data-act="toast" data-arg="Add a location: an SMB or NFS address, then its sign-in">${ic('network')}Add a location</button><div class="gl">Shared</div><button data-act="toast" data-arg="Shared with me: folders other people gave you">${ic('users')}Shared with me</button><button data-act="toast" data-arg="Network shares: SMB shares this NAS serves">${ic('network')}Network shares</button><div class="gl">Deleted</div><button class="${inBin ? 'on' : ''}" data-act="fgo" data-arg="-1">${ic('trash')}Recycle bin${binN ? ` · ${binN}` : ''}</button></div>`;
    const det = one ? `<div class="c fdet"><div class="row">${ficon(one)}<b class="sp" style="overflow-wrap:anywhere">${esc(one.n)}</b></div><dl><div><dt>Type</dt><dd>${ftype(one)}</dd></div><div><dt>Size</dt><dd>${one.d ? kids(one.id).length + ' items' : esc(one.z)}</dd></div><div><dt>Modified</dt><dd>${esc(one.m)}</dd></div><div><dt>Shared with</dt><dd>${share(one)}</dd></div><div><dt>Path</dt><dd class="mono">/DATA/Users/admin${fpath(one.id).map(n => '/' + esc(n.n)).join('')}</dd></div></dl>${inBin ? '' : `<div class="row">${btn(one.d ? 'Open' : 'Preview','pri', `data-act="fopen" data-arg="${one.id}"`)}${btn('Manage access','', 'data-act="fshare"')}</div>`}</div>`
      : `<div class="c fdet"><b>${esc(fwhere())}</b><dl><div><dt>Contains</dt><dd>${items.length} item${items.length === 1 ? '' : 's'}</dd></div><div><dt>Selected</dt><dd>${sel.length || 'Nothing'}</dd></div><div><dt>Shortcuts</dt><dd>Ctrl+X cut · Ctrl+C copy · Ctrl+V paste · F2 rename · Del delete · Enter open</dd></div></dl></div>`;
    const clipChip = clip ? `<span class="clipb">${clip.ids.length} item${clip.ids.length === 1 ? '' : 's'} ${clip.mode === 'cut' ? 'cut' : 'copied'}${btn('Paste here','pri','data-act="fpaste"' + (inBin ? ' disabled' : ''))}<button class="x" data-act="fclipx" aria-label="Clear clipboard">×</button></span>` : '';
    const st = `<div class="fst"><span>${items.length} item${items.length === 1 ? '' : 's'}${sel.length ? ` · ${sel.length} selected` : ''}</span>${clipChip}<span class="sp"></span>${isP() ? '' : '<span>Double-click a folder to open it. Right-click for the menu.</span>'}<button class="btn" data-act="toast" data-arg="Transfers: IMG_2041.HEIC 78%, drone-footage.mov paused on metered">2 transfers · 78%</button></div>`;
    return isP() ? cmd + addr + list + st
      : cmd + addr + `<div class="fm">${S.dev === 'desktop' ? nav : ''}<div class="c fl">${list}</div>${S.fdet ? det : ''}</div>` + st;
  },
  storage: () => {
    const drives = [['sda','WD Red Plus 4 TB','SATA HDD','4 TB','3.0 TB','ok','Good','34 °C'],['sdb','Seagate IronWolf 4 TB','SATA HDD','4 TB','2.56 TB','wa','Watch: 8 reallocated sectors','37 °C'],['nvme0n1','Samsung 990 PRO 1 TB','NVMe SSD · system','1 TB','212 GB','ok','Good','41 °C']];
    const tabs = `<div class="tabs">${[['pools','Storage pools'],['drives','Drives and health']].map(([i, l]) => `<button class="${S.sttab === i ? 'on' : ''}" data-act="sttab" data-arg="${i}">${l}</button>`).join('')}</div>`;
    const pools = `<div class="g" style="${gc(2,2,1)}">${card('Main storage pool', `<div style="font-size:22px;font-weight:700">5.56 TB <span style="font-size:12px;font-weight:500;color:var(--wm)">of 7.14 TB · 78%</span></div>${meter(78,'var(--wy)')}<p style="margin:6px 0;color:var(--wt2)">Two drives joined with mergerfs. At 88 GB a day it fills up around 28 June.</p><div class="row">${btn('Add a drive','pri','data-act="toast" data-arg="Pick a free drive to add to the pool"')}${btn('Ask 6D AI what is growing','', 'data-act="ask" data-arg="What is using my storage?"')}</div>`, 'mergerfs')}
      ${card('What uses the space', [['Media','3.1 TB',56,'var(--wa)'],['Photos','1.4 TB',25,'var(--wg)'],['Backups','0.7 TB',13,'var(--wv)'],['Projects','0.36 TB',6,'var(--wy)']].map(([n, v, p, c]) => `${kv(n, v)}${meter(p, c)}`).join(''))}</div>
      ${card('System drive', kv('Samsung 990 PRO 1 TB', '212 GB of 1 TB') + meter(21) + `<p style="margin:6px 0 0;color:var(--wm)">Holds 6DAiNAS-OS and app data. It is not part of the pool.</p>`)}`;
    const dr = isP() ? `<div class="list">${drives.map(d => `<div class="li" style="cursor:default"><span class="appi" style="background:var(--trk);color:var(--wt)">${ic('disk')}</span><div class="sp">${d[1]}<small>${d[2]} · ${d[4]} of ${d[3]} · ${d[7]}</small></div><span class="pill ${d[5]}">${d[5] === 'ok' ? '✓' : '▲'} ${d[6].split(':')[0]}</span></div>`).join('')}</div>`
      : `<div class="c" style="padding:4px"><table><thead><tr><th>Drive</th><th>Type</th><th>Used</th><th>Health (SMART)</th><th>Temperature</th><th></th></tr></thead><tbody>${drives.map(d => `<tr><td><b>${d[1]}</b><div class="mono" style="color:var(--wm)">/dev/${d[0]}</div></td><td>${d[2]}</td><td style="min-width:110px">${d[4]} of ${d[3]}${meter(parseFloat(d[4]) / (d[3] === '1 TB' ? 1000 : parseFloat(d[3])) * 100)}</td><td><span class="pill ${d[5]}">${d[5] === 'ok' ? '✓' : '▲'} ${d[6]}</span></td><td>${d[7]}</td><td><div class="row" style="flex-wrap:nowrap">${btn('SMART report','', `data-act="toast" data-arg="SMART report for ${d[0]}"`)}${d[0].startsWith('nvme') ? '<span class="pill mu">OS</span>' : btn('Format','dan', `data-act="toast" data-arg="Format ${d[0]}: you type the drive name to confirm. Everything on it is erased."`) + btn('Remove','', `data-act="toast" data-arg="Remove ${d[0]} from the pool: its files move to the other drive first"`)}</div></td></tr>`).join('')}</tbody></table></div>`;
    return title('Storage', 'Pools, drives and what fills them', btn('Create a pool','', 'data-act="toast" data-arg="Create a pool: choose free drives"')) + tabs + (S.sttab === 'drives' ? dr : pools);
  },
  apps: () => {
    const f = S.afil, nRun = APPS.filter(a => a[2] !== 'stopped').length, nUp = APPS.filter(a => a[5]).length;
    let list = APPS.filter(a => f === 'all' || (f === 'updates' ? a[5] : f === 'running' ? a[2] !== 'stopped' : a[2] === 'stopped'));
    if (S.asort !== 'own') list = [...list].sort((a, b) => (S.asort === 'state' ? a[2].localeCompare(b[2]) : 0) || a[0].localeCompare(b[0]));
    const cardA = a => { const run = a[2] !== 'stopped';
      return `<div class="c"><div class="row" style="flex-wrap:nowrap"><span class="appi" style="background:${a[1]}${run ? '' : ';opacity:.5'}">${a[0][0]}</span><div class="sp"><b>${a[0]}</b><div style="color:var(--wm);font-size:10px">${run ? `CPU ${a[3]} · RAM ${a[4]}` : 'Not running'}</div></div>${a[5] ? `<span class="pill in" title="Version ${a[5]} is waiting. Update it from the menu or the app settings.">↑ Update</span>` : ''}<span class="pill ${run ? 'ok' : 'mu'}">${run ? '✓ Running' : '■ Stopped'}</span><button class="btn" data-act="appm" data-arg="${a[0]}" aria-haspopup="menu" aria-label="More for ${a[0]}: tips, settings, update, uninstall" title="Tips, settings, update, uninstall" style="padding:3px 8px">⋯</button></div>
      <div class="row" style="margin-top:8px">${btn('Open', run ? 'pri' : '', run ? `data-act="toast" data-arg="${a[0]} opens in a new tab"` : 'disabled')}${run ? btn('Stop','', `data-act="astop" data-arg="${a[0]}"`) + btn('Restart','', `data-act="arestart" data-arg="${a[0]}"`) : btn('Start','', `data-act="astart" data-arg="${a[0]}"`)}${btn('Logs','', `data-act="alog" data-arg="${a[0]}"`)}</div></div>`; };
    const linkC = (l, i) => `<div class="c"><div class="row" style="flex-wrap:nowrap"><span class="appi" style="background:var(--trk);color:var(--wt)">↗</span><div class="sp"><b>${esc(l[0])}</b><div style="color:var(--wm);font-size:10px;overflow-wrap:anywhere">${esc(l[1])}</div></div><span class="pill mu">Link</span></div><div class="row" style="margin-top:8px">${btn('Open','pri', `data-act="toast" data-arg="${esc(l[1])} opens in a new tab"`)}<span class="sp"></span>${btn('Remove','dan', `data-act="linkrm" data-arg="${i}"`)}</div></div>`;
    const add = `<div class="mw"><button class="btn" data-act="menu" data-arg="add" aria-haspopup="menu" aria-expanded="${S.menu === 'add'}">+ Add ⌄</button>${S.menu === 'add' ? `<div class="menu" role="menu" style="left:auto;right:0"><button role="menuitem" data-act="toast" data-arg="Paste a Docker Compose file. A dry run checks ports and volumes first.">Custom app from a Compose file</button><button role="menuitem" data-act="addlink">External link</button></div>` : ''}</div>`;
    return title('Apps', `${APPS.length} installed · ${nRun} running · ${nUp} update${nUp === 1 ? '' : 's'}`, add + btn('Open App Store','pri','data-go="store"')) +
      `<div class="tbar">${chips([['all','All ' + APPS.length],['running','Running ' + nRun],['stopped','Stopped ' + (APPS.length - nRun)],['updates','Updates ' + nUp]], f, 'afil')}<span class="sp"></span><select data-chg="asort" aria-label="Sort apps">${[['own','Your order'],['name','Name'],['state','State']].map(([v, l]) => `<option value="${v}" ${S.asort === v ? 'selected' : ''}>${l}</option>`).join('')}</select></div>` +
      `<div class="g" style="${gc(3,2,1)}">${list.map(cardA).join('')}${f === 'all' ? S.links.map(linkC).join('') : ''}</div>` +
      (S.alog ? card(`Logs · ${esc(S.alog)}`, `<pre class="logv">09:40:12 <b style="color:var(--wa)">INFO</b>  Transcode started h264 → hevc\n09:40:13 <b style="color:var(--wa)">INFO</b>  Hardware acceleration: VAAPI\n09:41:02 <b style="color:var(--wa)">INFO</b>  Client connected 192.168.1.44</pre>`, `<button class="btn" data-act="alog" data-arg="">Close</button>`) : '');
  },
  analytics: () => title('Analytics', 'System performance and resource use', `<span class="pill mu">12–19 May</span>`) + `<div class="g" style="${gc(4,4,2)}">${kpi('CPU','18%','average, 5% below last week',5)}${kpi('Memory','42%','average',6,'var(--wg)')}${kpi('Storage growth','+1.24 TB','this week',7,'var(--wy)')}${kpi('Network','9.6 MB/s','average incoming',8,'var(--wv)')}</div>` +
    card('System performance over time', spark(11,'var(--wa)',90) + spark(12,'var(--wg)',40), 'CPU · Memory') + `<div class="g" style="${gc(2,2,1)}">${card('Memory by app', APPS.slice(0,5).map((a, i) => `${kv(a[0], [1.62,1.24,.98,.76,.64][i] + ' GB')}${meter([90,70,55,42,35][i],'var(--wv)')}`).join(''))}${card('Uptime this week', `<div style="font-size:24px;font-weight:700;color:var(--wg)">99.98%</div><p style="color:var(--wm);margin:0">Down for 8 min 32 s · 0 incidents</p>`)}</div>`,
  alerts: () => {
    const list = S.notes.filter(n => (S.nsev === 'all' || n.sev === S.nsev) && (S.ncat === 'all' || n.cat === S.ncat));
    const cats = [['all','All topics'],['security','Security'],['storage','Storage'],['apps','Apps'],['access','Access'],['backup','Backup'],['system','System']];
    return title('Alerts', `${unread()} unread · newest first`, btn('Mark all read','', 'data-act="nread"') + btn('Notification settings','', 'data-act="stab" data-arg="notify"')) +
      `<div class="tbar">${chips([['all','All'],['er','Critical'],['wa','Warning'],['in','Info'],['ok','Done']], S.nsev, 'nsev')}<span class="sp"></span><select data-chg="ncat" aria-label="Topic">${cats.map(([v, l]) => `<option value="${v}" ${S.ncat === v ? 'selected' : ''}>${l}</option>`).join('')}</select></div>` +
      (list.length ? `<div class="nl">${list.map(n => noteRow(n, true)).join('')}</div>` : `<div class="c empty">No alerts match these filters.</div>`);
  },
  logs: () => {
    const L = [['09:41:02','info','gateway','GET /v1/sys/utilization 200 in 4 ms'],['09:40:58','warn','suricata','Rule set is 2 days old, run update'],['09:40:13','info','app-management','jellyfin: container healthy'],['09:39:47','error','fail2ban','Ban 203.0.113.7 after 5 failed SSH logins'],['09:38:20','info','storage-service','SMART poll finished for 3 drives'],['09:36:02','warn','storage-service','sdb: 8 reallocated sectors'],['09:35:10','info','user-service','admin signed in from 192.168.1.44']];
    const col = { info:'var(--wa)', warn:'var(--wy)', error:'var(--wr)' }, list = L.filter(l => S.llev === 'all' || l[1] === S.llev);
    const tabs = `<div class="tabs">${[['system','System logs'],['apps','App logs'],['term','Terminal']].map(([i, l]) => `<button class="${S.ltab === i ? 'on' : ''}" data-act="ltab" data-arg="${i}">${l}</button>`).join('')}</div>`;
    const body = S.ltab === 'term' ? `<div class="c" style="flex:1;display:flex;flex-direction:column;gap:6px"><div class="row"><span class="pill wa">▲ Owner and admins only</span><span class="sp" style="color:var(--wm)">Every session is written to the audit log.</span></div><pre class="logv">admin@home-nas:~$ df -h /DATA\nFilesystem      Size  Used Avail Use% Mounted on\nmergerfs        7.2T  5.6T  1.6T  78% /DATA\nadmin@home-nas:~$ <span style="background:var(--wt);color:var(--wb)"> </span></pre></div>`
      : `<div class="tbar">${chips([['all','All levels'],['error','Errors'],['warn','Warnings'],['info','Info']], S.llev, 'llev')}<span class="sp"></span><select aria-label="Source"><option>${S.ltab === 'apps' ? 'All apps' : 'All services'}</option><option>${S.ltab === 'apps' ? 'jellyfin' : 'gateway'}</option></select><span class="pill ok">● Live</span>${btn('Pause')}${btn('Download','', 'data-act="toast" data-arg="Log file download started"')}${btn('Full screen','', 'data-act="toast" data-arg="The log fills the window. Esc returns."')}</div>
      <div class="c" style="flex:1;display:flex;min-height:120px"><pre class="logv">${list.map(l => `${l[0]} <b style="color:${col[l[1]]}">${l[1].toUpperCase().padEnd(5)}</b> ${S.ltab === 'apps' ? 'jellyfin' : l[2]}  ${esc(l[3])}`).join('\n') || 'No lines at this level.'}</pre></div>`;
    return title('Logs', 'Service logs, app logs and a terminal') + tabs + body;
  },
  security: () => title('Security', 'Suricata and fail2ban · last 7 days', `<span class="pill er">! 12 high</span><span class="pill wa">▲ 48 medium</span>`) +
    card('Attack map', `<svg viewBox="0 0 400 150" style="width:100%;height:${isP() ? 120 : 170}px;display:block">${(() => { const r = seeded(4); let o = ''; for (let i = 0; i < 260; i++) { const x = r() * 400, y = 20 + r() * 110; if (Math.sin(x / 40) + Math.cos(y / 30) > .2) o += `<circle cx="${x.toFixed(0)}" cy="${y.toFixed(0)}" r="1.2" style="fill:var(--wl2)"/>`; } return o + [[60,50],[120,90],[300,40],[340,100],[210,120]].map(([x, y]) => `<path d="M${x} ${y} Q${(x + 250) / 2} 10 250 70" fill="none" style="stroke:var(--wr)" stroke-width="1" opacity=".8"/><circle cx="${x}" cy="${y}" r="3" style="fill:var(--wr)"/>`).join('') + '<circle cx="250" cy="70" r="5" style="fill:var(--wa)"/>'; })()}</svg>`, 'last 7 days') +
    `<div class="c"><table><thead><tr><th>Source</th><th>Signature</th><th>Hits</th>${isP() ? '' : '<th></th>'}</tr></thead><tbody>${[['203.0.113.7','SSH brute force',412],['198.51.100.23','SMB scan',96],['192.0.2.55','HTTP path traversal',31]].map(r => `<tr><td>${r[0]}</td><td>${r[1]}</td><td>${r[2]}</td>${isP() ? '' : `<td>${btn('Block','dan','data-act="toast" data-arg="Blocked ' + r[0] + ' · written to the audit log"')}</td>`}</tr>`).join('')}</tbody></table></div>`,
  network: () => title('Network', 'Interfaces, ZeroTier and Samba') + `<div class="g" style="${gc(3,2,1)}">${card('Interfaces', [['eth0','192.168.1.100','1 Gb/s'],['eth1','—','down'],['zt0','10.147.17.5','ZeroTier']].map(r => `<div class="row" style="justify-content:space-between"><span>${r[0]}</span><span>${r[1]}</span><span class="pill ${r[2] === 'down' ? 'mu' : 'ok'}">${r[2]}</span></div>`).join(''))}${card('Samba connections', '<div style="font-size:22px;font-weight:700">4</div><p style="margin:0;color:var(--wm)">Priya (Windows), Arjun (iPad), TV, Admin</p>')}${card('Open ports', kv('80, 443', '<span class="pill ok">✓ gateway</span>') + kv('8096', '<span class="pill wa">▲ exposed: Jellyfin</span>'))}</div>`,
  store: () => {
    const cats = ['All','Media','Photos','Home','Security','Tools'], inst = APPS.map(a => a[0]), sq = S.sq.toLowerCase(), list = STORE.filter(a => (S.scat === 'All' || a[2] === S.scat) && (a[0] + ' ' + a[3]).toLowerCase().includes(sq));
    const feat = S.gen.rec && !sq && S.scat === 'All' ? `<div class="g" style="${gc(2,2,1)}">${[STORE[1], STORE[3]].map(a => `<div class="c"><div class="row" style="flex-wrap:nowrap"><span class="appi" style="background:${a[1]};width:44px;height:44px;font-size:17px">${a[0][0]}</span><div class="sp"><span class="pill vi">Recommended</span><div style="font-size:14px;font-weight:650;margin-top:2px">${a[0]}</div><div style="color:var(--wt2)">${a[3]}</div></div>${inst.includes(a[0]) ? '<span class="pill ok">✓ Installed</span>' : btn('Install','pri', `data-act="install" data-arg="${a[0]}"`)}</div></div>`).join('')}</div>` : '';
    const tabs = `<div class="tabs">${[['apps','Apps'],['sources','Sources']].map(([i, l]) => `<button class="${S.stor === i ? 'on' : ''}" data-act="stor" data-arg="${i}">${l}</button>`).join('')}</div>`;
    const apps = feat + `<div class="tbar">${chips(cats.map(c => [c, c]), S.scat, 'scat')}<span class="sp"></span><input id="w-sq" data-in="sq" placeholder="Search apps" value="${esc(S.sq)}" aria-label="Search apps" style="width:150px"></div>` + (list.length ? '' : '<div class="c empty">No app matches. Try another word or category.</div>') + `<div class="g" style="${gc(4,3,1)}">${list.map(a => `<div class="c" style="display:grid;gap:6px;align-content:start"><div class="row" style="flex-wrap:nowrap"><span class="appi" style="background:${a[1]}">${a[0][0]}</span><div class="sp"><b>${a[0]}</b><div style="color:var(--wm);font-size:10px">${a[2]}</div></div></div><span style="color:var(--wt2)">${a[3]}</span><div class="row"><span class="pill mu" title="Licence">${a[4]}</span><span class="sp"></span>${inst.includes(a[0]) ? '<span class="pill ok">✓ Installed</span>' : btn('Install','pri', `data-act="install" data-arg="${a[0]}"`)}</div></div>`).join('')}</div>`;
    const sources = card('App sources', ['6DAiNAS official · 142 apps','CasaOS community · 310 apps','BigBear · 180 apps'].map(t => kv(t, '<span class="pill ok">✓ Synced</span>')).join('') + `<div class="row" style="margin-top:6px">${btn('Add a source','', 'data-act="toast" data-arg="Paste the URL of an app store"')}</div>`);
    return title('App Store', 'Free and open-source apps. No account and no payment.', btn('Local AI models are in Marketplace','', 'data-act="mtab" data-arg="ai"') + `<span class="pill ok">Free · open source</span>`) + tabs + (S.stor === 'sources' ? sources : apps);
  },
  marketplace: () => {
    const lim = devLimit(), used = S.devs.length, best = bestLocal(), route = aiRoute(), price = '<span class="price">Price not set</span>';
    const strip = `<div class="c"><div class="row"><div class="sp"><b>Your plan: ${PNAME[S.plan]}</b><div style="color:var(--wm)">${S.plan === 'free' ? 'No payment method on file.' : 'Renews on 9 Jan 2027. Cancel any time in Purchases.'}</div></div><div style="min-width:190px">${kv('6D AI answers with', route === 'cloud' ? CLOUDM[S.plan] : LMOD[best][1])}${kv('Sync devices', `${used} of ${lim === Infinity ? 'unlimited' : lim}`)}</div><span class="pill mu">Prices are placeholders</span></div></div>`;
    const tabs = `<div class="tabs" style="overflow-x:auto">${[['ai','6D AI'],['addons','Add-ons'],['devices','Device apps'],['purchases','Purchases']].map(([i, l]) => `<button class="${S.mtab === i ? 'on' : ''}" data-act="mtab" data-arg="${i}" style="flex:none">${l}</button>`).join('')}</div>`;
    const local = card('Local AI · runs on this NAS', `<p class="hint" style="margin-bottom:4px">This NAS has 8 cores, 32 GB of RAM and no GPU. Local models are free, and nothing leaves the NAS.</p>` + ['lite','std','full'].map(id => { const m = LMOD[id], has = S.lmods.includes(id);
      return `<div class="kv"><span><b>${m[0]}</b> <span style="color:var(--wm)">· ${m[1]} · ${m[2]} · needs ${m[3]}</span></span>${has ? `<span class="pill ok">✓ Installed${id === best && route === 'local' ? ' · in use' : ''}</span>` : id === 'full' ? '<span class="pill wa">▲ This NAS has no GPU</span>' : `<span class="row"><span class="price">Free</span>${btn('Add','pri', `data-act="buy" data-arg="local:${id}"`)}</span>`}</div>`; }).join(''), 'free');
    const plans = `<div class="row"><b class="sp" style="font-size:13px">6D AI NAS plan · answers from ai.6dainas.cloud</b><span style="color:var(--wm)">A bigger model than this NAS can run, with more devices and users.</span></div>
      <div class="g" style="${gc(4,2,1)}">${PLANS.map(([id, n, model, f]) => `<div class="c plan ${S.plan === id ? 'on' : ''}"><div class="row"><b class="sp" style="font-size:14px">${n}</b>${S.plan === id ? '<span class="pill ok">✓ Current</span>' : ''}</div>${id === 'free' ? '<span class="price">Free</span>' : price}<span class="pill vi" style="justify-self:start">${model}</span><ul>${f.map(x => `<li>${x}</li>`).join('')}</ul>${S.plan === id ? '' : btn(PRANK[id] > PRANK[S.plan] ? 'Get ' + n : 'Switch to ' + n, PRANK[id] > PRANK[S.plan] ? 'pri' : '', `data-act="buy" data-arg="plan:${id}"`)}</div>`).join('')}</div>
      <div class="row"><span class="sp" style="color:var(--wm)">Buying a plan does not move 6D AI to the cloud by itself. You choose where it runs.</span>${btn('Settings › 6D AI','', 'data-act="stab" data-arg="ai"')}</div>`;
    const addons = `<div class="g" style="${gc(3,2,1)}">${ADDONS.map(a => `<div class="c plan"><div class="row"><b class="sp">${a[1]}</b>${hasAddon(a) ? '<span class="pill ok">✓ Active</span>' : ''}</div><span style="color:var(--wt2)">${a[2]}</span><div class="row">${a[3] ? `<span class="pill vi">Included in ${PNAME[a[3]]}${a[3] === 'max' ? '' : ' and up'}</span>` : '<span class="pill mu">Monthly add-on</span>'}<span class="sp"></span>${hasAddon(a) ? '' : price + btn('Add','pri', `data-act="buy" data-arg="addon:${a[0]}"`)}</div></div>`).join('')}</div>`;
    const plat = [['Windows','Sync folders, mount the NAS as a drive, tray status'],['Linux','Sync folders, mount the NAS, top-bar indicator'],['Android','Photo backup, file sync, push notifications'],['iPhone and iPad','Photo backup, Files app, push notifications']];
    const devices = `<div class="g" style="${gc(2,2,1)}">${card('Devices that sync with this NAS', S.devs.map((d, i) => `<div class="kv"><span><b>${esc(d[0])}</b> <span style="color:var(--wm)">· ${d[1]} · last sync ${d[2]}</span></span>${btn('Remove','dan', `data-act="devrm" data-arg="${i}"`)}</div>`).join('') + `<div class="row" style="margin-top:8px">${btn('Add a device','pri','data-act="devadd"')}<span style="color:var(--wm)">${used} of ${lim === Infinity ? 'unlimited' : lim} used on ${PNAME[S.plan]}</span></div>`, `${used} paired`)}
      ${card('Get the apps', plat.map(([n, d]) => kv(`<b>${n}</b><div style="color:var(--wm)">${d}</div>`, btn('Get', '', `data-act="toast" data-arg="${n} app: download link and pairing QR"`))).join(''), 'free to install')}</div>`;
    const bought = [...(S.plan === 'free' ? [] : [[PNAME[S.plan] + ' plan · ' + CLOUDM[S.plan],'6D AI NAS plan','Renews 9 Jan 2027',1]]), ...ADDONS.filter(a => S.addons.includes(a[0])).map(a => [a[1],'Add-on','Renews 9 Jan 2027',1]), ...S.lmods.map(id => ['Local AI · ' + LMOD[id][0] + ' · ' + LMOD[id][1],'Local model','Free, on this NAS',0])];
    const purchases = `<div class="c" style="padding:4px"><table><thead><tr><th>Item</th><th>Type</th><th>Status</th><th></th></tr></thead><tbody>${bought.map(b => `<tr><td><b>${b[0]}</b></td><td>${b[1]}</td><td><span class="pill ok">✓ Active</span> ${b[2]}</td><td>${b[3] ? btn('Cancel','dan', 'data-act="toast" data-arg="Cancel opens your 6DAiNAS account. The item stays active until the renewal date."') : ''}</td></tr>`).join('')}</tbody></table></div><div class="row">${btn('Manage billing and invoices','', 'data-act="toast" data-arg="Opens account.6dainas.cloud in your browser"')}</div>`;
    return title('Marketplace', '6D AI, plans and add-ons from 6DAiNAS. Only the owner can buy.', btn('Restore purchases','', 'data-act="toast" data-arg="Licences re-checked with your 6DAiNAS account"')) + strip + tabs + (S.mtab === 'addons' ? addons : S.mtab === 'devices' ? devices : S.mtab === 'purchases' ? purchases : local + plans);
  },
  connect: () => title('Connect', 'Reach this NAS from anywhere') + card('Peers', `<svg viewBox="0 0 400 170" style="width:100%;height:${isP() ? 140 : 190}px;display:block"><circle cx="200" cy="85" r="26" style="fill:var(--inp);stroke:var(--wa)" stroke-width="2"/><text x="200" y="89" style="fill:var(--wt)" font-size="11" text-anchor="middle">NAS</text>${[[60,40,'Pixel 8'],[340,40,'iPhone'],[60,135,'Laptop'],[340,135,'Office NAS']].map(([x, y, t]) => `<line x1="200" y1="85" x2="${x}" y2="${y}" style="stroke:var(--wg)" stroke-dasharray="4 4"/><circle cx="${x}" cy="${y}" r="16" style="fill:var(--inp);stroke:var(--wg)"/><text x="${x}" y="${y + 30}" style="fill:var(--wt2)" font-size="10" text-anchor="middle">${t}</text>`).join('')}</svg>`, '4 online') + `<div class="g" style="${gc(2,2,1)}">${card('Remote access', kv('Relay', '<span class="pill ok">✓ on</span>') + kv('Direct P2P when possible', '<span class="pill ok">✓ on</span>') + `<p style="margin:6px 0 0;color:var(--wm)">Mail, cloud copy and more devices are add-ons in ${`<button class="btn" data-go="marketplace">Marketplace</button>`}</p>`)}${card('Pair a device', `<div class="row" style="flex-wrap:nowrap">${qr('pair')}<span style="flex:1">Scan with the 6DAiNAS app on a phone or tablet. The code changes every 5 minutes.</span></div>`)}</div>` + card('Your own address', kv('Custom domain', '<span class="pill mu">Planned</span>') + kv('Cloudflare Tunnel', '<span class="pill mu">Planned</span>'), 'not built yet'),
  settings: () => {
    const tabs = `<div class="tabs" style="overflow-x:auto">${[['profile','Profile and sign-in'],['general','General'],['appearance','Appearance'],['notify','Notifications'],['ai','6D AI'],['system','System']].map(([i, l]) => `<button class="${S.stab === i ? 'on' : ''}" data-act="stab" data-arg="${i}" style="flex:none">${l}</button>`).join('')}</div>`;
    const profile = `<div class="g" style="${gc(2,2,1)}">${card('Profile', '<div class="row">' + av('Admin') + '<div class="sp">Admin<br><span style="color:var(--wm)">admin@home.lan · Owner</span></div>' + btn('Edit') + '</div>')}${card('Sign-in and security', kv('Password', btn('Change')) + kv('Two-factor sign-in (TOTP)', '<span class="pill ok">✓ on</span>') + kv('Signed-in devices', btn('Review','', 'data-go="sessions"')))}</div>`;
    const rng = (k, l, min, max, unit, val, dis) => `<label class="rng"><span>${l}</span><output id="rv-${k}">${val}${unit}</output><input type="range" data-rng="${k}" data-unit="${unit}" min="${min}" max="${max}" step="1" value="${val}" ${dis ? 'disabled' : ''} aria-label="${l}"></label>`;
    const solid = S.glass === 'off', goff = S.glow === 'off', ownCol = S.gcol !== 'theme' && !GCOLS.some(c => c[0] === S.gcol);
    const appearance = card('Theme', `<div class="ths">${THEMES.map(([id, n, d]) => `<button class="th ${S.th === id ? 'on' : ''}" data-act="th" data-arg="${id}" aria-pressed="${S.th === id}"><span class="pv" data-th="${id}"><i></i><u></u><b></b></span><b>${n}</b><small>${d}</small>${S.th === id ? '<span class="pill ok" style="justify-self:start">✓ In use</span>' : ''}</button>`).join('')}</div>`, 'saved to your account') +
      card('Background', `<div class="wps">${WALLS.map(([id, n]) => `<button class="th ${S.wp === id ? 'on' : ''}" data-act="wp" data-arg="${id}" aria-pressed="${S.wp === id}"><span class="wpv" data-wp="${id}"></span><b>${id === 'black' && S.th === 'day' ? 'Plain white' : n}</b><small>${id === 'black' ? 'Default' : id === 'gray' ? 'Plain' : 'Wallpaper'}</small></button>`).join('')}</div><div class="row" style="margin-top:8px">${btn('Upload your own image','', 'data-act="toast" data-arg="Pick a JPG, PNG or WebP. It is kept on this NAS for your account only."')}<span class="sp" style="color:var(--wm)">Plain backgrounds are the easiest to read. Wallpapers take their colours from the theme.</span></div>`, '2 plain · 5 wallpapers') +
      `<div class="g" style="${gc(2,2,1)}">${card('Glass', `<div class="row">${segc([['full','Full'],['reduced','Reduced'],['off','Solid']], S.glass, 'glass')}${S.glass === 'custom' ? '<span class="pill mu">Custom</span>' : ''}</div>${rng('blur','Glass blur',0,40,' px', solid ? 0 : S.blur, solid)}${rng('gop','Glass opacity',2,90,'%', gopNow(), solid)}${rng('rad','Corner radius',2,26,' px', S.rad)}<p class="hint" style="margin-top:8px">Solid turns transparency off: the easiest to read, and what the system setting for reduced transparency selects. Opacity returns to the theme's own level when you change theme.</p>`, 'blur · opacity · corners')}
      ${card('Edge glow', `<div class="row">${segc([['on','On'],['off','Off']], S.glow, 'glow')}</div>${rng('gint','Glow strength',0,100,'%', S.gint, goff)}<div class="fld" style="margin-top:8px"><span>Pattern</span><div class="row">${segc([['corners','Corners'],['rim','Full rim'],['top','Top light'],['pulse','Pulse']], S.gpat, 'gpat')}</div></div><div class="fld" style="margin-top:8px"><span>Colour</span><div class="row" style="gap:7px">${GCOLS.map(([v, l]) => `<button class="sw ${S.gcol === v ? 'on' : ''}" data-act="gcol" data-arg="${v}" title="${l}" aria-label="${l}" aria-pressed="${S.gcol === v}" style="${v === 'theme' ? '' : 'background:' + v}">${v === 'theme' ? 'Auto' : ''}</button>`).join('')}<label class="sw pick ${ownCol ? 'on' : ''}" title="Pick any colour"><input type="color" id="w-gcol" value="${ownCol ? S.gcol : '#ff9ecb'}" aria-label="Pick any glow colour"></label></div></div>`, 'strength · pattern · colour')}</div>
      <div class="g" style="${gc(3,3,1)}">${card('Sidebar', `<div class="row">${segc([['open','Expanded'],['mini','Icons only']], sbMini() ? 'mini' : 'open', 'sbset')}</div><p class="hint" style="margin-top:6px">Tablets start with icons only. Phones use the tab bar.</p>`)}${card('Text size', `<div class="row">${segc([['s','Small'],['m','Default'],['l','Large']], S.tsz, 'tsz')}</div><p class="hint" style="margin-top:6px">Scales the page content, not the sidebar.</p>`)}${card('Motion', `<div class="row">${segc([['on','On'],['off','Reduced']], S.mo, 'mo')}</div><p class="hint" style="margin-top:6px">Reduced stops the sidebar animation and the glow pulse.</p>`)}</div>
      <div class="row">${btn('Reset appearance','', 'data-act="lookreset"')}<span class="sp" style="color:var(--wm)">Everything on this page is saved to your account and follows you to your other devices.</span></div>`;
    const cats = ['Security','Storage and drives','Apps and updates','Access requests and users','Backup and sync','System'], chan = ['In-app','Email','Phone push','Desktop app'];
    const notify = `<div class="c" style="padding:4px;overflow-x:auto"><table class="mtx"><thead><tr><th>Tell me about</th>${chan.map(c => `<th style="text-align:center">${c}</th>`).join('')}</tr></thead><tbody>${cats.map((c, i) => `<tr><td>${c}</td>${chan.map((ch, j) => `<td><input type="checkbox" data-act="npref" data-arg="${i},${j}" ${S.nprefs[i][j] ? 'checked' : ''} ${j === 0 ? 'disabled' : ''} aria-label="${c} by ${ch}"></td>`).join('')}</tr>`).join('')}</tbody></table></div>
      <div class="g" style="${gc(2,2,1)}">${card('Delivery rules', kv('Email and push start at', `<select aria-label="Minimum level"><option>Warning</option><option>Critical only</option><option>Everything</option></select>`) + kv('Quiet hours 22:00 to 07:00', `<label class="chk"><input type="checkbox" checked aria-label="Quiet hours"> on</label>`) + kv('Daily summary at 08:00', `<label class="chk"><input type="checkbox" aria-label="Daily summary"> off</label>`) + `<p style="margin:6px 0 0;color:var(--wm)">Critical alerts always come through, even in quiet hours.</p>`)}
      ${card('Channels', kv('In-app', '<span class="pill ok">✓ Always on</span>') + kv('Email', `<span class="pill wa">▲ SMTP not set up</span> ${btn('Set up','', 'data-act="toast" data-arg="SMTP: server, port, sender address, then a test mail"')}`) + kv('Phone push', '<span class="pill ok">✓ 2 phones paired</span>') + kv('Desktop app', '<span class="pill ok">✓ Admin-PC</span>') + `<div class="row" style="margin-top:6px">${btn('Send a test notification','pri','data-act="ntest"')}</div>`)}</div>`;
    const d = S.aid || { mode:S.aimode, fb:S.aifb }, dirty = d.mode !== S.aimode || d.fb !== S.aifb, best = LMOD[bestLocal()], hasPlan = S.plan !== 'free', route = aiRoute(), q = CLOUDQ[S.plan];
    const opt = (id, name, where, note) => `<button class="opt ${d.mode === id ? 'on' : ''}" role="radio" aria-checked="${d.mode === id}" data-act="aipick" data-arg="${id}"><span class="row"><span class="rd"></span><b class="sp">${name}</b>${S.aimode === id && !dirty ? '<span class="pill ok">✓ In use</span>' : ''}</span><span>${where}</span><small>${note}</small></button>`;
    const ai = card('Where 6D AI runs', `<div class="g" role="radiogroup" aria-label="Where 6D AI runs" style="${gc(2,2,1)}">${opt('local','Local AI', `On this NAS · ${best[1]}`, 'Free. Nothing leaves the NAS. Answers are simpler.')}${opt('cloud','6D AI NAS plan', hasPlan ? `ai.6dainas.cloud · ${CLOUDM[S.plan]}` : 'ai.6dainas.cloud', hasPlan ? `${PNAME[S.plan]} plan, ${q[0]}. Prompts go to the hosted model. Your files stay here.` : 'Needs Plus or higher. Get a plan in Marketplace first.')}</div>
      <label class="chk" style="margin-top:9px"><input type="checkbox" data-act="aifb" ${d.fb ? 'checked' : ''} ${d.mode === 'cloud' ? '' : 'disabled'} aria-label="Fall back to Local AI"> If the cloud cannot be reached or the monthly messages run out, answer with Local AI</label>
      <div class="row" style="margin-top:9px">${btn('Save','pri', `data-act="aisave" ${dirty ? '' : 'disabled'}`)}${btn('Discard','', `data-act="aidisc" ${dirty ? '' : 'disabled'}`)}<span class="sp" style="color:var(--wm)">${dirty ? 'Not saved yet. The router keeps the old setting until you save.' : 'Saved.'}</span>${hasPlan ? '' : btn('See plans','', 'data-act="mtab" data-arg="ai"')}</div>`, 'owner and admins') +
      `<div class="g" style="${gc(2,2,1)}">${card('AI access router', `<div class="route"><span class="nd on">6D AI</span><span>→</span><span class="nd on">Router</span><span>→</span><span class="nd ${route === 'local' ? 'on' : 'off'}">Local AI</span><span class="nd ${route === 'cloud' ? 'on' : 'off'}">ai.6dainas.cloud</span></div>` + kv('Sends requests to', route === 'cloud' ? `ai.6dainas.cloud · ${CLOUDM[S.plan]}` : `Local AI · ${best[1]}`) + kv('If that fails', route === 'cloud' ? (S.aifb ? `Local AI · ${best[1]}` : 'Shows the error and a retry button') : 'Shows the error and a retry button') + (hasPlan ? kv('Cloud messages this month', `${q[1]} of ${q[0].replace(' a month', '')}`) + meter(q[1] / q[2] * 100) : kv('Cloud messages this month', 'No plan')), 'follows the saved choice')}
      ${card('Local models and plan', S.lmods.map(id => kv(`${LMOD[id][0]} · ${LMOD[id][1]}`, `<span class="pill ok">✓ Installed</span>`)).join('') + kv('6D AI NAS plan', PNAME[S.plan]) + `<div class="row" style="margin-top:6px">${btn('Add a model or a plan','', 'data-act="mtab" data-arg="ai"')}</div>`)}</div>`;
    const tog = (k, on, act = 'gent') => `<label class="chk"><input type="checkbox" data-act="${act}" data-arg="${k}" ${on ? 'checked' : ''} aria-label="${k}"> ${on ? 'on' : 'off'}</label>`;
    const general = `<div class="g" style="${gc(2,2,1)}">${card('Language and region', kv('Language', `<select aria-label="Language">${['English','தமிழ்','हिन्दी','Deutsch','Français','日本語'].map(l => `<option ${S.gen.lang === l ? 'selected' : ''}>${l}</option>`).join('')}</select>`) + kv('Clock', `<select aria-label="Clock"><option>24-hour</option><option>12-hour</option></select>`))}
      ${card('Access', kv('Web port', `<span class="row"><code>${S.gen.port}</code>${btn('Change','', 'data-act="toast" data-arg="Change the web port: this page reloads on the new port"')}</span>`) + kv('Mount USB drives when they are plugged in', tog('usb', S.gen.usb)))}
      ${card('Home', kv('Show recommended apps in the App Store', tog('rec', S.gen.rec)) + kv('Show the notice card in the sidebar', tog('news', S.gen.news)))}
      ${card('Dashboard cards', [['attention','Needs attention'],['storage','Main storage pool'],['health','System health'],['apps','Favourite apps'],['activity','Recent activity']].map(([k, l]) => kv(l, tog(k, S.dcards[k], 'dcard'))).join(''), 'show or hide')}</div>`;
    const system = `<div class="g" style="${gc(2,2,1)}">${card('Updates', (S.sysup ? kv(`6DAiNAS-OS ${S.sysver} is installed`, `<span class="pill in">↑ ${S.sysup} is ready</span>`) + `<div class="row" style="margin:6px 0">${btn('Update now','pri','data-act="sysupd"')}${btn('What is new','', 'data-act="news"')}</div>` : kv(`6DAiNAS-OS ${S.sysver} · Stable channel`, '<span class="pill ok">✓ Up to date</span>') + `<div class="row" style="margin:6px 0">${btn('Check now','', 'data-act="toast" data-arg="You are on the latest version"')}</div>`) + kv('Install updates by themselves', `<select aria-label="Automatic updates"><option>Off</option><option>Security fixes only</option><option>Everything</option></select>`) + kv('Signed releases only', '<span class="pill ok">✓ on</span>'), S.sysup ? '1 update' : '')}
      ${card('Power', `<p class="hint" style="margin-bottom:8px">Both stop every app and sign everyone out. Shut down needs someone at the NAS to switch it on again.</p><div class="row">${btn('Restart','', 'data-act="pwr" data-arg="restart"')}${btn('Shut down','dan','data-act="pwr" data-arg="off"')}</div>`, 'owner and admins')}
      ${card('Pair a device', `<div class="row" style="flex-wrap:nowrap">${qr('pair2')}<span style="flex:1">Desktop and mobile apps scan or type this code.</span>${btn('Pair','', 'data-go="' + (nativeP() ? 'pair' : 'connect') + '"')}</div>`)}
      ${card('Administration', `<p style="margin:0 0 6px;color:var(--wt2)">${S.users.length} users · ${S.invites.filter(i => i.s === 'pending').length} pending invitations</p><div class="row">${btn('Admin console','pri','data-go="admin"')}${btn('Invite user','','data-act="newinv"')}</div>`)}</div>
      ${card('About', kv('Device', 'Home-NAS · 192.168.1.100') + kv('Version', `6DAiNAS-OS ${S.sysver}`) + `<div class="row" style="margin-top:6px">${['Documentation','Community','Source code','Report a problem'].map(l => btn(l, '', `data-act="toast" data-arg="${l} opens in a new tab"`)).join('')}</div>`)}`;
    return title('Settings', 'Your account, how the app looks and what it tells you', S.stab === 'appearance' ? btn('Reset appearance','', 'data-act="lookreset"') : '') + tabs + ({ profile, general, appearance, notify, ai, system })[S.stab];
  },
  admin: () => {
    const act = S.users.filter(u => u.s === 'active').length, pend = S.invites.filter(i => i.s === 'pending').length;
    return title('Admin console', 'People, access and activity on Home-NAS', btn('Invite user','pri','data-act="newinv"')) +
      `<div class="g" style="${gc(4,4,2)}">${kpi('Users', S.users.length, act + ' active', 21)}${kpi('Pending invites', pend, 'oldest 6 d left', 22, 'var(--wy)')}${kpi('Signed-in devices', S.sessions.length, 'across 5 users', 23, 'var(--wg)')}${kpi('Storage allocated', '2.0 TB', '759 GB used', 24, 'var(--wv)')}</div>
      <div class="g" style="${gc(2,2,1)}">${card('Recent activity', S.audit.slice(0, 5).map(a => `<div class="row" style="justify-content:space-between;padding:2px 0"><span>${esc(a[1])} · ${esc(a[2])}</span><span style="color:var(--wm)">${esc(a[0])}</span></div>`).join(''), `<button class="btn" data-go="audit">All</button>`)}
      ${card('Needs attention', `<div class="row" style="justify-content:space-between;padding:3px 0"><span>Karthik S suspended 21 days</span>${btn('Review','', 'data-go="users"')}</div><div class="row" style="justify-content:space-between;padding:3px 0"><span>2 members without 2FA</span>${btn('Remind','', 'data-act="toast" data-arg="Reminder sent to 2 members"')}</div><div class="row" style="justify-content:space-between;padding:3px 0"><span>SMTP not set: invites are links only</span>${btn('Set up')}</div><div class="row" style="justify-content:space-between;padding:3px 0"><span>Only 1 owner</span>${btn('Roles','', 'data-go="roles"')}</div>`)}</div>
      ${card('Storage per user', S.users.filter(u => u.q[1]).map(u => `<div class="row" style="justify-content:space-between"><span>${esc(u.n)}</span><span>${u.q[0]} of ${u.q[1]} GB</span></div>${meter(u.q[0] / u.q[1] * 100, 'var(--wv)')}`).join(''))}`;
  },
  users: () => {
    const q = S.q.toLowerCase();
    const list = S.users.filter(u => (S.rf === 'all' || u.r === S.rf) && (S.sf === 'all' || u.s === S.sf) && (u.n + ' ' + u.e).toLowerCase().includes(q));
    const tb = `<div class="tbar"><input id="w-q" data-in="q" placeholder="Search name or email" value="${esc(S.q)}" style="flex:1;min-width:120px" aria-label="Search users">
      <select data-chg="rf" aria-label="Role filter"><option value="all">All roles</option>${E.roles.map(r => `<option value="${r}" ${S.rf === r ? 'selected' : ''}>${ROLE[r]}</option>`).join('')}</select>
      <select data-chg="sf" aria-label="Status filter">${['all','active','suspended'].map(s => `<option value="${s}" ${S.sf === s ? 'selected' : ''}>${s === 'all' ? 'Any status' : s[0].toUpperCase() + s.slice(1)}</option>`).join('')}</select>${btn('Invite user','pri','data-act="newinv"')}</div>`;
    const roleSel = u => u.r === 'owner' ? `<span class="pill vi">Owner</span>` : `<select data-chg="role" data-id="${u.id}" aria-label="Role for ${esc(u.n)}">${['admin','member','guest'].map(r => `<option value="${r}" ${u.r === r ? 'selected' : ''}>${ROLE[r]}</option>`).join('')}</select>`;
    const st = u => `<span class="pill ${u.s === 'active' ? 'ok' : 'er'}">${u.s}</span>`;
    if (!list.length) return title('Users', `${S.users.length} people`) + tb + `<div class="c ctr" style="flex:0"><b>No users match</b><span style="color:var(--wm)">Try another name, role or status.</span>${btn('Clear filters','', 'data-act="clearf"')}</div>`;
    const body = isP() ? `<div class="list">${list.map(u => `<div class="li" data-act="drawer" data-arg="${u.id}">${av(u.n)}<div class="sp">${esc(u.n)}<small>${esc(u.e)} · ${u.last}</small></div><span class="pill ${RPILL[u.r]}">${ROLE[u.r]}</span>${u.s === 'suspended' ? st(u) : ''}</div>`).join('')}</div>`
      : `<div class="c" style="padding:4px"><table><thead><tr><th>User</th><th>Role</th><th>Status</th><th>2FA</th><th>Last active</th>${S.dev === 'tablet' ? '' : '<th>Storage</th>'}<th></th></tr></thead><tbody>${list.map(u => `<tr class="cl" data-act="drawer" data-arg="${u.id}"><td><div class="who">${av(u.n)}<div>${esc(u.n)}<small>${esc(u.e)}</small></div></div></td><td>${roleSel(u)}</td><td>${st(u)}</td><td>${u.mfa ? '<span class="pill ok">on</span>' : '<span class="pill wa">off</span>'}</td><td>${u.last}</td>${S.dev === 'tablet' ? '' : `<td style="min-width:90px">${u.q[1] ? `${u.q[0]} / ${u.q[1]} GB${meter(u.q[0] / u.q[1] * 100, 'var(--wv)')}` : '<span style="color:var(--wm)">no quota</span>'}</td>`}<td>${u.r === 'owner' ? '' : btn(u.s === 'active' ? 'Suspend' : 'Reactivate', u.s === 'active' ? 'dan' : '', `data-act="susp" data-arg="${u.id}"`)}</td></tr>`).join('')}</tbody></table></div>`;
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
      `<div class="c" style="padding:4px"><table><thead><tr><th>Time</th><th>Actor</th><th>Action</th>${isP() ? '' : '<th>Detail</th>'}</tr></thead><tbody>${list.map(a => `<tr><td style="white-space:nowrap">${esc(a[0])}</td><td>${esc(a[1])}</td><td><span class="pill ${a[2].startsWith('security') ? 'er' : a[2].startsWith('invite') ? 'in' : 'mu'}">${esc(a[2])}</span>${isP() ? `<div style="color:var(--wm)">${esc(a[3])}</div>` : ''}</td>${isP() ? '' : `<td>${esc(a[3])}</td>`}</tr>`).join('') || '<tr><td colspan="4">No events for this filter.</td></tr>'}</tbody></table></div>`;
  },
  sessions: () => title('Devices & sessions', `${S.sessions.length} signed in`, btn('Sign out all others','dan','data-act="revall"')) +
    `<div class="list">${S.sessions.map((s, i) => `<div class="li" style="cursor:default">${av(s[0])}<div class="sp">${esc(s[1])}<small>${esc(s[0])} · ${esc(s[2])} · ${esc(s[3])}</small></div>${s[4] ? '<span class="pill ok">this device</span>' : btn('Revoke','dan', `data-act="revoke-s" data-arg="${i}"`)}</div>`).join('')}</div>`,
  sync: () => {
    const win = S.plat === 'windows';
    return title('Sync & drive', 'Runs in the background from the ' + (win ? 'system tray' : 'top-bar indicator'), btn('Add folder pair','pri')) +
      `<div class="c" style="padding:4px"><table><thead><tr><th>On this computer</th><th>On the NAS</th><th>Status</th></tr></thead><tbody>${[[win ? 'C:\\Users\\Admin\\Documents' : '~/Documents','/DATA/Users/admin/Documents','ok','Up to date'],[win ? 'D:\\Camera' : '~/Pictures','/DATA/Photos/Admin','in','Syncing 214 files'],[win ? 'C:\\Users\\Admin\\Desktop' : '~/Desktop','/DATA/Users/admin/Desktop','wa','1 conflict copy']].map(r => `<tr><td class="mono">${r[0]}</td><td class="mono">${r[1]}</td><td><span class="pill ${r[2]}">${r[3]}</span></td></tr>`).join('')}</tbody></table></div>
      <div class="g" style="${gc(3,2,1)}">${card('Network drive', `<div style="font-size:20px;font-weight:700">${win ? 'Z:' : '~/6DAiNAS'}</div><p style="margin:0;color:var(--wm)">${win ? 'SMB on LAN, WebDAV via Connect' : 'gvfs SMB mount, WebDAV via Connect'}</p>`, 'mounted')}${card('Bandwidth', '<div class="row" style="justify-content:space-between"><span>Upload limit</span><span>20 MB/s</span></div><div class="row" style="justify-content:space-between"><span>Pause on metered</span><span class="pill ok">on</span></div>')}${card((win ? 'Tray' : 'Indicator') + ' menu', '<div>Open 6DAiNAS<br>Pause sync<br>Open Z: drive<br>Quit</div>')}</div>`;
  },
  backup: () => title('Photo backup', 'To /DATA/Users/priya/Camera') + `<div class="c ctr" style="flex:0"><svg viewBox="0 0 120 120" width="130" height="130"><circle cx="60" cy="60" r="50" fill="none" style="stroke:var(--trk)" stroke-width="10"/><circle cx="60" cy="60" r="50" fill="none" style="stroke:var(--wg)" stroke-width="10" stroke-dasharray="314" stroke-dashoffset="8" transform="rotate(-90 60 60)" stroke-linecap="round"/><text x="60" y="58" style="fill:var(--wt)" font-size="15" font-weight="700" text-anchor="middle">Up to date</text><text x="60" y="76" style="fill:var(--wm)" font-size="10" text-anchor="middle">12,480 photos</text></svg><span style="color:var(--wm)">1,106 videos · last run 07:12 on Wi-Fi</span></div>` +
    card('Rules', [['Wi-Fi only',1],['Only while charging',0],['Include videos',1],['Keep HEIC originals',1]].map(([t, on]) => `<label class="chk" style="justify-content:space-between;padding:4px 0"><span>${t}</span><input type="checkbox" ${on ? 'checked' : ''}></label>`).join('')) + card('Albums', ['Camera · 11,920','WhatsApp Images · 1,402','Screenshots · 264'].map(t => `<div style="padding:2px 0">${t}</div>`).join('')),
  more: () => title('More', 'Everything that is not on the tab bar') + `<div class="g" style="grid-template-columns:repeat(3,minmax(0,1fr))">${['storage','analytics','logs','security','network','connect','store','marketplace','backup','settings','admin'].filter(i => avail().some(s => s.id === i)).map(i => `<button class="tile" data-go="${i}">${ic(SC[i].icon).replace('<svg', '<svg width="22" height="22"')}<span>${LBL[i]}</span></button>`).join('')}</div>`,
  login: () => `<div class="ctr"><div class="c" style="width:min(320px,100%);display:grid;gap:9px;text-align:left;padding:18px"><div class="logo" style="font-size:16px"><i></i>6DAiNAS-OS</div><h4 style="margin:4px 0 0;font-size:18px">Sign in to Home-NAS</h4><span class="pill in" style="justify-self:start">6dainas.local · 192.168.1.100</span>
    <label class="fld"><span>Username</span><input value="admin" autocomplete="off"></label><div class="fld"><span>Password</span><div class="row" style="flex-wrap:nowrap"><input class="sp" type="${S.pwshow ? 'text' : 'password'}" value="sample-pass" aria-label="Password">${btn(S.pwshow ? 'Hide' : 'Show','', `data-act="pwshow" aria-pressed="${!!S.pwshow}"`)}</div></div>${btn('Sign in','pri','data-go="dashboard"')}
    ${nativeP() && bio() ? btn('Unlock with ' + bio(), '', 'data-go="dashboard"') : ''}${btn('I have an invitation','', 'data-go="accept"')}${nativeP() ? btn('Use another NAS','', 'data-go="pair"') : ''}</div></div>`,
  welcome: () => S.wstep ? `<div class="ctr"><div class="stepper"><i class="on"></i><i class="on"></i></div><div class="c" style="width:min(340px,100%);display:grid;gap:9px;text-align:left;padding:18px"><h4 style="margin:0;font-size:18px">Create the owner account</h4><p class="hint">This is the first account on this NAS. It can do everything, including adding other people.</p>
      <label class="fld"><span>Username</span><input value="admin" autocomplete="off"></label><div class="fld"><span>Password, at least 8 characters</span><div class="row" style="flex-wrap:nowrap"><input class="sp" type="${S.pwshow ? 'text' : 'password'}" value="sample-pass" aria-label="Password">${btn(S.pwshow ? 'Hide' : 'Show','', 'data-act="pwshow"')}</div></div><label class="fld"><span>Password again</span><input type="${S.pwshow ? 'text' : 'password'}" value="sample-pass"></label>
      <div class="row">${btn('Back','', 'data-act="wstep" data-arg="0"')}<span class="sp"></span>${btn('Create account','pri','data-act="wdone"')}</div></div></div>`
    : `<div class="ctr"><div class="stepper"><i class="on"></i><i></i></div><div class="logo" style="font-size:20px"><i style="width:28px;height:28px;border-radius:9px"></i>6DAiNAS-OS</div><h4 style="margin:0;font-size:24px">Welcome to your NAS</h4><p style="margin:0;color:var(--wt2);max-width:300px">Nobody has set this device up yet. It takes one step: create the owner account.</p>${btn('Get started','pri','data-act="wstep" data-arg="1"')}</div>`,
  pair: () => `<div class="ctr"><div class="stepper"><i class="on"></i><i></i><i></i></div><h4 style="margin:0;font-size:20px">Find your NAS</h4><p style="margin:0;color:var(--wm)">Searching this network for 6DAiNAS-OS…</p>
    <div class="list" style="width:min(340px,100%);text-align:left">${[['Home-NAS','192.168.1.100 · v2.0 · ready'],['Studio-NAS','10.0.0.12 · v2.0 · needs setup']].map(([n, d]) => `<div class="li" data-go="login"><span class="appi" style="background:var(--trk);width:30px;height:30px">${ic('device')}</span><div class="sp">${n}<small>${d}</small></div>›</div>`).join('')}</div>
    <div class="row" style="justify-content:center">${S.plat === 'android' || S.plat === 'ios' ? btn('Scan QR code','pri','data-act="toast" data-arg="Camera opens: scan Settings › Pair a device"') : ''}${btn('Enter address')}</div></div>`,
  accept: () => {
    const st = S.step;
    const head = `<div class="stepper">${[0,1,2].map(i => `<i class="${i <= st ? 'on' : ''}"></i>`).join('')}</div>`;
    const box = inner => `<div class="ctr">${head}<div class="c" style="width:min(360px,100%);display:grid;gap:9px;text-align:left;padding:16px">${inner}</div></div>`;
    if (st === 0) return box(`<div class="row">${av('Priya Raman')}<div class="sp"><b>Priya Raman invited you</b><br><span style="color:var(--wm)">to Home-NAS · expires in 6 days</span></div></div>
      <div class="row" style="justify-content:space-between"><span>Role</span><span class="pill ok">Member</span></div><div class="row" style="justify-content:space-between"><span>Folders</span><span>Family Photos, Projects</span></div><div class="row" style="justify-content:space-between"><span>Apps</span><span>Jellyfin, Immich</span></div><div class="row" style="justify-content:space-between"><span>Storage</span><span>250 GB</span></div>${btn('Continue','pri','data-act="astep" data-arg="1"')}${btn('This is not me','', 'data-go="login"')}`);
    if (st === 1) return box(`<h4 style="margin:0;font-size:16px">Create your account</h4><label class="fld"><span>Name</span><input value="Ravi Kumar"></label><label class="fld"><span>Email (from invitation)</span><input value="ravi@studio.in" readonly></label><label class="fld"><span>Password</span><input type="password" value="sample-pass"></label><label class="chk"><input type="checkbox" checked> Turn on two-factor sign-in</label><div class="row">${btn('Back','', 'data-act="astep" data-arg="0"')}<span class="sp"></span>${btn('Create account','pri','data-act="astep" data-arg="2"')}</div>`);
    return box(`<h4 style="margin:0;font-size:18px;color:var(--wg)">You are in</h4><p style="margin:0;color:var(--wt2)">Your account is ready. Get the app on your phone to back up photos.</p><div class="row">${qr('app')}<span class="sp" style="color:var(--wm)">Android, iPhone, iPad, Windows, Linux</span></div>${btn('Go to dashboard','pri','data-act="adone"')}`);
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
      ${m.err ? `<div style="color:var(--wr)">${esc(m.err)}</div>` : ''}
      <div class="row"><span class="sp" style="color:var(--wm)">SMTP not set: you will get a link and QR</span>${btn('Cancel','', 'data-act="close"')}${btn('Create invitation','pri','data-act="createinv"')}</div></div></div>`;
  }
  if (m && m.k === 'link') {
    const i = S.invites.find(x => x.id === m.id); if (i) {
      const link = `https://6dainas.local/ui-v2/#/invite/${i.id}${i.tok || 'Xk29fQ'}`;
      o += `<div class="modal" role="dialog" aria-label="Invitation link"><div class="box"><h4>Invitation ready for ${esc(i.e)}</h4><p style="margin:0;color:var(--wm)">${ROLE[i.r]} · ${esc(i.scope)} · ${esc(i.exp)}</p>
      <div class="row">${qr(i.id)}<div class="sp" style="display:grid;gap:6px"><input readonly value="${esc(link)}" aria-label="Invitation link">${btn('Copy link','pri', `data-act="copy" data-arg="${esc(link)}"`)}<span style="color:var(--wm)">Works once. Apps open it as 6dainas://invite.</span></div></div>
      <div class="row"><span class="sp"></span>${btn('Preview as invitee','', 'data-act="preview"')}${btn('Done','', 'data-act="close"')}</div></div></div>`;
    }
  }
  if (S.drawer != null) {
    const u = S.users.find(x => x.id === S.drawer);
    if (u) o += `<aside class="drawer" aria-label="User details"><div class="row">${av(u.n)}<div class="sp"><b>${esc(u.n)}</b><br><span style="color:var(--wm)">${esc(u.e)}</span></div><button class="btn" data-act="closed" aria-label="Close">Close</button></div>
      <div class="row" style="justify-content:space-between"><span>Role</span>${u.r === 'owner' ? '<span class="pill vi">Owner</span>' : `<select data-chg="role" data-id="${u.id}">${['admin','member','guest'].map(r => `<option value="${r}" ${u.r === r ? 'selected' : ''}>${ROLE[r]}</option>`).join('')}</select>`}</div>
      <div class="row" style="justify-content:space-between"><span>Status</span><span class="pill ${u.s === 'active' ? 'ok' : 'er'}">${u.s}</span></div>
      <div class="row" style="justify-content:space-between"><span>Two-factor</span><span class="pill ${u.mfa ? 'ok' : 'wa'}">${u.mfa ? 'on' : 'off'}</span></div>
      <div class="fld"><span>Shared folders</span>${['Family Photos','Projects','Media'].map((x, k) => `<label class="chk"><input type="checkbox" ${(u.id + k) % 2 || u.r === 'admin' || u.r === 'owner' ? 'checked' : ''}> ${x}</label>`).join('')}</div>
      <div class="fld"><span>Storage</span>${u.q[1] ? `${u.q[0]} of ${u.q[1]} GB${meter(u.q[0] / u.q[1] * 100, 'var(--wv)')}` : 'No quota'}</div>
      <div class="row" style="justify-content:space-between"><span>${u.dev} signed-in device${u.dev === 1 ? '' : 's'}</span>${btn('Sessions','', 'data-go="sessions"')}</div>
      ${u.r === 'owner' ? '<p style="color:var(--wm);margin:0">The only owner cannot be suspended or removed.</p>' : `<div class="row">${btn('Reset password','', `data-act="toast" data-arg="Reset link created for ${esc(u.n)}"`)}${btn(u.s === 'active' ? 'Suspend' : 'Reactivate', u.s === 'active' ? 'dan' : '', `data-act="susp" data-arg="${u.id}"`)}</div>
      ${S.confirm === u.id ? `<div class="c" style="border-color:color-mix(in srgb,var(--wr) 50%,transparent)">Remove ${esc(u.n)}? Their files move to /DATA/Archive/${esc(u.n.split(' ')[0].toLowerCase())}.<div class="row" style="margin-top:6px">${btn('Cancel','', 'data-act="noconf"')}${btn('Remove user','dan', `data-act="del" data-arg="${u.id}"`)}</div></div>` : btn('Remove user…','dan', `data-act="askdel" data-arg="${u.id}"`)}`}</aside>`;
  }
  if (m && m.k === 'buy') {
    const [k, id] = m.what.split(':');
    if (k === 'local') o += `<div class="modal" role="dialog" aria-label="Add a local model"><div class="box"><h4>Add Local AI · ${LMOD[id][0]}</h4>${kv('Model', LMOD[id][1])}${kv('Download', LMOD[id][2])}${kv('Runs on', 'This NAS, on the CPU')}${kv('Price', '<span class="price">Free</span>')}
      <p class="hint">Nothing to pay and no account needed. The download is checked against the model's published digest before 6D AI uses it.</p>
      <div class="row"><span class="sp"></span>${btn('Cancel','', 'data-act="close"')}${btn('Add to this NAS','pri','data-act="buyok"')}</div></div></div>`;
    else { const name = k === 'plan' ? `6D AI NAS plan · ${PNAME[id]}` : ADDONS.find(a => a[0] === id)[1];
      o += `<div class="modal" role="dialog" aria-label="Checkout"><div class="box"><h4>${k === 'plan' && PRANK[id] < PRANK[S.plan] ? 'Switch to the' : 'Get'} ${esc(name)}</h4>
      ${k === 'plan' && id !== 'free' ? kv('6D AI model', `${CLOUDM[id]} on ai.6dainas.cloud`) + kv('Included', CLOUDQ[id][0]) : ''}${kv('Billed to', '6DAiNAS account admin@home.lan')}${kv('Price', id === 'free' ? '<span class="price">Free</span>' : '<span class="price">Price not set</span>')}${kv('Renews', id === 'free' ? 'Nothing to renew' : 'Monthly. Cancel any time.')}
      <ol style="margin:0;padding-left:16px;color:var(--wt2);display:grid;gap:3px"><li>Checkout opens in your browser on 6dainas.cloud.</li><li>You pay there. Card details never reach this NAS.</li><li>${k === 'plan' ? 'This NAS gets its key for ai.6dainas.cloud within a few seconds.' : 'The licence activates here within a few seconds.'}</li></ol>
      <div class="row"><span class="sp"></span>${btn('Cancel','', 'data-act="close"')}${btn(id === 'free' ? 'Switch to Free' : 'Continue to checkout','pri','data-act="buyok"')}</div></div></div>`; }
  }
  if (m && m.k === 'devlim') o += `<div class="modal" role="dialog" aria-label="Device limit"><div class="box"><h4>All ${devLimit()} sync devices are in use</h4><p style="margin:0;color:var(--wt2)">Remove a device you no longer use, move to a bigger plan, or add five more devices.</p>
      <div class="row"><span class="sp"></span>${btn('Cancel','', 'data-act="close"')}${btn('Add 5 devices','', 'data-act="buy" data-arg="addon:devices"')}${btn('See plans','pri','data-act="mtab" data-arg="ai"')}</div></div></div>`;
  if (m && m.k === 'appset') { const a = appBy(m.n); if (a) o += `<div class="modal" role="dialog" aria-label="${a[0]} settings"><div class="box"><h4>${a[0]} settings</h4>
      ${a[5] ? kv('Version', `<span class="row"><span class="pill in">↑ ${a[5]} is ready</span>${btn('Update now','pri', `data-act="aupd" data-arg="${a[0]}"`)}</span>`) : kv('Version', `<span class="row"><span class="pill ok">✓ Up to date</span>${btn('Check now','', `data-act="toast" data-arg="${a[0]} is up to date"`)}</span>`)}
      ${kv('Update by itself', '<label class="chk"><input type="checkbox" aria-label="Update by itself"> off</label>')}${kv('Start when the NAS starts', '<label class="chk"><input type="checkbox" checked aria-label="Start with the NAS"> on</label>')}
      <label class="fld"><span>Web port</span><input value="8096" aria-label="Web port"></label><div class="fld"><span>App data</span><code>/DATA/AppData/${a[0].toLowerCase().replace(/\s+/g, '-')}</code></div>
      <div class="row">${btn('Edit Compose file','', 'data-act="toast" data-arg="The Compose editor checks the file with a dry run before it saves"')}${btn('Uninstall…','dan', `data-act="aunin" data-arg="${a[0]}"`)}<span class="sp"></span>${btn('Close','pri','data-act="close"')}</div></div></div>`; }
  if (m && m.k === 'tips') o += `<div class="modal" role="dialog" aria-label="Tips"><div class="box"><h4>Tips for ${esc(m.n)}</h4><p class="hint">Notes for anyone who uses this app: addresses, first sign-in, where its files are.</p><textarea rows="4" aria-label="Tips">${esc(TIPS[m.n] || 'No tips yet. Write the first one.')}</textarea><div class="row"><span class="sp"></span>${btn('Cancel','', 'data-act="close"')}${btn('Save','pri','data-act="toast" data-arg="Tips saved"')}</div></div></div>`;
  if (m && m.k === 'unin') o += `<div class="modal" role="dialog" aria-label="Uninstall"><div class="box"><h4>Uninstall ${esc(m.n)}?</h4><p style="margin:0;color:var(--wt2)">The app and its container are removed. Its data stays in <code>/DATA/AppData</code> unless you tick the box.</p><label class="chk"><input type="checkbox" aria-label="Also delete the app data"> Also delete the app data. This cannot be undone.</label><div class="row"><span class="sp"></span>${btn('Cancel','', 'data-act="close"')}${btn('Uninstall','dan', `data-act="auninok" data-arg="${esc(m.n)}"`)}</div></div></div>`;
  if (m && m.k === 'extlink') o += `<div class="modal" role="dialog" aria-label="Add an external link"><div class="box"><h4>Add an external link</h4><p class="hint">A tile on the Apps page that opens any address, such as your router or another server.</p><label class="fld"><span>Address</span><input id="f-lurl" value="${esc(m.url || '')}" placeholder="https://router.home.lan"></label><label class="fld"><span>Title</span><input id="f-ltitle" value="${esc(m.title || '')}" placeholder="Router"></label><label class="fld"><span>Icon address (optional)</span><input id="f-licon" placeholder="https://…/icon.png"></label>${m.err ? `<div style="color:var(--wr)">${esc(m.err)}</div>` : ''}<div class="row"><span class="sp"></span>${btn('Cancel','', 'data-act="close"')}${btn('Add link','pri','data-act="addlinkok"')}</div></div></div>`;
  if (m && m.k === 'pwr') o += `<div class="modal" role="dialog" aria-label="${m.what === 'off' ? 'Shut down' : 'Restart'}"><div class="box"><h4>${m.what === 'off' ? 'Shut down' : 'Restart'} Home-NAS?</h4><p style="margin:0;color:var(--wt2)">${APPS.filter(a => a[2] !== 'stopped').length} apps stop and ${S.sessions.length} signed-in devices lose access. ${m.what === 'off' ? 'Someone has to press the power button on the NAS to switch it on again.' : 'It is back in about a minute.'}</p><div class="row"><span class="sp"></span>${btn('Cancel','', 'data-act="close"')}${btn(m.what === 'off' ? 'Shut down' : 'Restart', m.what === 'off' ? 'dan' : 'pri', `data-act="pwrok" data-arg="${m.what}"`)}</div></div></div>`;
  if (m && m.k === 'pwrdone') o += `<div class="modal" role="alertdialog" aria-label="Power"><div class="box" style="text-align:center;justify-items:center"><span class="appi" style="background:var(--trk);color:var(--wt)">${ic('power')}</span><h4>${m.what === 'off' ? 'Home-NAS is shutting down' : 'Home-NAS is restarting'}</h4><p style="margin:0;color:var(--wt2)">${m.what === 'off' ? 'This page reconnects by itself when the NAS is switched on again.' : 'This page reconnects by itself, usually within a minute.'}</p>${btn('Back to the bench','pri','data-act="close"')}</div></div>`;
  if (m && m.k === 'sysup') o += `<div class="modal" role="dialog" aria-label="System update"><div class="box"><h4>Update to 6DAiNAS-OS ${S.sysup}?</h4><p style="margin:0;color:var(--wt2)">Apps keep running. This interface reconnects in about a minute. The release signature is checked before anything is installed, and the previous version is kept so the update can roll back.</p><div class="row"><span class="sp"></span>${btn('Cancel','', 'data-act="close"')}${btn('What is new','', 'data-act="news"')}${btn('Update now','pri','data-act="sysupok"')}</div></div></div>`;
  if (m && m.k === 'view') { const f = fnode(m.id); if (f) { const x = fext(f), body = ['md','txt'].includes(x) ? `<pre class="logv" style="max-height:150px"># ${esc(f.n)}\n\nShopping list for the trip\n- Train tickets\n- Camera batteries\n- Power bank</pre>` : x === 'pdf' ? `<div class="c" style="height:150px;display:grid;place-items:center;background:#fff;color:#17181d">Page 1 of 3</div>` : ['mp4','mov'].includes(x) ? `<div class="c" style="height:150px;display:grid;place-items:center;background:#000;color:#fff">▶ 0:00 / 2:41</div>` : ['heic','jpg','png'].includes(x) ? `<div class="c" style="height:150px;background:linear-gradient(135deg,var(--r1),var(--r3))"></div>` : `<div class="c empty">No built-in viewer for this type. Download it to open it.</div>`;
      o += `<div class="modal" role="dialog" aria-label="Preview"><div class="box"><div class="row"><b class="sp" style="overflow-wrap:anywhere">${esc(f.n)}</b><span class="pill mu">${ftype(f)} · ${esc(f.z)}</span></div>${body}<div class="row"><span class="sp" style="color:var(--wm)">Viewers: images, video, PDF, Word, Excel, Markdown and code.</span>${btn('Download','', 'data-act="toast" data-arg="Download started"')}${btn('Close','pri','data-act="close"')}</div></div></div>`; } }
  if (m && m.k === 'news') o += `<div class="modal" role="dialog" aria-label="What is new"><div class="box"><h4>What is new in 6DAiNAS-OS 2.0</h4><ul style="margin:0;padding-left:16px;color:var(--wt2);display:grid;gap:4px"><li>A curved glass sidebar that folds to icons.</li><li>Five themes, and a glass effect you can turn down.</li><li>Files: cut, copy, paste, rename and a recycle bin.</li><li>One place for notifications, with rules for each channel.</li><li>6D AI opens when you ask for it.</li></ul><div class="row"><span class="sp"></span>${btn('Open Appearance','', 'data-act="stab" data-arg="appearance"')}${btn('Close','pri','data-act="close"')}</div></div></div>`;
  if (S.pal) o += `<div class="modal" role="dialog" aria-label="Search" style="place-items:start center;padding-top:${isP() ? 50 : 70}px"><div class="box"><input id="w-pal" placeholder="Search files, apps and settings" aria-label="Search">
      ${[['Go to','Files','go:files'],['Go to','Storage › Drives and health','nav:storage:drives'],['Setting','Appearance: themes and glass','stab:appearance'],['Setting','Notifications','stab:notify'],['App','Jellyfin','go:apps'],['File','tax-2026.pdf in Home','go:files'],['Ask 6D AI','What is using my storage?','ask:What is using my storage?']].map(([k, l, a]) => `<button class="sugg" data-act="palgo" data-arg="${a}"><small>${k}</small>${l}</button>`).join('')}
      <div class="row"><span class="sp hint">Ctrl K opens search from any page. Esc closes it.</span>${btn('Close','', 'data-act="pal"')}</div></div></div>`;
  if (S.cop) {
    const qs = CTXQ[S.scr] || ['What is using my storage?','Why did CPU spike at 06:45?','Which apps have updates?'], cloud = aiRoute() === 'cloud';
    o += `<aside class="drawer cop" aria-label="6D AI"><div class="row"><b class="sp" style="font-size:14px">6D AI</b><span class="pill vi">${cloud ? 'Cloud · ' + CLOUDM[S.plan] : 'Local · ' + LMOD[bestLocal()][1]}</span><button class="btn" data-act="cop">Close</button></div>
      <p class="hint">${cloud ? 'Your plan sends prompts to the hosted model. Your files stay on the NAS.' : 'Runs on this NAS. Nothing leaves it.'}</p>
      <div class="chat" id="w-chat">${S.chat.length ? S.chat.map(([w, t]) => `<div class="msg ${w}">${esc(t)}</div>`).join('') : '<div class="empty">Ask a question, or pick one below.</div>'}</div>
      <div class="fld"><span>Suggested for ${esc(LBL[S.scr] || 'this page')}</span>${qs.map(q => `<button class="sugg" data-act="ask" data-arg="${esc(q)}">${esc(q)}</button>`).join('')}</div>
      <div class="row" style="flex-wrap:nowrap"><input id="w-ask" class="sp" placeholder="Ask about your NAS" aria-label="Ask 6D AI">${btn('Send','pri','data-act="asksend"')}</div></aside>`;
  }
  if (S.np) {
    const cnt = k => S.notes.filter(n => k === 'all' || (k === 'unread' ? n.u : n.req)).length, list = S.notes.filter(n => S.ntab === 'all' || (S.ntab === 'unread' ? n.u : n.req));
    o += `<div class="pop np" role="dialog" aria-label="Notifications"><div class="row"><b class="sp" style="font-size:13px">Notifications</b>${btn('Mark all read','', 'data-act="nread"')}${btn('Settings','', 'data-act="stab" data-arg="notify"')}</div>
      <div class="tabs">${[['all','All'],['unread','Unread'],['req','Requests']].map(([k, l]) => `<button class="${S.ntab === k ? 'on' : ''}" data-act="ntab" data-arg="${k}">${l} ${cnt(k)}</button>`).join('')}</div>
      <div class="nl">${list.map(n => noteRow(n)).join('') || '<div class="empty">You are all caught up.</div>'}</div>
      <button class="btn" data-go="alerts">Open all alerts</button></div>`;
  }
  if (S.appm) { const a = appBy(S.appm.n); if (a) o += `<div class="menu" role="menu" style="left:${S.appm.x}px;top:${S.appm.y}px"><button role="menuitem" data-act="atips" data-arg="${a[0]}">Tips</button><button role="menuitem" data-act="aset" data-arg="${a[0]}">Settings</button><button role="menuitem" data-act="${a[5] ? 'aupd' : 'toast'}" data-arg="${a[5] ? a[0] : a[0] + ' is up to date'}">${a[5] ? 'Update to ' + a[5] : 'Check for an update'}</button><button role="menuitem" data-act="toast" data-arg="Compose file for ${a[0]} downloaded">Export Compose file</button><hr><button role="menuitem" class="dan" data-act="aunin" data-arg="${a[0]}">Uninstall…</button></div>`; }
  if (S.pw) o += `<div class="menu am" role="menu" style="right:${isP() ? 12 : 50}px"><div style="padding:6px 9px"><b>Home-NAS</b><div style="color:var(--wm)">Up for 14 days · 6DAiNAS-OS ${S.sysver}</div></div><hr><button role="menuitem" data-act="pwr" data-arg="restart">Restart</button><button role="menuitem" class="dan" data-act="pwr" data-arg="off">Shut down</button>${S.sysup ? `<hr><button role="menuitem" data-act="stab" data-arg="system">Update ${S.sysup} is ready<span>Settings</span></button>` : ''}</div>`;
  if (S.am) o += `<div class="menu am" role="menu"><div style="padding:6px 9px"><b>Admin</b><div style="color:var(--wm)">admin@home.lan · Owner</div></div><hr>${[['profile','Profile and sign-in'],['appearance','Appearance'],['notify','Notifications']].map(([g, l]) => `<button role="menuitem" data-act="stab" data-arg="${g}">${l}</button>`).join('')}<button role="menuitem" data-go="sessions">Devices and sessions</button>${isP() ? '<hr><button role="menuitem" data-act="pwr" data-arg="restart">Restart Home-NAS</button><button role="menuitem" class="dan" data-act="pwr" data-arg="off">Shut down Home-NAS</button>' : ''}<hr><button role="menuitem" data-go="login">Sign out</button></div>`;
  if (S.ctx && S.scr === 'files') {
    const one = S.sel.length === 1, bin = S.cwd === -1, mi = (l, a, on = true, k = '', cls = '') => `<button role="menuitem" class="${cls}" data-act="${a}" ${on ? '' : 'disabled'}>${l}<span>${k}</span></button>`;
    o += `<div class="menu" role="menu" style="left:${S.ctx.x}px;top:${S.ctx.y}px">${bin ? mi('Restore','frest') + '<hr>' + mi('Delete forever','fdel',true,'','dan')
      : mi('Open','fopenSel',one,'Enter') + '<hr>' + mi('Cut','fcut',true,'Ctrl+X') + mi('Copy','fcopy',true,'Ctrl+C') + mi('Paste','fpaste',!!S.clip,'Ctrl+V') + '<hr>' + mi('Rename','fren',one,'F2') + mi('Share','fshare',one) + mi('Download','fdl') + '<hr>' + mi('Delete','fdel',true,'Del','dan')}</div>`;
  }
  if (S.toast) o += `<div class="toast" role="status"><span>${esc(S.toast)}</span>${S.tact ? `<button class="btn" data-act="${S.tact[1]}">${S.tact[0]}</button>` : ''}</div>`;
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
/* ---------- frame + bench ---------- */
const sig = '<svg width="44" height="11" viewBox="0 0 44 11" aria-hidden="true"><rect x="0" y="7" width="3" height="4" fill="currentColor"/><rect x="5" y="5" width="3" height="6" fill="currentColor"/><rect x="10" y="2" width="3" height="9" fill="currentColor"/><rect x="20" y="1" width="20" height="9" rx="2.5" fill="none" stroke="currentColor"/><rect x="22" y="3" width="13" height="5" rx="1" fill="currentColor"/></svg>';
function url() { return S.ver === 'rel' ? '6dainas.local/' + (RS[S.rs].route.startsWith('#') ? RS[S.rs].route.split(' ')[0] : '#/') : `6dainas.local/${SC[S.scr].r.startsWith('#') ? SC[S.scr].r : '#/'}`; }
const ed = () => S.ver === 'rel' ? relDev(RS[S.rs]) : S.dev;
const thAttr = () => S.ver === 'v2' ? `data-th="${S.th}" data-gl="${S.glass}" data-wp="${S.wp}" data-glow="${S.glow}" data-gp="${S.gpat}" data-fs="${S.tsz}" data-mo="${S.mo}"` : '';
let lastBox = '';
function frame() {
  const D = ed(), [w, h] = SZ[D], inner = S.ver === 'rel' ? rel() : v2();
  /* The frame is born at its final scale. Scaling it after insertion would run the .dev transition on every render and move rows under the pointer. */
  const st = $('#stage'), sc = st ? Math.min(1, (st.clientWidth - 36) / w) : 1, box = (lastBox = `width:${w}px;height:${h}px;transform:scale(${sc});`) + (S.ver === 'v2' ? lookStyle() : '');
  if (D === 'desktop') {
    const top = S.plat === 'web' ? `<div class="chrome"><div class="dots"><i></i><i></i><i></i></div><div class="url">${esc(url())}</div></div>`
      : S.plat === 'windows' ? '<div class="chrome win"><span>6DAiNAS</span><div class="wc"><span>–</span><span>□</span><span>×</span></div></div>'
      : '<div class="chrome lin"><span>6DAiNAS</span><div class="wc"><i></i><i></i><i></i></div></div>';
    return `<div class="dev desktop" id="dev" ${thAttr()} style="${box}">${top}<div class="glass">${inner}</div></div>`;
  }
  const sb = `<div class="sbar"><span>9:41</span>${S.plat === 'ios' ? (D === 'phone' ? '<span class="isl"></span>' : '') : D === 'phone' ? '<span class="cam"></span>' : ''}<span>${sig}</span></div>`;
  return `<div class="dev ${D}" id="dev" ${thAttr()} style="${box}"><div class="glass">${sb}${S.plat === 'web' ? `<div class="chrome"><div class="url">${esc(url())}</div></div>` : ''}${inner}<div class="homebar"><i></i></div></div></div>`;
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
  'web-tablet':'Mobile browser: the sidebar starts as icons only from 700 to 1099 px and expands on tap. Suggest the native app with a smart banner.',
  'web-phone':'Mobile browser: tab bar layout. Background backup and push need the native app.',
  'windows-desktop':'Tauri 2 window on WebView2. Tray icon, Windows Hello unlock, toast notifications, Z: drive, MSI and winget.',
  'linux-desktop':'Tauri 2 on WebKitGTK. Top-bar indicator, libsecret, libnotify, gvfs SMB mount; AppImage, deb, rpm, Flatpak.',
  'android-phone':'Capacitor 9. Five-slot tab bar, fingerprint unlock, FCM push, share-sheet upload, WorkManager photo backup.',
  'android-tablet':'Capacitor 9 on large screens: icon rail, two-pane lists, keyboard and mouse support, same push and backup.',
  'ios-phone':'Capacitor 9 on WKWebView. Face ID, APNs push, BGProcessingTask backup, Files app provider, share extension.',
  'ios-tablet':'iPadOS: icon rail, Stage Manager friendly, pointer and keyboard shortcuts, drag files from Files.'
};
function spec() {
  if (S.ver === 'rel') {
    const s = RS[S.rs], d = relDev(s), links = [...new Set(Object.values(s.hs).flat().map(x => x[4]))];
    const li = l => `<ul style="margin:0;padding-left:18px">${l.map(x => `<li>${esc(x)}</li>`).join('')}</ul>`;
    return `<h3>${esc(s.t)}</h3><p class="note">Released in ${RL.version} · ${esc(s.g)} · screenshot of the release build${d !== S.dev ? ` · no separate ${S.dev} layout, ${d} shown` : ''}</p>
      <dl><dt>Route</dt><dd><code>${esc(s.route)}</code></dd><dt>How to open</dt><dd>${esc(s.open)}</dd><dt>On screen</dt><dd>${li(s.el)}</dd><dt>Actions</dt><dd>${li(s.act)}</dd>
      ${s.api.length ? `<dt>API calls seen</dt><dd><ul class="api">${s.api.map(([m, p]) => `<li><span class="m">${m}</span><code>${esc(p)}</code><span class="tag t-live">Live</span></li>`).join('')}</ul></dd>` : ''}
      <dt>Source</dt><dd><code>apps/ui/src/${esc(s.src)}</code></dd>${s.note ? `<dt>Note</dt><dd>${esc(s.note)}</dd>` : ''}
      <dt>Click areas lead to</dt><dd class="chips">${links.map(i => `<button class="chip" data-rs="${i}">${esc(RS[i].t)}</button>`).join('')}</dd>
      <dt>In the UI 2.0 final design</dt><dd class="chips"><button class="chip" data-act="tov2" data-arg="${s.v2}">${esc(SC[s.v2].t)}</button></dd></dl>`;
  }
  const s = cur();
  return `<h3>${esc(s.t)}</h3><p class="note">${E.groups[s.g]} · ${s.role ? 'needs ' + ROLE[s.role] + ' role' : s.g === 'entry' ? 'public' : 'any signed-in user, scoped by role'}</p>
    <dl><dt>Route</dt><dd><code>${esc(s.r)}</code></dd><dt>In release v0.6.0-beta.7</dt><dd><code>${esc(s.v1)}</code></dd><dt>Purpose</dt><dd>${esc(s.p)}</dd>
    ${s.api.length ? `<dt>Data and actions</dt><dd><ul class="api">${s.api.map(([m, p, t]) => `<li><span class="m">${m}</span><code>${esc(p)}</code><span class="tag t-${t}">${t === 'live' ? 'Live' : t === 'new' ? 'New' : 'Native'}</span></li>`).join('')}</ul></dd>` : ''}
    ${s.st.length ? `<dt>States to design</dt><dd><ul style="margin:0;padding-left:18px">${s.st.map(x => `<li>${esc(x)}</li>`).join('')}</ul></dd>` : ''}
    <dt>Links to</dt><dd class="chips">${s.ln.filter(i => avail().some(a => a.id === i)).map(i => `<button class="chip" data-go="${i}">${esc(SC[i].t)}</button>`).join('')}</dd>
    <dt>On ${esc(PL[S.plat].name)} ${S.dev}</dt><dd>${PNOTE[S.plat + '-' + S.dev] || ''}</dd></dl>`;
}
function renderBench() {
  normalize();
  seg($('#c-ver'), [['v2','UI 2.0 final design'],['rel','Released ' + RL.version]], S.ver, 'ver');
  $('#c-hs').hidden = S.ver === 'v2'; $('#c-hs input').checked = S.hs;
  seg($('#c-plat'), E.platforms.map(p => [p.id, p.name, S.ver !== 'v2' && p.id !== 'web' ? 'Web only today; native apps are proposed' : '']), S.plat, 'plat');
  seg($('#c-dev'), devsFor(S.plat).map(d => [d, d[0].toUpperCase() + d.slice(1)]), S.dev, 'dev');
  const sel = $('#c-scr');
  if (S.ver === 'rel') sel.innerHTML = [...new Set(RL.screens.map(s => s.g))].map(g => `<optgroup label="${g}">${RL.screens.filter(s => s.g === g && (!s.only || s.only === S.dev)).map(s => `<option value="${s.id}" ${s.id === S.rs ? 'selected' : ''}>${esc(s.t)}</option>`).join('')}</optgroup>`).join('');
  else sel.innerHTML = Object.keys(E.groups).map(g => { const l = avail().filter(s => s.g === g); return l.length ? `<optgroup label="${E.groups[g]}">${l.map(s => `<option value="${s.id}" ${s.id === S.scr ? 'selected' : ''}>${esc(s.t)}</option>`).join('')}</optgroup>` : ''; }).join('');
  const om = $('#w-main'), here = S.ver + S.dev + S.scr, top = om && lastScr === here ? om.scrollTop : 0, orn = $('#w-ren');
  S.renv = orn && S.ren != null ? orn.value : null;
  rendering = true; $('#holder').innerHTML = frame(); rendering = false;
  $('#spec').innerHTML = spec();
  fit();
  lastScr = here; const nm = $('#w-main'); if (nm && top) nm.scrollTop = top;
  const rn = $('#w-ren');
  if (rn) { rn.focus({ preventScroll:true }); if (S.renNew) { const d = rn.value.lastIndexOf('.'); rn.setSelectionRange(0, d > 0 ? d : rn.value.length); S.renNew = false; } }
  else if (S.kb && S.ver === 'v2' && S.scr === 'files' && !S.cop && !S.pal) { const r = $('#holder [data-fid][aria-selected=true], #holder .tile.sel, #holder [data-fid]'); if (r && r.focus) r.focus({ preventScroll:true }); }
  try { localStorage.setItem('eco-bench', JSON.stringify({ ver:S.ver, plat:S.plat, dev:S.dev, scr:S.scr, rs:S.rs, hs:S.hs, flow:S.flow, nav:S.nav, thv:2, ...Object.fromEntries(Object.keys(LOOK0).map(k => [k, S[k]])) })); } catch (e) {}
}
function go(id) {
  if (!SC[id]) return;
  if (!avail().some(s => s.id === id)) { toast(`${SC[id].t} is not part of the ${PL[S.plat].name} ${S.dev} build`); return; }
  S.scr = id; S.modal = null; S.drawer = null; S.confirm = null; S.np = false; S.am = false; S.pal = false; S.menu = null; S.ctx = null; S.ren = null; S.kb = false; S.pw = false; S.appm = null; if (isP()) S.cop = false; if (id !== 'accept') S.step = S.step; renderBench();
}
function openOnBench(ver, id) {
  S.ver = ver; if (ver === 'rel') { S.rs = id; S.plat = 'web'; if (RS[id].only) S.dev = RS[id].only; } else { S.scr = id; if (!avail().some(s => s.id === id)) S.plat = SC[id].only ? SC[id].only[0] : S.plat; }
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
  sb: () => { if (S.dev === 'tablet') S.sbt = S.sbt === 'open' ? 'mini' : 'open'; else S.sb = S.sb === 'mini' ? 'open' : 'mini'; S.sban = sbMini() ? 'close' : 'open'; renderBench(); },
  sbset: a => { const was = sbMini(); if (S.dev === 'tablet') S.sbt = a; else S.sb = a; if (was !== sbMini()) S.sban = sbMini() ? 'close' : 'open'; renderBench(); },
  news: () => { S.modal = { k:'news' }; renderBench(); },
  sub: a => { const was = S.open === a || (S.open == null && navOn(a)); if (sbMini()) { if (S.dev === 'tablet') S.sbt = 'open'; else S.sb = 'open'; S.open = a; S.sban = 'open'; } else S.open = was ? '' : a; go(a); },
  nav: a => { const [scr, tab] = a.split(':'); if (tab) S.sttab = tab; S.pal = false; go(scr); },
  cop: () => { S.cop = !S.cop; S.np = false; S.am = false; S.drawer = null; renderBench(); if (S.cop) setTimeout(() => { const f = $('#w-ask'); if (f) f.focus({ preventScroll:true }); }, 0); },
  np: () => { S.np = !S.np; S.am = false; S.pw = false; renderBench(); },
  am: () => { S.am = !S.am; S.np = false; S.pw = false; renderBench(); },
  pal: () => { S.pal = !S.pal; S.np = false; S.am = false; renderBench(); if (S.pal) setTimeout(() => { const f = $('#w-pal'); if (f) f.focus({ preventScroll:true }); }, 0); },
  palgo: a => { const i = a.indexOf(':'), k = a.slice(0, i), v = a.slice(i + 1); S.pal = false; if (k === 'go') go(v); else ACT[k](v); },
  ask: q => { S.cop = true; S.pal = false; S.chat.push(['me', q], ['ai', ANSWERS[q] || 'This bench only answers the suggested questions. In the product, 6D AI answers from live system data.']); renderBench(); const c = $('#w-chat'); if (c) c.scrollTop = c.scrollHeight; },
  asksend: () => { const f = $('#w-ask'); if (f && f.value.trim()) ACT.ask(f.value.trim()); },
  nread: () => { S.notes.forEach(n => { n.u = 0; }); renderBench(); },
  nopen: a => { const n = S.notes.find(x => x.id === +a); if (!n) return; n.u = 0; S.np = false; if (n.go === 'storage') S.sttab = n.tab || 'pools'; if (n.go === 'settings') S.stab = 'notify'; go(n.go); },
  ndis: a => { S.notes = S.notes.filter(x => x.id !== +a); renderBench(); },
  ntest: () => { S.notes.unshift({ id: Date.now(), sev:'in', cat:'system', t:'Test notification', s:'Sent from Settings', at:'just now', u:1, go:'settings' }); toast('Test sent to in-app, 2 phones and Admin-PC'); },
  npref: a => { const [i, j] = a.split(',').map(Number); S.nprefs[i][j] = S.nprefs[i][j] ? 0 : 1; renderBench(); },
  ntab: SET('ntab'), nsev: SET('nsev'), afil: SET('afil'), alog: SET('alog'), llev: SET('llev'), ltab: SET('ltab'), stor: SET('stor'), scat: SET('scat'), sttab: SET('sttab'), fview: SET('fview'), gpat: SET('gpat'), gcol: SET('gcol'), tsz: SET('tsz'), mo: SET('mo'),
  glass: a => { S.glass = a; if (a === 'full') { S.blur = 22; S.gop = null; } else if (a === 'reduced') { S.blur = 8; S.gop = null; } renderBench(); },
  mtab: a => { S.mtab = a; S.modal = null; if (S.scr !== 'marketplace') go('marketplace'); else renderBench(); },
  stab: a => { S.stab = a; S.np = false; S.am = false; S.pal = false; S.modal = null; if (S.scr !== 'settings') go('settings'); else renderBench(); },
  th: a => { S.th = a; S.gop = null; toast(`${THEMES.find(t => t[0] === a)[1]} is on. Saved to your account.`); },
  hx: () => { S.hx = !S.hx; renderBench(); },
  pw: () => { S.pw = !S.pw; S.np = false; S.am = false; renderBench(); },
  pwr: a => { S.pw = false; S.am = false; S.modal = { k:'pwr', what:a }; renderBench(); },
  pwrok: a => { log('system.' + (a === 'off' ? 'shutdown' : 'restart'), 'Home-NAS'); S.modal = { k:'pwrdone', what:a }; renderBench(); },
  sysupd: () => { S.modal = { k:'sysup' }; renderBench(); },
  sysupok: () => { const v = S.sysup; S.sysver = v; S.sysup = null; S.modal = null; log('system.update', `6DAiNAS-OS ${v} installed`); toast(`6DAiNAS-OS ${v} is installed. Signature verified.`); },
  gent: k => { S.gen[k] = !S.gen[k]; renderBench(); },
  dcard: k => { S.dcards[k] = S.dcards[k] ? 0 : 1; renderBench(); },
  pwshow: () => { S.pwshow = !S.pwshow; renderBench(); },
  wstep: a => { S.wstep = +a; renderBench(); },
  wdone: () => { S.wstep = 0; log('auth.setup', 'Owner account created'); go('dashboard'); },
  appm: n => { const w = $('#holder .w'); S.appm = S.appm && S.appm.n === n ? null : { n, x: Math.max(4, Math.min(lastPt.x - 150, w.offsetWidth - 200)), y: Math.max(4, Math.min(lastPt.y + 14, w.offsetHeight - 190)) }; renderBench(); },
  astop: n => { const a = appBy(n); if (a) { a[2] = 'stopped'; a[3] = '0%'; a[4] = '0 MB'; } toast(`${n} stopped`); },
  astart: n => { const a = appBy(n); if (a) { a[2] = 'running'; a[3] = '0.4%'; a[4] = '120 MB'; } toast(`${n} is starting`); },
  arestart: n => toast(`${n} is restarting`),
  aupd: n => { const a = appBy(n); if (!a || !a[5]) return; const v = a[5]; a[5] = ''; S.modal = null; log('app.update', `${n} ${v}`); toast(`${n} updated to ${v}. It stayed up until the new image was ready.`); },
  aset: n => { S.modal = { k:'appset', n }; renderBench(); },
  atips: n => { S.modal = { k:'tips', n }; renderBench(); },
  aunin: n => { S.modal = { k:'unin', n }; renderBench(); },
  auninok: n => { const i = APPS.findIndex(a => a[0] === n); if (i >= 0) APPS.splice(i, 1); S.modal = null; if (S.alog === n) S.alog = ''; log('app.uninstall', n); toast(`${n} uninstalled`); },
  addlink: () => { S.modal = { k:'extlink' }; renderBench(); setTimeout(() => { const f = $('#f-lurl'); if (f) f.focus({ preventScroll:true }); }, 0); },
  addlinkok: () => { const u = ($('#f-lurl') || {}).value || '', ti = ($('#f-ltitle') || {}).value || ''; let err = ''; if (!/^https?:\/\/[^\s.]+\.[^\s]+$/i.test(u.trim())) err = 'Enter a full address that starts with http:// or https://'; else if (!ti.trim()) err = 'Give the link a title.'; if (err) { S.modal = { k:'extlink', err, url:u, title:ti }; return renderBench(); } S.links.push([ti.trim(), u.trim()]); S.modal = null; toast(`${ti.trim()} added to Apps`); },
  linkrm: i => { const l = S.links.splice(+i, 1)[0]; if (l) toast(`${l[0]} removed`); },
  lookreset: () => { S.lookUndo = Object.fromEntries(Object.keys(LOOK0).map(k => [k, S[k]])); Object.assign(S, LOOK0); S.sbt = 'mini'; toast('Appearance is back to the defaults', ['Undo','lookundo']); },
  lookundo: () => { if (S.lookUndo) Object.assign(S, S.lookUndo); S.lookUndo = null; S.toast = ''; renderBench(); },
  aipick: a => { if (a === 'cloud' && S.plan === 'free') return toast('The cloud model needs a 6D AI NAS plan', ['See plans','aiplans']); S.aid = { mode:a, fb:(S.aid || { fb:S.aifb }).fb }; renderBench(); },
  aifb: () => { const d = S.aid || { mode:S.aimode, fb:S.aifb }; S.aid = { mode:d.mode, fb:!d.fb }; renderBench(); },
  aidisc: () => { S.aid = null; renderBench(); },
  aisave: () => { if (!S.aid) return; S.aimode = S.aid.mode; S.aifb = S.aid.fb; S.aid = null; const to = aiRoute() === 'cloud' ? `ai.6dainas.cloud · ${CLOUDM[S.plan]}` : `Local AI · ${LMOD[bestLocal()][1]}`; log('ai.router', `6D AI now routes to ${to}`); toast(`Saved. 6D AI now answers with ${to}.`); },
  aiplans: () => ACT.mtab('ai'),
  aiset: () => ACT.stab('ai'),
  wp: a => { S.wp = a; toast(`Background: ${WALLS.find(w => w[0] === a)[1].toLowerCase()}. Saved to your account.`); },
  glow: SET('glow'),
  menu: a => { S.menu = S.menu === a ? null : a; S.ctx = null; renderBench(); },
  fgo: a => { const id = +a; if (id !== S.cwd) { S.fh.push(S.cwd); S.cwd = id; S.sel = []; S.ren = null; } renderBench(); },
  fback: () => { if (S.fh.length) { S.cwd = S.fh.pop(); S.sel = []; S.ren = null; } renderBench(); },
  fup: () => { if (S.cwd > 0) ACT.fgo(fnode(S.cwd).p); },
  fopen: a => { const f = fnode(+a); if (!f) return; if (f.bin) return toast('Restore it first to open it'); if (f.d) return ACT.fgo(f.id); S.modal = { k:'view', id:f.id }; S.ctx = null; renderBench(); },
  fopenSel: () => { if (S.sel.length === 1) ACT.fopen(S.sel[0]); },
  fsel: a => { const id = +a, now = Date.now(); if (S.lc && S.lc.id === id && now - S.lc.t < 450) { S.lc = null; return ACT.fopen(id); } S.lc = { id, t: now }; S.sel = [id]; S.ren = null; S.kb = true; renderBench(); },
  fchk: a => { const id = +a; S.sel = S.sel.includes(id) ? S.sel.filter(x => x !== id) : [...S.sel, id]; S.ren = null; renderBench(); },
  fall: () => { const items = S.cwd === -1 ? S.fs.filter(f => f.bin) : kids(S.cwd); S.sel = S.sel.length === items.length ? [] : items.map(f => f.id); renderBench(); },
  fnew: k => { if (S.cwd === -1) return; const id = fuid(), n = funiq(k === 'dir' ? 'New folder' : k === 'md' ? 'New file.md' : 'New text file.txt', S.cwd); S.fs.push({ id, p:S.cwd, n, d:k === 'dir' ? 1 : 0, z:k === 'dir' ? '' : '0 KB', m:'Just now', sh:'Only me' }); S.sel = [id]; S.ren = id; S.renNew = true; S.menu = null; renderBench(); },
  fren: () => { if (S.sel.length === 1 && S.cwd !== -1) { S.ren = S.sel[0]; S.renNew = true; S.ctx = null; renderBench(); } },
  frenok: v => { const f = fnode(S.ren); S.ren = null; S.renv = null; if (!f) return renderBench(); v = (v || '').trim(); if (!v || v === f.n) return renderBench(); if (/[\\/]/.test(v)) return toast('A name cannot contain / or \\'); if (kids(f.p).some(x => x.id !== f.id && x.n.toLowerCase() === v.toLowerCase())) return toast(`“${v}” already exists here. Pick another name.`); f.n = v; f.m = 'Just now'; renderBench(); },
  fcut: () => setClip('cut'),
  fcopy: () => setClip('copy'),
  fpaste: () => {
    const c = S.clip; if (!c || S.cwd === -1) return; const dest = S.cwd, nodes = c.ids.map(fnode).filter(Boolean), inside = n => n.d && (n.id === dest || fpath(dest).some(x => x.id === n.id)), s = nodes.length === 1 ? '' : 's';
    if (nodes.some(inside)) return toast(`A folder cannot be ${c.mode === 'cut' ? 'moved' : 'copied'} into itself`);
    if (c.mode === 'cut') { if (nodes.every(n => n.p === dest)) { S.clip = null; return toast('These items are already here'); } nodes.forEach(n => { n.n = funiq(n.n, dest, n.id); n.p = dest; }); S.clip = null; S.sel = nodes.map(n => n.id); return toast(`Moved ${nodes.length} item${s} to ${fwhere()}`); }
    const made = [], cp = (n, p, top) => { const id = fuid(), ch = S.fs.filter(k => k.p === n.id && !k.bin); S.fs.push({ ...n, id, p, n: top ? funiq(n.n, dest) : n.n, m:'Just now' }); if (top) made.push(id); ch.forEach(k => cp(k, id, false)); };
    nodes.forEach(n => cp(n, dest, true)); S.sel = made; toast(`Copied ${nodes.length} item${s} to ${fwhere()}`);
  },
  fclipx: () => { S.clip = null; renderBench(); },
  fdel: () => {
    const ids = [...S.sel], s = ids.length === 1 ? '' : 's'; if (!ids.length) return; S.ctx = null;
    if (S.cwd === -1) { const all = new Set(), mark = id => { all.add(id); S.fs.filter(k => k.p === id).forEach(k => mark(k.id)); }; ids.forEach(mark); S.fs = S.fs.filter(f => !all.has(f.id)); S.sel = []; return toast(`Deleted ${ids.length} item${s} for good`); }
    ids.forEach(id => { const f = fnode(id); if (f) f.bin = 1; }); if (S.clip) { S.clip.ids = S.clip.ids.filter(i => !ids.includes(i)); if (!S.clip.ids.length) S.clip = null; }
    S.undo = ids; S.sel = []; toast(`Moved ${ids.length} item${s} to the recycle bin`, ['Undo','fundo']);
  },
  fundo: () => { (S.undo || []).forEach(id => { const f = fnode(id); if (f) f.bin = 0; }); S.sel = S.undo || []; S.undo = null; S.toast = ''; renderBench(); },
  frest: () => { const n = S.sel.length; S.sel.forEach(id => { const f = fnode(id); if (f) { f.bin = 0; if (f.p !== 0 && (!fnode(f.p) || fnode(f.p).bin)) f.p = 0; f.n = funiq(f.n, f.p, f.id); } }); S.sel = []; S.ctx = null; toast(`Restored ${n} item${n === 1 ? '' : 's'}`); },
  fshare: () => { S.ctx = null; toast('Share: pick people or groups, or make an SMB share'); },
  fdl: () => { S.ctx = null; toast(`Download started for ${S.sel.length} item${S.sel.length === 1 ? '' : 's'}`); },
  fdett: () => { S.fdet = !S.fdet; renderBench(); },
  buy: a => { S.modal = { k:'buy', what:a }; renderBench(); },
  buyok: () => {
    const [k, id] = S.modal.what.split(':'); S.modal = null;
    if (k === 'local') { if (!S.lmods.includes(id)) S.lmods.push(id); log('ai.model', `${LMOD[id][1]} added to this NAS`); return toast(`${LMOD[id][1]} is downloading. Local AI uses it as soon as it is ready.`); }
    if (k === 'plan') { S.plan = id; if (id === 'free') { S.aimode = 'local'; S.aid = null; } log('billing.plan', `6D AI NAS plan changed to ${PNAME[id]}`); return id === 'free' ? toast('You are on Free. 6D AI answers with Local AI.') : toast(`${PNAME[id]} is active. Choose where 6D AI runs.`, ['Open 6D AI settings','aiset']); }
    const a = ADDONS.find(x => x[0] === id); if (!S.addons.includes(id)) S.addons.push(id); log('billing.addon', `${a[1]} added`); toast(`${a[1]} is active on this NAS`);
  },
  devadd: () => { if (S.devs.length >= devLimit()) { S.modal = { k:'devlim' }; return renderBench(); } S.devs.push(['New phone','Android','just now']); toast('Device paired. It starts syncing now.'); },
  devrm: a => { const d = S.devs.splice(+a, 1)[0]; if (d) toast(`${d[0]} removed. It stops syncing now.`); },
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
  req: a => { S.req = false; S.notes = S.notes.filter(n => !n.req); if (a === '1' && !APPS.some(x => x[0] === 'Audiobookshelf')) APPS.push(['Audiobookshelf','#b5651d','running','0.1%','64 MB']); log('user.approve', a === '1' ? 'Audiobookshelf install for Arjun Raman approved' : 'Audiobookshelf install for Arjun Raman denied'); toast(a === '1' ? 'Approved · install starts on Arjun\u2019s behalf' : 'Denied · Arjun is notified'); },
  install: a => { const s = STORE.find(x => x[0] === a); if (s && !APPS.some(x => x[0] === a)) APPS.push([s[0], s[1], 'running', '0.1%', '64 MB']); toast(`${a}: dry run passed, installing now`); },
  astep: a => { S.step = +a; renderBench(); },
  adone: () => { S.step = 0; S.scr = 'dashboard'; renderBench(); },
  tov2: a => { S.ver = 'v2'; S.plat = 'web'; S.scr = a; renderBench(); }
};

document.addEventListener('click', e => {
  const t = e.target.closest('[data-k],[data-go],[data-act],[data-rs],[data-jump],[data-open],[data-flow],[data-nav]');
  if (!t || t.disabled) return;
  if (t.matches('tr,.li,.tile') && e.target.closest('select,input,textarea,button:not(.li)') && e.target.closest('select,input,textarea,button') !== t) return;
  if (t.dataset.k) { S[t.dataset.k] = t.dataset.v; S.modal = null; S.drawer = null; S.np = false; S.am = false; S.pal = false; S.menu = null; S.ctx = null; S.cop = false; renderBench(); return; }
  if (t.dataset.go) return go(t.dataset.go);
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
  if (t.id === 'c-scr') { if (S.ver === 'rel') S.rs = t.value; else S.scr = t.value; S.modal = null; S.drawer = null; renderBench(); return; }
  const k = t.dataset.chg; if (!k) return;
  if (k === 'role') { const u = S.users.find(x => x.id === +t.dataset.id); if (u) { const was = u.r; u.r = t.value; log('user.role', `${u.n} ${ROLE[was]} → ${ROLE[u.r]}`); toast(`${u.n} is now ${ROLE[u.r]}`); } return; }
  S[k] = t.value; renderBench();
});
document.addEventListener('input', e => {
  const t = e.target; if (t.dataset.in === 'sq') { S.sq = t.value; const p = t.selectionStart; renderBench(); const n = document.getElementById('w-sq'); if (n) { n.focus({ preventScroll:true }); n.setSelectionRange(p, p); } return; }
  if (t.dataset.in !== 'q') return;
  S.q = t.value; const p = t.selectionStart; renderBench();
  const n = document.getElementById('w-q'); if (n) { n.focus(); n.setSelectionRange(p, p); }
});

/* ---------- UI 2.0: menus, right-click, keyboard, inline rename ---------- */
/* Sliders apply to the live frame while they move; a full render would drop the thumb mid-drag. */
document.addEventListener('input', e => {
  const t = e.target, k = t.dataset && t.dataset.rng; if (!k || S.ver !== 'v2') return;
  if ((k === 'blur' || k === 'gop') && S.glass !== 'off') { if (S.glass === 'reduced' && S.gop == null && k === 'blur') S.gop = gopNow(); S.glass = 'custom'; }
  S[k] = +t.value;
  const out = document.getElementById('rv-' + k); if (out) out.textContent = t.value + t.dataset.unit;
  const dv = $('#dev'); if (dv) dv.setAttribute('style', lastBox + lookStyle());
});
document.addEventListener('change', e => {
  const t = e.target; if (S.ver !== 'v2') return;
  if (t.dataset && t.dataset.rng) { const k = t.dataset.rng; renderBench(); const n = $(`#holder [data-rng="${k}"]`); if (n) n.focus({ preventScroll:true }); }
  else if (t.id === 'w-gcol') { S.gcol = t.value; renderBench(); }
});
/* A click re-renders the row, so the browser cannot pair two clicks into a dblclick on it. The second mousedown still reports detail 2. */
let swallowUntil = 0, lastPt = { x:0, y:0 };
document.addEventListener('mousedown', e => {
  if (S.ver !== 'v2' || S.scr !== 'files' || e.detail !== 2 || e.button !== 0) return;
  const row = e.target.closest('#holder [data-fid]'); if (!row || e.target.closest('input,button')) return;
  e.preventDefault(); swallowUntil = Date.now() + 500; S.lc = null; S.kb = true; ACT.fopen(row.dataset.fid);
});
document.addEventListener('click', e => {
  if (S.ver !== 'v2') return;
  if (Date.now() < swallowUntil && e.detail === 2) { swallowUntil = 0; e.stopPropagation(); return; }
  const t = e.target.closest('[data-act],[data-go],[data-k]'), act = t && t.dataset.act;
  let dirty = false;
  const w = $('#holder .w'); if (w) { const r = w.getBoundingClientRect(), sc = r.width / w.offsetWidth; lastPt = { x: (e.clientX - r.left) / sc, y: (e.clientY - r.top) / sc }; }
  if ((S.menu || S.ctx || S.am || S.pw || S.appm) && !['menu','am','pw','appm'].includes(act)) { S.menu = null; S.ctx = null; S.am = false; S.pw = false; S.appm = null; dirty = true; }
  if (S.np && !e.target.closest('.np') && act !== 'np') { S.np = false; dirty = true; }
  if (dirty && !t) renderBench();
}, true);
document.addEventListener('contextmenu', e => {
  const row = e.target.closest && e.target.closest('#holder [data-fid]'); if (!row || S.ver !== 'v2' || S.scr !== 'files') return;
  e.preventDefault();
  const w = $('#holder .w'), r = w.getBoundingClientRect(), sc = r.width / w.offsetWidth, id = +row.dataset.fid;
  if (!S.sel.includes(id)) S.sel = [id];
  S.ctx = { x: Math.max(4, Math.min((e.clientX - r.left) / sc, w.offsetWidth - 190)), y: Math.max(4, Math.min((e.clientY - r.top) / sc, w.offsetHeight - 270)) };
  S.menu = null; S.ren = null; S.kb = true; renderBench();
});
document.addEventListener('keydown', e => {
  if (S.ver !== 'v2') return;
  const t = e.target, k = e.key;
  if (t.id === 'w-ren') { if (k === 'Enter') { e.preventDefault(); ACT.frenok(t.value); } else if (k === 'Escape') { e.stopPropagation(); S.ren = null; S.renv = null; renderBench(); } return; }
  if (t.id === 'w-ask' && k === 'Enter') { e.preventDefault(); return ACT.asksend(); }
  if (k === 'Escape' && (S.cop || S.np || S.am || S.pal || S.menu || S.ctx || S.pw || S.appm)) { S.cop = false; S.np = false; S.am = false; S.pal = false; S.menu = null; S.ctx = null; S.pw = false; S.appm = null; return renderBench(); }
  if (!t.closest || !t.closest('#holder') || t.matches('input,textarea,select')) return;
  const c = e.ctrlKey || e.metaKey, key = k.toLowerCase(), run = a => { e.preventDefault(); S.kb = true; ACT[a](); };
  if (c && key === 'k') return run('pal');
  if (S.scr !== 'files') return;
  if (c && key === 'x') run('fcut'); else if (c && key === 'c') run('fcopy'); else if (c && key === 'v') run('fpaste');
  else if (k === 'F2') run('fren'); else if (k === 'Delete') run('fdel');
  else if (k === 'Enter' && t.matches('[data-fid]')) { e.preventDefault(); S.kb = true; ACT.fopen(t.dataset.fid); }
  else if ((k === 'ArrowDown' || k === 'ArrowUp') && t.matches('[data-fid]')) { const n = k === 'ArrowDown' ? t.nextElementSibling : t.previousElementSibling; if (n && n.dataset.fid) { e.preventDefault(); S.sel = [+n.dataset.fid]; S.kb = true; renderBench(); } }
});
document.addEventListener('focusout', e => { if (!rendering && e.target.id === 'w-ren' && S.ren != null && +e.target.dataset.ren === S.ren) ACT.frenok(e.target.value); });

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
  [['Web V1','apps/ui · Vue 2|web only'],['Web V2','apps/ui-v2.0 · Vue 3|served at /ui-v2/'],['Desktop app','Tauri 2|Windows · Linux'],['Mobile app','Capacitor 9|Android · iOS, phone + tab'],['CLI','apps/cli · Go|scripts, headless']].forEach(([t, s], i) => o += box(cx(i), 40, 190, 84, t, s, i === 2 || i === 3 ? 'new' : ''));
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
  seg($('#c-nav'), [['v2','UI 2.0 final design + native'],['rel','Released ' + RL.version]], S.nav, 'x');
  $('#c-nav').querySelectorAll('button').forEach(b => { b.removeAttribute('data-k'); b.dataset.nav = b.dataset.v; });
  let groups, entry, shell;
  if (S.nav === 'v2') {
    const gl = ['core','ai','system','admin','native'];
    groups = gl.map(g => ({ t: E.groups[g], leaves: E.screens.filter(s => s.g === g && !s.hidden).map(s => ({ t: s.t, sub: s.r + (s.only ? '  (' + s.only.map(p => PL[p].name.split(' ')[0]).join(', ') + ')' : ''), open: 'v2:' + s.id })) }));
    entry = [['First-run setup','v2:welcome'],['Find your NAS','v2:pair'],['Sign in','v2:login'],['Accept invitation','v2:accept']]; shell = ['App shell','curved sidebar · tab bar'];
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
  $('#sitemap').innerHTML = svgEl(1160, H, (S.nav === 'v2' ? 'UI 2.0 final design' : 'Release ' + RL.version) + ' navigation map', o, 900);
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
  const model = [['o_users (extend)','id, username, password, role, email, nickname, avatar, created_at, updated_at','status, invited_by, last_seen_at · later: mfa_secret, quota_gb'],['invitations','','id, email, role, token_sha256, scopes json, quota_gb, expires_at, status, created_by, accepted_user_id, created_at'],['roles','','id, name, preset, permissions json (area → level), locked'],['sessions','','session_id (the one in the token’s jti), user_id, device_name, platform, ip, via (lan | connect), last_seen_at, revoked_at'],['audit_events','','id, at, actor_id, action, target_type, target_id, detail json, ip (append-only)'],['share_members','','share_id, user_id, level (read | write), granted_by, granted_at']];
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
  $('#facts').innerHTML = [[RL.screens.length,'screens in release ' + RL.version + ', captured'],[E.screens.filter(s => !s.hidden).length,'screens in the UI 2.0 final design'],[E.platforms.length,'platforms: web, Windows, Linux, Android, iOS'],[nw.size,'new endpoints proposed']].map(([b, s]) => `<div class="fact"><b>${b}</b><span>${s}</span></div>`).join('');
}

function releaseSection() {
  $('#cmptab').innerHTML = `<thead><tr><th>Area</th><th>Release ${RL.version} today</th><th>UI 2.0 final design</th><th>What changes</th></tr></thead><tbody>${RL.compare.map(r => `<tr>${r.map((c, i) => `<td data-l="${['Area','Release','UI 2.0 final design','Change'][i]}">${i ? esc(c) : `<b>${esc(c)}</b>`}</td>`).join('')}</tr>`).join('')}</tbody>`;
  $('#findings').innerHTML = RL.findings.map(([t, d, id]) => `<li><b>${esc(t)}.</b> ${esc(d)} <button class="chip" data-rs="${id}">See ${esc(RS[id].t)}</button></li>`).join('');
  $('#gallery').innerHTML = RL.screens.map(s => { const d = s.only || 'desktop'; return `<figure class="gal"><button type="button" class="galimg" data-rs="${s.id}" aria-label="Open ${esc(s.t)} on the bench"><img loading="lazy" src="release/${relImg(s, d)}.webp" alt="${esc(s.t)}" width="${RL.dims[d][0]}" height="${RL.dims[d][1]}"></button>
    <figcaption><h3>${esc(s.t)}</h3><p class="note"><code>${esc(s.route)}</code> · ${esc(s.open)}</p><ul>${s.el.map(x => `<li>${esc(x)}</li>`).join('')}</ul>${s.api.length ? `<p class="note">API: ${s.api.map(x => `<code>${x[0]} ${esc(x[1])}</code>`).join(', ')}</p>` : ''}${s.tablet || s.phone ? `<p class="note">Also captured on ${[s.tablet && 'tablet', s.phone && 'phone'].filter(Boolean).join(' and ')}.</p>` : ''}</figcaption></figure>`; }).join('');
}

/* ---------- boot ---------- */
releaseSection(); tables(); ecomap(); arch(); invstate(); drawFlow(); drawSitemap(); renderBench();
const ro = new ResizeObserver(fit); ro.observe($('#stage'));
const links = [...document.querySelectorAll('#secnav a')];
const io = new IntersectionObserver(es => es.forEach(en => { if (en.isIntersecting) links.forEach(a => a.classList.toggle('on', a.getAttribute('href') === '#' + en.target.id)); }), { rootMargin: '-45% 0px -50% 0px' });
document.querySelectorAll('section[id]').forEach(s => io.observe(s));
}
