const { contextBridge, ipcRenderer } = require('electron');

let trayCbs = [];
ipcRenderer.on('sf-tray', (e, i) => { const f = trayCbs[i]; if (typeof f === 'function') try { f(); } catch (err) {} });
const all = { overlay: 'granted', 'menu-bar': 'granted', notifications: 'granted' };

contextBridge.exposeInMainWorld('sfDesk', {
  app: { dock: { setIcon: url => ipcRenderer.invoke('sf-setIcon', url) } },
  permissions: { state: async () => all, request: async () => all },
  window: {
    setOptions: o => ipcRenderer.invoke('sf-setOptions', JSON.parse(JSON.stringify(o || {}))),
    place: d => ipcRenderer.invoke('sf-place', JSON.parse(JSON.stringify(d || {}))),
    show: () => ipcRenderer.invoke('sf-show'),
    hide: () => ipcRenderer.invoke('sf-hide')
  },
  tray: {
    set: d => {
      const menu = Array.isArray(d && d.menu) ? d.menu : [];
      trayCbs = menu.map(m => m && m.click);
      return ipcRenderer.invoke('sf-tray', { toolTip: d && d.toolTip, menu: menu.map(m => m && m.type === 'separator' ? { type: 'separator' } : { label: String((m && m.label) || '') }) });
    }
  },
  notification: { show: d => ipcRenderer.invoke('sf-notify', { body: d && d.body }) },
  update: {
    info: () => ipcRenderer.invoke('sf-update-info'),
    check: () => ipcRenderer.invoke('sf-update-check'),
    relaunch: () => ipcRenderer.invoke('sf-relaunch'),
    on: cb => { ipcRenderer.on('sf-update', (e, d) => { try { cb(d); } catch (err) {} }); }
  },
  yt: {
    login: () => ipcRenderer.invoke('sf-ytlogin'),
    title: id => ipcRenderer.invoke('sf-yttitle', String(id)),
    onLogin: cb => { ipcRenderer.on('sf-ytlogged', () => { try { cb(); } catch (e) {} }); }
  }
});
