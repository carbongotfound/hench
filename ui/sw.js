// Runs on the phone: shows notifications, and says what to do when the main computer can't be reached. Nothing else is kept there.
const OFF = `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, viewport-fit=cover"><title>Hench</title>
<style>:root{color-scheme:dark}body{margin:0;min-height:100vh;display:grid;place-content:center;justify-items:center;text-align:center;gap:14px;padding:24px;box-sizing:border-box;background:#17181b;color:#f1f1ef;font:17px/1.5 system-ui}h1{font-size:28px;margin:0}p{margin:0;color:#b0b1b5;max-width:22em}b{color:#f1f1ef}button{font:600 17px system-ui;height:50px;padding:0 24px;border:0;border-radius:16px;background:#f1f1ef;color:#17181b;margin-top:10px}</style>
<h1>Can't reach your crew</h1><p><b>Is Tailscale on?</b> Open the Tailscale app on this phone and switch it on.</p><p><b>Is your main computer awake?</b> That's where they live.</p><button onclick="location.reload()">Try again</button>
<script>setInterval(()=>fetch('/api/here',{cache:'no-store'}).then(()=>location.reload(),()=>{}),4000)</script></html>`
self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', e => e.waitUntil(clients.claim()))
self.addEventListener('fetch', e => {
  if (e.request.mode === 'navigate') e.respondWith(fetch(e.request, { signal: AbortSignal.timeout(12000) }).catch(() => new Response(OFF, { headers: { 'Content-Type': 'text/html' } })))
})
self.addEventListener('push', e => { // iPhones from iOS 18.4 on show it without this
  const n = e.data.json().notification
  e.waitUntil(self.registration.showNotification(n.title, { body: n.body, tag: n.tag, icon: '/touch.png', data: n.navigate }))
})
self.addEventListener('notificationclick', e => {
  e.notification.close()
  e.waitUntil(clients.matchAll({ type: 'window' }).then(([w]) => { if (!w) return clients.openWindow(e.notification.data); w.postMessage({ chat: e.notification.data.split('#')[1] }); return w.focus() }))
})
