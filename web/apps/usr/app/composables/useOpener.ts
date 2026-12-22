import { openUrl } from '@tauri-apps/plugin-opener'

// Opens external links in the system browser: window.open on the web, the
// Tauri opener plugin inside the desktop/mobile shell. Only http(s) URLs pass.
export function useOpener() {
  function isTauri(): boolean {
    return typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window
  }

  async function openExternal(raw: string) {
    if (!/^https?:\/\//i.test(raw)) return
    if (isTauri()) {
      try {
        await openUrl(raw)
      } catch {
        // A failed OS hand-off must not break the click handler.
      }
      return
    }
    window.open(raw, '_blank', 'noopener,noreferrer')
  }

  return { isTauri, openExternal }
}
