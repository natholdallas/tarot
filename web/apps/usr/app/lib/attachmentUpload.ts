import { api } from '@sdk/client/usr'
import type { AttachmentUploadOut } from '@sdk/client/usr'

export const UPLOAD_CHUNK_TIMEOUT_MS = 10 * 60 * 1000

const CHUNK_MAX_ATTEMPTS = 4
const CHUNK_RETRY_DELAYS = [1000, 2000, 4000]

export type AttachmentUploadTask = {
  id: number
  name: string
  size: number
  chunkSize: number
  offset: number
  percent: number
  status: 'uploading' | 'failed'
}

type OnTask = (task: AttachmentUploadTask) => void

function statusOf(err: unknown): number | undefined {
  if (err && typeof err === 'object' && 'status' in err && typeof err.status === 'number') return err.status
  return undefined
}

function retryable(err: unknown): boolean {
  const status = statusOf(err)
  if (status === undefined) return true
  return status === 408 || status === 409 || status === 425 || status === 429 || status >= 500
}

function percentOf(offset: number, size: number): number {
  return size === 0 ? 100 : Math.min(100, Math.floor((offset / size) * 100))
}

function sleep(ms: number): Promise<void> {
  const { promise, resolve } = Promise.withResolvers<undefined>()
  setTimeout(() => resolve(undefined), ms)
  return promise.then(() => undefined)
}

async function runChunks(file: File, task: AttachmentUploadTask, onTask: OnTask): Promise<AttachmentUploadOut> {
  let offset = task.offset
  while (offset < task.size) {
    let sent = false
    let lastErr: unknown
    for (let attempt = 0; attempt < CHUNK_MAX_ATTEMPTS; attempt++) {
      if (attempt > 0) {
        await sleep(CHUNK_RETRY_DELAYS[attempt - 1] ?? CHUNK_RETRY_DELAYS[CHUNK_RETRY_DELAYS.length - 1]!)
        try {
          const server = await api.attachment.getUpload(task.id, { meta: { silent: true } })
          offset = server.offset
          const percent = percentOf(offset, task.size)
          onTask({ ...task, offset, percent, status: 'uploading' })
          if (offset >= task.size) {
            sent = true
            break
          }
        } catch (err) {
          lastErr = err
          if (!retryable(err)) throw err
          continue
        }
      }
      const slice = file.slice(offset, offset + task.chunkSize)
      const chunk = new File([slice], 'chunk', { type: 'application/octet-stream' })
      try {
        const res = await api.attachment.uploadChunk(
          task.id,
          { chunk, offset },
          { meta: { silent: true }, timeout: UPLOAD_CHUNK_TIMEOUT_MS },
        )
        offset = res.offset
        const percent = percentOf(offset, task.size)
        onTask({ ...task, offset, percent, status: 'uploading' })
        sent = true
        break
      } catch (err) {
        lastErr = err
        if (!retryable(err)) throw err
      }
    }
    if (!sent) throw lastErr ?? new Error('chunk upload failed')
  }
  return api.attachment.completeUpload(task.id, { meta: { silent: true } })
}

export async function startAttachmentUpload(file: File, onTask: OnTask): Promise<AttachmentUploadOut> {
  const session = await api.attachment.createUpload({ name: file.name, size: file.size }, { meta: { silent: true } })
  const task: AttachmentUploadTask = {
    id: session.id,
    name: session.name,
    size: session.size,
    chunkSize: session.chunkSize,
    offset: session.offset,
    percent: percentOf(session.offset, session.size),
    status: 'uploading',
  }
  onTask({ ...task })
  return runChunks(file, task, onTask)
}

export async function retryAttachmentUpload(
  file: File,
  task: AttachmentUploadTask,
  onTask: OnTask,
): Promise<AttachmentUploadOut> {
  let session
  try {
    session = await api.attachment.getUpload(task.id, { meta: { silent: true } })
  } catch (err) {
    if (statusOf(err) === 404) return startAttachmentUpload(file, onTask)
    throw err
  }
  const next: AttachmentUploadTask = {
    ...task,
    name: session.name,
    size: session.size,
    chunkSize: session.chunkSize,
    offset: session.offset,
    percent: percentOf(session.offset, session.size),
    status: 'uploading',
  }
  onTask({ ...next })
  return runChunks(file, next, onTask)
}

export async function cancelAttachmentUpload(id: number): Promise<void> {
  try {
    await api.attachment.cancelUpload(id, { meta: { silent: true } })
  } catch {
    /* best effort: the server cleans the session up after 24 hours */
  }
}
