import { useEffect, useRef, useState } from 'react'
import { describeError, streamChatMessage } from '../api/client'
import { AlertIcon, SendIcon, SparklesIcon } from '../components/Icons'
import type {
  ChatEvent,
  ChatMessage,
  TrainingPlan,
  UserProfile,
} from '../types'

interface ChatViewProps {
  profile: UserProfile
  activePlan?: TrainingPlan
  messages: ChatMessage[]
  setMessages: React.Dispatch<React.SetStateAction<ChatMessage[]>>
  onReloadMessages: () => Promise<void>
  onOpenPlan: () => void
}

const SESSION_ID = 'default'
const QUICK_PROMPTS = [
  '复盘我的最近训练，给出下周建议',
  '我该怎么渐进超负荷？',
  '今天状态一般，训练要怎么调整？',
]

export function ChatView({
  profile,
  activePlan,
  messages,
  setMessages,
  onReloadMessages,
  onOpenPlan,
}: ChatViewProps) {
  const [input, setInput] = useState('')
  const [sending, setSending] = useState(false)
  const [streaming, setStreaming] = useState('')
  const [error, setError] = useState('')
  const scrollRef = useRef<HTMLDivElement | null>(null)
  const controllerRef = useRef<AbortController | null>(null)

  useEffect(() => {
    const node = scrollRef.current
    if (!node) return
    node.scrollTo({ top: node.scrollHeight, behavior: 'smooth' })
  }, [messages, streaming, sending])

  // Abort an in-flight stream when the view unmounts.
  useEffect(() => {
    return () => {
      controllerRef.current?.abort()
    }
  }, [])

  const send = async (rawText?: string) => {
    const content = (rawText ?? input).trim()
    if (!content || sending) return

    setInput('')
    setError('')
    setSending(true)
    setStreaming('')

    const optimisticUser: ChatMessage = {
      id: `optimistic-user-${Date.now()}`,
      session_id: SESSION_ID,
      role: 'user',
      content,
      created_at: new Date().toISOString(),
      optimistic: true,
    }
    setMessages((current) => [...current, optimisticUser])

    const controller = new AbortController()
    controllerRef.current = controller

    let fullReply = ''
    let finalMessage: ChatMessage | undefined
    try {
      await streamChatMessage(
        SESSION_ID,
        content,
        (event: ChatEvent) => {
          if (event.delta) {
            fullReply += event.delta
            setStreaming(fullReply)
          }
          if (event.done && event.message) {
            finalMessage = event.message
          }
        },
        controller.signal,
      )

      if (!finalMessage) {
        throw new Error('回复未完成，请重试')
      }
      setMessages((current) => [...current, finalMessage as ChatMessage])
    } catch (sendError) {
      // Roll back optimistic bubbles and resync with server history. A cut
      // stream or a missing done frame must never leave a fake reply behind.
      setMessages((current) => current.filter((message) => !message.optimistic))
      if (sendError instanceof DOMException && sendError.name === 'AbortError') {
        setError('已停止生成')
      } else {
        setError(describeError(sendError))
      }
      await onReloadMessages()
    } finally {
      if (controllerRef.current === controller) {
        controllerRef.current = null
      }
      setStreaming('')
      setSending(false)
    }
  }

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    void send()
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div ref={scrollRef} className="no-scrollbar flex-1 overflow-y-auto px-4 pb-4 pt-3">
        {messages.length === 0 && !streaming && (
          <div className="mb-5 space-y-4">
            <div className="rounded-[26px] bg-gradient-to-br from-jade-800 to-jade-600 p-5 text-white shadow-[0_18px_45px_rgba(22,68,48,.22)]">
              <div className="mb-3 flex items-center gap-2 text-xs font-semibold text-jade-100">
                <SparklesIcon className="h-4 w-4" />
                你的档案已注入教练上下文
              </div>
              <h2 className="text-xl font-black tracking-tight">
                {profile.goal} · 每周 {profile.days_per_week} 天
              </h2>
              <p className="mt-2 text-sm leading-6 text-jade-50/80">
                {activePlan
                  ? `当前计划「${activePlan.name}」和训练记录都会参与复盘。`
                  : '先生成一份训练计划，再开始记录训练，我会逐步帮你调整负荷。'}
              </p>
              {!activePlan && (
                <button
                  type="button"
                  onClick={onOpenPlan}
                  className="mt-4 rounded-xl bg-white px-4 py-2 text-sm font-bold text-jade-800"
                >
                  去生成计划
                </button>
              )}
            </div>

            <div className="card rounded-[24px] p-4">
              <p className="mb-3 text-xs font-bold uppercase tracking-[0.16em] text-jade-800/45">
                可以这样问我
              </p>
              <div className="space-y-2">
                {QUICK_PROMPTS.map((prompt) => (
                  <button
                    key={prompt}
                    type="button"
                    onClick={() => void send(prompt)}
                    className="w-full rounded-2xl bg-jade-50 px-4 py-3 text-left text-sm font-semibold text-jade-800 transition hover:bg-jade-100"
                  >
                    {prompt}
                  </button>
                ))}
              </div>
            </div>
          </div>
        )}

        <div className="space-y-3">
          {messages.map((message) => {
            const isUser = message.role === 'user'
            return (
              <div
                key={message.id}
                className={`flex ${isUser ? 'justify-end' : 'justify-start'}`}
              >
                {!isUser && (
                  <div className="mr-2.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-jade-700 text-xs font-black text-white shadow-sm">
                    J
                  </div>
                )}
                <div
                  className={`max-w-[82%] whitespace-pre-wrap rounded-[20px] px-4 py-3 text-sm leading-6 ${
                    isUser
                      ? 'rounded-br-md bg-jade-700 text-white shadow-[0_8px_18px_rgba(25,86,58,.18)]'
                      : 'rounded-bl-md border border-jade-900/8 bg-white text-ink shadow-sm'
                  }`}
                >
                  {message.content}
                </div>
              </div>
            )
          })}

          {(streaming || sending) && (
            <div className="flex justify-start">
              <div className="mr-2.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-jade-700 text-xs font-black text-white shadow-sm">
                J
              </div>
              <div className="max-w-[82%] whitespace-pre-wrap rounded-[20px] rounded-bl-md border border-jade-900/8 bg-white px-4 py-3 text-sm leading-6 text-ink shadow-sm">
                {streaming ? (
                  <span className="chat-streaming">{streaming}</span>
                ) : (
                  <span className="flex items-center gap-2 text-jade-800/55">
                    <span className="h-2 w-2 animate-bounce rounded-full bg-jade-500 [animation-delay:-.2s]" />
                    <span className="h-2 w-2 animate-bounce rounded-full bg-jade-500 [animation-delay:-.1s]" />
                    <span className="h-2 w-2 animate-bounce rounded-full bg-jade-500" />
                  </span>
                )}
              </div>
            </div>
          )}
        </div>

        {error && (
          <div className="mt-4 flex items-start gap-2 rounded-2xl bg-red-50 p-3 text-sm text-red-700">
            <AlertIcon className="mt-0.5 h-4 w-4 shrink-0" />
            <span>{error}</span>
          </div>
        )}
      </div>

      <div className="border-t border-jade-900/6 bg-white/90 px-4 pb-3 pt-3 backdrop-blur-xl">
        {messages.length > 0 && (
          <div className="no-scrollbar -mx-1 mb-2.5 flex gap-2 overflow-x-auto px-1 pb-1">
            {QUICK_PROMPTS.slice(0, 2).map((prompt) => (
              <button
                key={prompt}
                type="button"
                disabled={sending}
                onClick={() => void send(prompt)}
                className="shrink-0 rounded-full border border-jade-200 bg-jade-50 px-3 py-1.5 text-xs font-semibold text-jade-800 disabled:opacity-50"
              >
                {prompt}
              </button>
            ))}
          </div>
        )}
        <form onSubmit={handleSubmit} className="flex items-end gap-2">
          <textarea
            value={input}
            onChange={(event) => setInput(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter' && !event.shiftKey) {
                event.preventDefault()
                void send()
              }
            }}
            rows={1}
            placeholder="告诉教练你的训练感受…"
            className="field max-h-28 min-h-[46px] flex-1 resize-none rounded-2xl py-3 leading-5"
          />
          {sending ? (
            <button
              type="button"
              onClick={() => controllerRef.current?.abort()}
              aria-label="停止生成"
              className="flex h-[46px] w-[46px] shrink-0 items-center justify-center rounded-2xl bg-jade-100 text-jade-800 transition hover:bg-jade-200"
            >
              <span className="block h-3 w-3 rounded-[2px] bg-current" />
            </button>
          ) : (
            <button
              type="submit"
              disabled={!input.trim()}
              aria-label="发送消息"
              className="flex h-[46px] w-[46px] shrink-0 items-center justify-center rounded-2xl bg-jade-700 text-white shadow-[0_8px_20px_rgba(25,86,58,.23)] transition enabled:hover:bg-jade-800 disabled:cursor-not-allowed disabled:bg-jade-200"
            >
              <SendIcon className="h-5 w-5" />
            </button>
          )}
        </form>
      </div>
    </div>
  )
}
