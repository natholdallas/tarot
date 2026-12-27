// System notification helpers for Web and Tauri. Web notifications only cover
// the running page; offline Web Push is out of scope. The Tauri plugin is
// imported dynamically because it only exists in the Tauri webview runtime.

type NotificationPermissionState = 'granted' | 'denied' | 'default'

function inTauri(): boolean {
  return typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window
}

export function notificationsSupported(): boolean {
  if (inTauri()) return true
  return typeof window !== 'undefined' && 'Notification' in window
}

export async function notificationPermission(): Promise<NotificationPermissionState> {
  if (inTauri()) {
    try {
      const plugin = await import('@tauri-apps/plugin-notification')
      return (await plugin.isPermissionGranted()) ? 'granted' : 'default'
    } catch {
      return 'default'
    }
  }
  if (typeof window === 'undefined' || !('Notification' in window)) return 'default'
  return Notification.permission
}

export async function requestNotifications(): Promise<boolean> {
  if (inTauri()) {
    try {
      const plugin = await import('@tauri-apps/plugin-notification')
      if (await plugin.isPermissionGranted()) return true
      return (await plugin.requestPermission()) === 'granted'
    } catch {
      return false
    }
  }
  if (typeof window === 'undefined' || !('Notification' in window)) return false
  if ((await Notification.requestPermission()) !== 'granted') return false
  if ('serviceWorker' in navigator) {
    try {
      await navigator.serviceWorker.register('/notify-sw.js')
    } catch {
      // The Notification constructor fallback still works without a worker.
    }
  }
  return true
}

async function activeRegistration(): Promise<ServiceWorkerRegistration | null> {
  if (typeof navigator === 'undefined' || !('serviceWorker' in navigator)) return null
  const timeout = Promise.withResolvers<null>()
  const timer = setTimeout(() => timeout.resolve(null), 1500)
  try {
    return await Promise.race([navigator.serviceWorker.ready, timeout.promise])
  } catch {
    return null
  } finally {
    clearTimeout(timer)
  }
}

export async function showNotification(title: string, body: string, url?: string): Promise<void> {
  if (inTauri()) {
    try {
      const plugin = await import('@tauri-apps/plugin-notification')
      await Promise.resolve(plugin.sendNotification({ title, body }))
    } catch {
      // Ignore missing native permission or plugin failures.
    }
    return
  }
  if (typeof window === 'undefined' || !('Notification' in window)) return
  if (Notification.permission !== 'granted') return
  const registration = await activeRegistration()
  if (registration?.active) {
    try {
      await registration.showNotification(title, { body, data: { url: url ?? '/' } })
      return
    } catch {
      // Fall back to the page-level Notification API.
    }
  }
  try {
    const notification = new Notification(title, { body })
    notification.onclick = () => {
      window.focus()
      if (url && window.location.pathname !== url) window.location.assign(url)
    }
  } catch {
    // Constructor notifications may be rejected outside a user gesture.
  }
}
