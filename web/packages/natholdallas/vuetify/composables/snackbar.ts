import { useNuxtApp } from 'nuxt/app'
import { shallowReactive } from 'vue'

interface SnackbarItem {
  message: string
  color: string
  timeout: number
}

// Every caller shares one VSnackbar. Notifications are queued instead of
// overwritten: assigning `show = true` while it is already true does not
// restart VSnackbar's hide timer, so a second toast would inherit the first
// one's deadline and could vanish immediately.
export const snackbar = shallowReactive({
  show: false,
  message: '',
  color: '',
  timeout: 1000,
})

const queue: SnackbarItem[] = []
let active = false

function openNext() {
  const item = queue.shift()
  if (!item) {
    active = false
    return
  }
  active = true
  snackbar.message = item.message
  snackbar.color = item.color
  snackbar.timeout = item.timeout
  snackbar.show = true
}

// Called by ProviderSnackbar from VSnackbar's `after-leave`, i.e. only once the
// previous item has actually closed. Opening the next one earlier would keep
// `show` true across the update, so VSnackbar's timeout watcher never fires.
export function advanceSnackbar(): void {
  if (snackbar.show) return
  openNext()
}

function enqueue(item: SnackbarItem) {
  // Two quick identical notifications (double click, retry) are one toast.
  const last = queue[queue.length - 1]
  if (last && last.message === item.message && last.color === item.color) return
  queue.push(item)
  if (!active) openNext()
}

export function useSnackBar() {
  // The app's generated `$i18n` augmentation is not visible from this shared
  // package, so narrow it to the only member the toast layer needs.
  const i18n = useNuxtApp().$i18n as unknown as { t: (key: string) => string }
  const t = i18n.t
  return {
    success(msg: string = t('success')) {
      enqueue({ message: msg, color: 'green', timeout: 1000 })
    },
    error(msg: string = t('error')) {
      enqueue({ message: msg, color: 'red', timeout: 5000 })
    },
    warn(msg: string = t('warning')) {
      enqueue({ message: msg, color: 'amber', timeout: 5000 })
    },
    info(msg: string = t('blue')) {
      enqueue({ message: msg, color: 'info', timeout: 3000 })
    },
  }
}
