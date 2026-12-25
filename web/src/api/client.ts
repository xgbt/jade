import { Capacitor } from '@capacitor/core'
import type {
  ApiErrorPayload,
  ChatEvent,
  ChatMessage,
  TrainingPlan,
  UserProfile,
  WorkoutLog,
} from '../types'

const configuredBase = (import.meta.env.VITE_API_BASE as string | undefined)?.replace(/\/$/, '')

export const API_BASE =
  configuredBase ||
  (Capacitor.isNativePlatform() ? 'http://10.0.2.2:8000' : '')

export class ApiError extends Error {
  status: number
  reason: string
  payload?: ApiErrorPayload

  constructor(status: number, message: string, reason = '', payload?: ApiErrorPayload) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.reason = reason
    this.payload = payload
  }
}

async function readError(response: Response): Promise<ApiError> {
  let payload: ApiErrorPayload | undefined
  try {
    payload = (await response.json()) as ApiErrorPayload
  } catch {
    // The server may return an empty body or a non-JSON proxy error.
  }
  return new ApiError(
    response.status,
    payload?.message || `请求失败（${response.status}）`,
    payload?.reason || '',
    payload,
  )
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...init,
    headers: {
      Accept: 'application/json',
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...init?.headers,
    },
  })
  if (!response.ok) {
    throw await readError(response)
  }
  if (response.status === 204) {
    return undefined as T
  }
  return (await response.json()) as T
}

export async function getProfile(): Promise<UserProfile | null> {
  try {
    const data = await request<{ profile?: UserProfile }>('/v1/fitness/profile')
    return data.profile ?? null
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      return null
    }
    throw error
  }
}

export async function saveProfile(profile: UserProfile): Promise<UserProfile> {
  const data = await request<{ profile?: UserProfile }>('/v1/fitness/profile', {
    method: 'PUT',
    body: JSON.stringify(profile),
  })
  if (!data.profile) {
    throw new ApiError(502, '服务端未返回身体档案')
  }
  return data.profile
}

export async function listTrainingPlans(): Promise<TrainingPlan[]> {
  const data = await request<{ plans?: TrainingPlan[] }>('/v1/fitness/plans?page_size=30')
  return data.plans ?? []
}

export async function generateTrainingPlan(): Promise<TrainingPlan> {
  const data = await request<{ plan?: TrainingPlan }>('/v1/fitness/plans/generate', {
    method: 'POST',
    body: JSON.stringify({}),
  })
  if (!data.plan) {
    throw new ApiError(502, '服务端未返回训练计划')
  }
  return data.plan
}

export async function listWorkoutLogs(): Promise<WorkoutLog[]> {
  const data = await request<{ logs?: WorkoutLog[] }>('/v1/fitness/workouts?page_size=100')
  return data.logs ?? []
}

export async function createWorkoutLog(log: {
  plan_id: string
  exercise: string
  weight_kg: number
  reps: number
  rpe: number
}): Promise<WorkoutLog> {
  const data = await request<{ log?: WorkoutLog }>('/v1/fitness/workouts', {
    method: 'POST',
    body: JSON.stringify(log),
  })
  if (!data.log) {
    throw new ApiError(502, '服务端未返回训练记录')
  }
  return data.log
}

export function deleteWorkoutLog(id: string): Promise<void> {
  return request<void>(`/v1/fitness/workouts/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

export async function listChatMessages(sessionId: string): Promise<ChatMessage[]> {
  const data = await request<{ messages?: ChatMessage[] }>(
    `/v1/fitness/chat/messages?session_id=${encodeURIComponent(sessionId)}&page_size=80`,
  )
  return data.messages ?? []
}

export async function streamChatMessage(
  sessionId: string,
  content: string,
  onEvent: (event: ChatEvent) => void,
  signal?: AbortSignal,
): Promise<void> {
  const response = await fetch(`${API_BASE}/v1/fitness/chat/stream`, {
    method: 'POST',
    headers: {
      Accept: 'text/event-stream',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({ session_id: sessionId, content }),
    signal,
  })
  if (!response.ok) {
    throw await readError(response)
  }
  if (!response.body) {
    throw new ApiError(502, '服务端未返回流式响应')
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let sawDone = false

  const dispatch = (block: string) => {
    let eventName = 'message'
    const dataLines: string[] = []
    for (const rawLine of block.split('\n')) {
      const line = rawLine.replace(/\r$/, '')
      if (line.startsWith('event:')) {
        eventName = line.slice(6).trim()
      } else if (line.startsWith('data:')) {
        dataLines.push(line.slice(5).trimStart())
      }
    }
    if (dataLines.length === 0) return
    const rawData = dataLines.join('\n')
    const parsed = JSON.parse(rawData) as ChatEvent & ApiErrorPayload
    if (eventName === 'error') {
      throw new ApiError(
        Number(parsed.code) || 500,
        parsed.message || 'AI 教练回复失败',
        parsed.reason || '',
        parsed,
      )
    }
    if (parsed.done) {
      sawDone = true
    }
    onEvent(parsed)
  }

  try {
    while (true) {
      const { value, done } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      let boundary = buffer.indexOf('\n\n')
      while (boundary >= 0) {
        const block = buffer.slice(0, boundary)
        buffer = buffer.slice(boundary + 2)
        if (block.trim()) dispatch(block)
        boundary = buffer.indexOf('\n\n')
      }
    }
    buffer += decoder.decode()
    if (buffer.trim()) dispatch(buffer)
  } finally {
    reader.releaseLock()
  }

  // A stream that ends without the final { done: true } frame was cut off.
  // Callers must treat the partial reply as failed and resync with history.
  if (!sawDone) {
    throw new ApiError(502, '连接中断，回复未完成，请重试')
  }
}

export function describeError(error: unknown): string {
  if (error instanceof ApiError) {
    return error.message
  }
  if (error instanceof Error) {
    return error.message
  }
  return '发生未知错误，请稍后重试'
}
