const { app, BrowserWindow, ipcMain, Tray, Menu, nativeImage, Notification, screen, shell, net } = require('electron');
const crypto = require('crypto');
const http = require('http');
const path = require('path');
const fs = require('fs');

app.commandLine.appendSwitch('autoplay-policy', 'no-user-gesture-required');
app.setAppUserModelId('com.byeolbit.fishing');
const CHROME_UA = `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/${process.versions.chrome} Safari/537.36`;
app.userAgentFallback = CHROME_UA;

/* 유튜브는 내 PC 파일(file://)에서 열린 화면에서는 재생을 거부해요.
   그래서 이 PC 안에서만 접속되는 작은 웹 주소(127.0.0.1)로 게임을 열어요. */
const PORT = 47231;
let BASE = null;
function startServer() {
  return new Promise(res => {
    const srv = http.createServer((req, resp) => {
      const u = (req.url || '/').split('?')[0];
      if (u === '/blank.html') { resp.writeHead(200, { 'content-type': 'text/html; charset=utf-8' }); resp.end('<!doctype html><title>.</title>'); return; }
      const f = (u === '/' || u === '/index.html') ? 'index.html' : null;
      if (!f || req.method !== 'GET') { resp.writeHead(404); resp.end(); return; }
      upd.loadedV = curV(); // 지금 내보내는 게임 버전을 기억해요
      fs.readFile(gameFile(), (e, d) => {
        if (e) { resp.writeHead(500); resp.end(); return; }
        resp.writeHead(200, { 'content-type': 'text/html; charset=utf-8', 'cache-control': 'no-store' }); resp.end(d);
      });
    });
    srv.on('error', () => res(null));
    srv.listen(PORT, '127.0.0.1', () => res(`http://127.0.0.1:${PORT}/`));
  });
}

/* ---------- 자동 업데이트 ----------
   GitHub 저장소(foxrainai/nakshidong)의 version.json을 확인해서, 더 새 게임 파일이 있으면
   받아서 검사(sha256)한 뒤 내 PC에 저장해 두고 그 파일로 게임을 열어요. */
