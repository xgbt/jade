import type { JsonTime } from './types'

export function parseTimestamp(value?: JsonTime): Date | null {
  if (!value) return null
  if (typeof value === 'string') {
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? null : date
  }
  const seconds = Number(value.seconds ?? 0)
  if (!Number.isFinite(seconds) || seconds <= 0) return null
  return new Date(seconds * 1000 + Math.round((value.nanos ?? 0) / 1_000_000))
}

export function formatDateTime(value?: JsonTime): string {
  const date = parseTimestamp(value)
  if (!date) return '刚刚'
  const now = new Date()
  const sameDay = date.toDateString() === now.toDateString()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  const time = date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false })
  return sameDay ? `今天 ${time}` : `${month}-${day} ${time}`
}
