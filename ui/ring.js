// Notifications on a phone. Hench sends them to Apple or Google, locked so only this phone can read them.
import { api } from './lib.js'
import { st } from './app.js'

export const canRing = () => !!st.here.phone && !!st.here.pushKey && 'PushManager' in window && 'Notification' in window && 'serviceWorker' in navigator
export const rings = () => canRing() && Notification.permission === 'granted' && st.here.push
const key = s => Uint8Array.from(atob(s.replaceAll('-', '+').replaceAll('_', '/')), c => c.charCodeAt(0))
export async function ringOn() {
  if (await Notification.requestPermission() !== 'granted') throw new Error("The phone says no. On an iPhone it's under Settings, Apps, Hench, Notifications.") // first, or the tap doesn't count anymore
  await subscribe()
}
async function subscribe() {
  const w = await navigator.serviceWorker.ready, want = key(st.here.pushKey)
  let sub = await w.pushManager.getSubscription()
  const has = sub && new Uint8Array(sub.options.applicationServerKey || [])
  if (sub && has.length && String(has) !== String(want)) { await sub.unsubscribe(); sub = null } // from before Hench got a new key
  sub ||= await w.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: want })
  const text = JSON.stringify(sub)
  if (st.here.push && localStorage.ring === text) return
  await api('phone', { do: 'push', text })
  localStorage.ring = text
  st.here.push = true
}
export async function ringOff() {
  await api('phone', { do: 'push', text: '' })
  st.here.push = false
  localStorage.noRing = '1'
  await (await (await navigator.serviceWorker.ready).pushManager.getSubscription())?.unsubscribe()
}
// The address can change by itself, so it's looked at on every start.
export const keepRinging = () => canRing() && Notification.permission === 'granted' && !localStorage.noRing && subscribe().catch(() => {})
