import type { Config } from '@sdk/client/usr'

export const DEFAULT_MEDIA_MAX_MB = 10
export const DEFAULT_AVATAR_MAX_MB = 2
export const DEFAULT_FILE_MAX_MB = 20480
export const UPLOAD_MAX_ATTACHMENTS = 9
export const MAX_IMAGE_DIMENSION = 4096
export const IMAGE_UPLOAD_EXTS = ['.jpg', '.jpeg', '.png', '.webp', '.gif']
export const VIDEO_UPLOAD_EXTS = ['.mp4', '.webm', '.mov', '.m4v']

export function fileExtension(name: string): string {
  const dot = name.lastIndexOf('.')
  return dot >= 0 ? name.slice(dot).toLowerCase() : ''
}

export function uploadKindOf(file: File): 'image' | 'video' | 'file' {
  const ext = fileExtension(file.name)
  if (IMAGE_UPLOAD_EXTS.includes(ext)) return 'image'
  if (VIDEO_UPLOAD_EXTS.includes(ext)) return 'video'
  return 'file'
}

export function mediaMaxMB(cfg: Pick<Config, 'mediaMaxSize'>): number {
  return cfg.mediaMaxSize > 0 ? cfg.mediaMaxSize : DEFAULT_MEDIA_MAX_MB
}

export function avatarMaxMB(cfg: Pick<Config, 'avatarMaxSize'>): number {
  return cfg.avatarMaxSize > 0 ? cfg.avatarMaxSize : DEFAULT_AVATAR_MAX_MB
}

export function fileMaxMB(cfg: Pick<Config, 'fileMaxSize'>): number {
  return cfg.fileMaxSize > 0 ? cfg.fileMaxSize : DEFAULT_FILE_MAX_MB
}

const BYTE_UNITS = ['KB', 'MB', 'GB', 'TB'] as const

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  let value = bytes / 1024
  let unit: (typeof BYTE_UNITS)[number] = BYTE_UNITS[0]
  for (let i = 1; i < BYTE_UNITS.length && value >= 1024; i++) {
    value /= 1024
    unit = BYTE_UNITS[i] ?? unit
  }
  return `${value.toFixed(1)} ${unit}`
}

export type UploadHint = { key: string; params?: Record<string, string> }

export function uploadErrorHint(err: unknown, limitBytes: number): UploadHint | null {
  const info = err && typeof err === 'object' ? (err as { status?: number; code?: string }) : {}
  if (info.status === 413 || info.code === 'err.upload.too.large') {
    return { key: 'upload.too.large', params: { size: formatBytes(limitBytes) } }
  }
  if (info.code === 'err.upload.invalid.type') return { key: 'upload.invalid.type' }
  if (info.code === 'err.attachment.invalid' || info.code === 'err.invalid.media') {
    return { key: 'upload.invalid.attachment' }
  }
  return null
}
