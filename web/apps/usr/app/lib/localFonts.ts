import { invoke } from '@tauri-apps/api/core'

let fontsPromise: Promise<string[]> | null = null

async function fetchSystemFonts(): Promise<string[]> {
  const fonts = await invoke<string[]>('list_system_fonts')
  return Array.from(new Set(fonts)).sort((a, b) => a.localeCompare(b))
}

export function listLocalFonts(): Promise<string[]> {
  if (!fontsPromise) {
    fontsPromise = fetchSystemFonts().catch((error: unknown) => {
      fontsPromise = null
      throw error
    })
  }
  return fontsPromise
}