const APP_VERSION = 5;                       // 앱 껍데기 버전 (위젯·트레이 등 앱 자체가 바뀔 때만 올려요)
const UPD_BASE = process.env.SF_UPDATE_BASE || 'https://raw.githubusercontent.com/foxrainai/nakshidong/main/';
const gameDir = () => path.join(app.getPath('userData'), 'game');
let bundledV = 1;
try { bundledV = JSON.parse(fs.readFileSync(path.join(__dirname, 'game-version.json'), 'utf8')).v | 0; } catch (e) {}
function cachedV() { try { if (!fs.existsSync(path.join(gameDir(), 'index.html'))) return 0; return JSON.parse(fs.readFileSync(path.join(gameDir(), 'version.json'), 'utf8')).v | 0; } catch (e) { return 0; } }
const curV = () => Math.max(bundledV, cachedV());
const gameFile = () => cachedV() > bundledV ? path.join(gameDir(), 'index.html') : path.join(__dirname, 'index.html');
const upd = { loadedV: 0, note: '', newApp: null, checking: false, startAt: Date.now() };
async function fetchT(url, ms) {
  const ac = new AbortController(); const t = setTimeout(() => ac.abort(), ms);
  try { const r = await net.fetch(url + (url.includes('?') ? '&' : '?') + 't=' + Date.now(), { signal: ac.signal, cache: 'no-store' }); if (!r.ok) throw new Error('http ' + r.status); return r; }
  finally { clearTimeout(t); }
}
async function checkUpdate(ms) {
  if (upd.checking) return false; upd.checking = true;
  try {
    const j = await (await fetchT(UPD_BASE + 'version.json', ms)).json();
    const v = j.v | 0, minApp = j.minApp | 0;
    if (minApp > APP_VERSION) { upd.newApp = { url: /^https:\/\//.test(j.appUrl || '') ? j.appUrl : 'https://github.com/foxrainai/nakshidong', note: String(j.appNote || '') }; return false; }
    if (v <= curV()) return false;
    const buf = Buffer.from(await (await fetchT(UPD_BASE + 'game/index.html', Math.max(ms, 30000))).arrayBuffer());
    const sha = crypto.createHash('sha256').update(buf).digest('hex');
    if (!j.sha256 || sha !== j.sha256) throw new Error('sha mismatch');
    if (buf.length < 50000 || !buf.includes(Buffer.from('<title>낚시동</title>'))) throw new Error('bad file');
    fs.mkdirSync(gameDir(), { recursive: true });
    const f = path.join(gameDir(), 'index.html');
    fs.writeFileSync(f + '.tmp', buf); fs.renameSync(f + '.tmp', f);
    fs.writeFileSync(path.join(gameDir(), 'version.json'), JSON.stringify({ v, note: String(j.note || '').slice(0, 200), at: Date.now() }));
    upd.note = String(j.note || '').slice(0, 200);
    return true;
  } catch (e) { return false; }
  finally { upd.checking = false; }
}
const updInfo = () => ({ launcher: !!(typeof launcherPath === 'function' && launcherPath()), v: upd.loadedV || curV(), latest: curV(), ready: curV() > upd.loadedV && upd.loadedV > 0, auto: Date.now() - upd.startAt < 60000, note: upd.note, newApp: upd.newApp, app: APP_VERSION });
function sendUpd() { if (win && !win.isDestroyed()) win.webContents.send('sf-update', updInfo()); if (tray) buildTray(); }
async function periodicCheck(manual) {
  const got = await checkUpdate(20000);
  if (got) {
    sendUpd();
    try { new Notification({ title: '낚시동', body: '새 업데이트가 준비됐어요' + (upd.note ? ' — ' + upd.note : ''), icon: appIcon || undefined }).show(); } catch (e) {}
  } else if (upd.newApp) sendUpd();
  else if (manual && win) win.webContents.send('sf-update', Object.assign(updInfo(), { none: true }));
}

/* 예전 버전(file://)에 저장된 진행 상황과 내 음악을 새 주소로 한 번만 옮겨요 */
async function migrate() {
  if (cfg.migrated || !BASE) return;
  const w = new BrowserWindow({ show: false, webPreferences: { contextIsolation: true } });
  try {
    await w.loadFile(path.join(__dirname, 'blank.html'));
    const ls = await w.webContents.executeJavaScript(`JSON.stringify(Object.fromEntries(Object.keys(localStorage).map(k=>[k,localStorage.getItem(k)])))`);
    const music = await w.webContents.executeJavaScript(`new Promise(res=>{try{const r=indexedDB.open('nakshi-bgm',1);r.onupgradeneeded=()=>{r.transaction.abort();res('[]')};r.onerror=()=>res('[]');r.onsuccess=()=>{const db=r.result;if(!db.objectStoreNames.contains('t')){res('[]');return}const g=db.transaction('t').objectStore('t').getAll();g.onsuccess=async()=>{let tot=0;const out=[];for(const t of g.result||[]){if(!t||!t.b)continue;tot+=t.b.size;if(tot>150e6)break;const b=new Uint8Array(await t.b.arrayBuffer());let s='';for(let i=0;i<b.length;i+=32768)s+=String.fromCharCode.apply(null,b.subarray(i,i+32768));out.push({id:t.id,n:t.n,o:t.o,ty:t.b.type,d:btoa(s)})}res(JSON.stringify(out))};g.onerror=()=>res('[]')}}catch(e){res('[]')}})`);
    await w.loadURL(BASE + 'blank.html');
    await w.webContents.executeJavaScript(`(()=>{const o=${JSON.stringify(ls)};const d=JSON.parse(o);if(!localStorage.getItem('starfish-v2'))for(const k in d)localStorage.setItem(k,d[k]);})()`);
    if (music && music !== '[]') {
      await w.webContents.executeJavaScript(`new Promise(res=>{const L=JSON.parse(${JSON.stringify(music)});const r=indexedDB.open('nakshi-bgm',1);r.onupgradeneeded=()=>r.result.createObjectStore('t',{keyPath:'id'});r.onerror=()=>res(0);r.onsuccess=()=>{const tx=r.result.transaction('t','readwrite'),st=tx.objectStore('t');for(const t of L){const s=atob(t.d),b=new Uint8Array(s.length);for(let i=0;i<s.length;i++)b[i]=s.charCodeAt(i);st.put({id:t.id,n:t.n,o:t.o,b:new Blob([b],{type:t.ty})})}tx.oncomplete=()=>res(1);tx.onerror=()=>res(0)}})`);
    }
    cfg.migrated = true; saveCfg();
  } catch (e) {}
  w.destroy();
}
if (!app.requestSingleInstanceLock()) { app.quit(); process.exit(0); }

const cfgPath = () => path.join(app.getPath('userData'), 'window.json');
let cfg = { opts: null, bounds: {} };
try { cfg = Object.assign(cfg, JSON.parse(fs.readFileSync(cfgPath(), 'utf8'))); } catch (e) {}
const saveCfg = () => { try { fs.writeFileSync(cfgPath(), JSON.stringify(cfg)); } catch (e) {} };

let win = null, tray = null, appIcon = null, trayItems = [], quitting = false, swapping = false;
const isWidget = o => !!(o && o.frame === false);

function createWindow() {
  const o = cfg.opts || {};
  const w = isWidget(o);
  const b = cfg.bounds[w ? 'w' : 'n'] || {};
  win = new BrowserWindow({
    title: '낚시동',
    width: b.width || o.width || 1200,
    height: b.height || o.height || 780,
    x: b.x, y: b.y,
    minWidth: o.minWidth || (w ? 320 : 420),
    minHeight: o.minHeight || (w ? 80 : 300),
    frame: !w,
    ...(w ? {} : { titleBarStyle: 'hidden', titleBarOverlay: { color: '#090e26', symbolColor: '#e8ecff', height: 44 } }), // 제목 표시줄 없이 창 버튼만 게임 상단에 겹쳐요
    transparent: !!(w && o.transparent),
    alwaysOnTop: !!(w && o.alwaysOnTop),
    hasShadow: w ? !!o.hasShadow : true,
    skipTaskbar: w,
    resizable: o.resizable !== false,
    autoHideMenuBar: true,
    backgroundColor: w ? '#00000000' : '#10122a',
    icon: appIcon || undefined,
    show: false,
    webPreferences: { preload: path.join(__dirname, 'preload.js'), contextIsolation: true, nodeIntegration: false, backgroundThrottling: false }
  });
  win.setMenu(null);
  if (w && o.alwaysOnTop) win.setAlwaysOnTop(true, 'floating');
  if (BASE) win.loadURL(BASE); else win.loadFile(path.join(__dirname, 'index.html'));
  win.once('ready-to-show', () => win.show());
  win.webContents.on('did-finish-load', () => { sendUpd(); });
  const remember = () => { if (!win || win.isDestroyed() || win.isMinimized()) return; cfg.bounds[w ? 'w' : 'n'] = win.getBounds(); saveCfg(); };
  win.on('moved', remember); win.on('resized', remember);
  win.webContents.setWindowOpenHandler(({ url }) => { if (/^https:\/\//.test(url)) shell.openExternal(url); return { action: 'deny' }; });
  win.webContents.on('will-navigate', (e, url) => { if (!(BASE && url.startsWith(BASE))) e.preventDefault(); });
  win.on('close', e => {
    if (quitting || swapping) return;
    // 위젯은 닫기 대신 트레이로 숨겨요
    if (isWidget(cfg.opts) && tray) { e.preventDefault(); win.hide(); }
  });
  win.on('closed', () => { win = null; if (!swapping && !quitting) app.quit(); });
}

function buildTray() {
  if (!tray) {
    tray = new Tray(appIcon || nativeImage.createEmpty());
    tray.on('click', () => { if (!win) return; if (win.isVisible()) win.focus(); else { win.show(); win.focus(); } });
  }
  const auto = app.getLoginItemSettings().openAtLogin;
  const items = trayItems.map((it, i) => it.type === 'separator' ? { type: 'separator' } : { label: String(it.label || ''), click: () => { if (win) win.webContents.send('sf-tray', i); } });
  items.push({ type: 'separator' },
    { label: `낚시동 v${curV()}${curV() > upd.loadedV && upd.loadedV ? ' (새 버전 준비됨)' : ''}`, enabled: false },
    { label: '업데이트 확인', click: () => periodicCheck(true) },
    { label: '윈도우 시작할 때 자동 실행', type: 'checkbox', checked: auto, click: m => app.setLoginItemSettings({ openAtLogin: m.checked }) },
    { label: '끝내기', click: () => { quitting = true; app.quit(); } });
  tray.setContextMenu(Menu.buildFromTemplate(items));
}

ipcMain.handle('sf-setIcon', (e, url) => {
  try { const img = nativeImage.createFromDataURL(String(url)); if (!img.isEmpty()) { appIcon = img; if (win) win.setIcon(img); if (tray) tray.setImage(img.resize({ width: 16, height: 16 })); } } catch (err) {}
  return true;
});
ipcMain.handle('sf-tray', (e, d) => {
  trayItems = Array.isArray(d.menu) ? d.menu.slice(0, 20) : [];
  buildTray();
  if (appIcon) tray.setImage(appIcon.resize({ width: 16, height: 16 }));
  tray.setToolTip(String(d.toolTip || '낚시동'));
  return true;
});
ipcMain.handle('sf-notify', (e, d) => {
  try { const n = new Notification({ title: '낚시동', body: String(d.body || '').slice(0, 300), icon: appIcon || undefined }); n.on('click', () => { if (win) { win.show(); win.focus(); } }); n.show(); } catch (err) {}
  return true;
});
const ytTitles = {};
ipcMain.handle('sf-yttitle', async (e, id) => {
  id = String(id || ''); if (!/^[A-Za-z0-9_-]{11}$/.test(id)) return '';
  if (ytTitles[id]) return ytTitles[id];
  try { const r = await fetchT('https://www.youtube.com/oembed?format=json&url=' + encodeURIComponent('https://www.youtube.com/watch?v=' + id), 8000); const j = await r.json(); return (ytTitles[id] = String(j.title || '').slice(0, 80)); } catch (err) { return ''; }
});
ipcMain.handle('sf-ytlogin', () => {
  const w = new BrowserWindow({ width: 520, height: 720, parent: win || undefined, title: '유튜브 로그인', autoHideMenuBar: true, icon: appIcon || undefined, webPreferences: { contextIsolation: true } });
  w.setMenu(null);
  w.webContents.setUserAgent(CHROME_UA);
  w.webContents.setWindowOpenHandler(() => ({ action: 'deny' }));
  w.loadURL('https://accounts.google.com/ServiceLogin?service=youtube&continue=' + encodeURIComponent('https://www.youtube.com/'));
  w.webContents.on('did-navigate', (e, u) => { if (/^https:\/\/(www\.)?youtube\.com\//.test(u)) { setTimeout(() => { if (!w.isDestroyed()) w.close(); if (win) win.webContents.send('sf-ytlogged'); }, 1200); } });
  return true;
});
const launcherPath = () => { try { const p = fs.readFileSync(path.join(path.dirname(process.execPath), 'launcher-path.txt'), 'utf8').trim(); return p && fs.existsSync(p) ? p : null; } catch (e) { return null; } };
ipcMain.handle('sf-update-info', () => Object.assign(updInfo(), { launcher: !!launcherPath() }));
ipcMain.handle('sf-relaunch', () => {
  const p = launcherPath(); if (!p) return false;
  try { require('child_process').spawn(p, [], { detached: true, stdio: 'ignore', cwd: path.dirname(p) }).unref(); } catch (e) { return false; }
  quitting = true; setTimeout(() => app.quit(), 300); return true;
});
ipcMain.handle('sf-update-check', () => { periodicCheck(true); return true; });
ipcMain.handle('sf-show', () => { if (win) { win.show(); win.focus(); } return true; });
ipcMain.handle('sf-hide', () => { if (win) win.hide(); return true; });
ipcMain.handle('sf-setOptions', (e, o) => {
  const before = isWidget(cfg.opts);
  cfg.opts = o && typeof o === 'object' ? o : null; saveCfg();
  if (before === isWidget(cfg.opts) || !win) return { applied: 'now' };
  // 테두리 여부가 바뀌면 창을 새로 만들어요 (진행 상황은 이미 저장돼 있어요)
  swapping = true;
  const old = win;
  setTimeout(() => { old.destroy(); createWindow(); swapping = false; }, 150);
  return { applied: 'now' };
});
ipcMain.handle('sf-place', (e, d) => {
  if (!win || !d) return true;
  const wa = screen.getDisplayMatching(win.getBounds()).workArea;
  const w = Math.round(d.width || win.getBounds().width), h = Math.round(d.height || win.getBounds().height);
  const key = isWidget(cfg.opts) ? 'w' : 'n';
  const saved = cfg.bounds[key];
  if (d.pin && win.isVisible()) {
    // 크기만 바꿀 때는 오른쪽 아래 모서리를 그대로 두고 커지거나 작아져요
    const c = win.getBounds();
    const x = Math.max(wa.x, Math.min(c.x + c.width - w, wa.x + wa.width - w));
    const y = Math.max(wa.y, Math.min(c.y + c.height - h, wa.y + wa.height - h));
    win.setBounds({ x, y, width: w, height: h }); return true;
  }
  if (!d.pin && saved && saved.x != null) {
    // 사용자가 옮겨 둔 자리가 있으면 그 자리를 지켜요 (크기만 바꿔요)
    win.setBounds({ x: saved.x, y: saved.y, width: w, height: h }); return true;
  }
  const m = d.margin || 0;
  win.setBounds({ x: wa.x + wa.width - w - m, y: wa.y + wa.height - h - m, width: w, height: h });
  return true;
});

app.on('second-instance', () => { if (win) { win.show(); win.focus(); } });
app.on('before-quit', () => { quitting = true; });
let booting = true;
app.whenReady().then(async () => {
  BASE = await startServer();
  await migrate();
  upd.startAt = Date.now();
  createWindow(); booting = false;
  // 창을 먼저 띄우고 업데이트는 뒤에서 확인해요. 켜고 1분 안에 새 버전을 받으면 바로 적용해요.
  if (BASE) checkUpdate(20000).then(got => { if (got || upd.newApp) sendUpd(); });
  setInterval(() => periodicCheck(false), 3 * 3600 * 1000);
});
app.on('window-all-closed', () => { if (!swapping && !booting) app.quit(); });
