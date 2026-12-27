export const IMAGE_ACCEPT = ['image/jpeg', 'image/png', 'image/webp']
export const STICKER_ACCEPT = [...IMAGE_ACCEPT, 'image/gif']

export type ImageValidationError = 'type' | 'size' | 'dimensions'
export type ImageValidation = { width: number; height: number } | { error: ImageValidationError }

export type ImageOpts = {
  maxSize: number
  maxDimension: number
  accept?: string[]
}

type PreparedImage = { url: string; width: number; height: number } | { error: ImageValidationError }

// Bake the EXIF orientation into a plain bitmap before the cropper sees it.
// Browsers disagree on whether an <img> is auto-oriented (and the cropper has
// its own EXIF handling on top), which is what mirrored a user's avatar. An
// already-upright, EXIF-free source makes every crop path identical.
async function bakeOrientation(
  file: File,
  fallback: { width: number; height: number },
): Promise<{ url: string; width: number; height: number } | null> {
  try {
    const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
    const canvas = document.createElement('canvas')
    canvas.width = bitmap.width
    canvas.height = bitmap.height
    const ctx = canvas.getContext('2d')
    if (!ctx) {
      bitmap.close()
      return null
    }
    ctx.drawImage(bitmap, 0, 0)
    const { width, height } = canvas
    bitmap.close()
    const { promise, resolve } = Promise.withResolvers<Blob | null>()
    canvas.toBlob(resolve, 'image/png')
    const blob = await promise
    return blob ? { url: URL.createObjectURL(blob), width, height } : null
  } catch {
    // WebViews without createImageBitmap fall back to the raw file; the
    // cropper's own orientation pass still applies there.
    return { url: URL.createObjectURL(file), ...fallback }
  }
}

async function probeDimensions(file: File): Promise<{ width: number; height: number } | null> {
  try {
    const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
    const size = { width: bitmap.width, height: bitmap.height }
    bitmap.close()
    return size.width > 0 && size.height > 0 ? size : null
  } catch {
    return null
  }
}

// Validate an image upload before decoding the full bitmap: a tiny file can
// still expand into a multi-gigabyte bitmap, so oversize inputs are rejected
// before any object URL is created.
export async function validateImageFile(file: File, opts: ImageOpts): Promise<ImageValidation> {
  const accept = opts.accept ?? IMAGE_ACCEPT
  if (!accept.includes(file.type)) return { error: 'type' }
  if (file.size > opts.maxSize) return { error: 'size' }
  const size = await probeDimensions(file)
  if (!size) return { error: 'type' }
  if (size.width > opts.maxDimension || size.height > opts.maxDimension) return { error: 'dimensions' }
  return size
}

// Validate and produce an EXIF-corrected object URL plus its dimensions. The
// caller owns the URL and must revoke it when the dialog closes.
export async function prepareImageFile(file: File, opts: ImageOpts): Promise<PreparedImage> {
  const checked = await validateImageFile(file, opts)
  if ('error' in checked) return checked
  const baked = await bakeOrientation(file, checked)
  if (!baked) return { error: 'type' }
  return baked
}

const MAX_OUTPUT = 512

function limitOutput(source: HTMLCanvasElement, max: number): HTMLCanvasElement {
  const longest = Math.max(source.width, source.height)
  if (longest <= max) return source
  const scale = max / longest
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(source.width * scale))
  canvas.height = Math.max(1, Math.round(source.height * scale))
  const ctx = canvas.getContext('2d')
  if (!ctx) return source
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(source, 0, 0, canvas.width, canvas.height)
  return canvas
}

async function toBlob(canvas: HTMLCanvasElement, type: string, quality?: number): Promise<Blob | null> {
  const { promise, resolve } = Promise.withResolvers<Blob | null>()
  canvas.toBlob(resolve, type, quality)
  return promise
}

// Encode a cropped canvas as a downscaled WebP (falling back to PNG when the
// browser cannot encode WebP), named after the caller's prefix.
export async function canvasToFile(canvas: HTMLCanvasElement, prefix: string): Promise<File> {
  const output = limitOutput(canvas, MAX_OUTPUT)
  let blob = await toBlob(output, 'image/webp', 0.92)
  if (!blob) blob = await toBlob(output, 'image/png')
  if (!blob) throw new Error('canvas encoding failed')
  const ext = blob.type === 'image/webp' ? 'webp' : blob.type === 'image/jpeg' ? 'jpg' : 'png'
  return new File([blob], `${prefix}.${ext}`, { type: blob.type })
}
