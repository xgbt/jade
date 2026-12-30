import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  createWorkoutLog,
  deleteWorkoutLog,
  describeError,
  generateTrainingPlan,
  getProfile,
  listChatMessages,
  listTrainingPlans,
  listWorkoutLogs,
  saveProfile,
} from './api/client'
import { Onboarding } from './components/Onboarding'
import {
  AlertIcon,
  CoachIcon,
  LogIcon,
  PlanIcon,
  ProfileIcon,
  RefreshIcon,
} from './components/Icons'
import { ChatView } from './views/ChatView'
import { LogView } from './views/LogView'
import { PlanView } from './views/PlanView'
import { ProfileView } from './views/ProfileView'
import type {
  AppTab,
  ChatMessage,
  TrainingPlan,
  UserProfile,
  WorkoutLog,
} from './types'

const NAV_ITEMS: Array<{
  id: AppTab
  label: string
  icon: typeof CoachIcon
}> = [
  { id: 'coach', label: '教练', icon: CoachIcon },
  { id: 'plan', label: '计划', icon: PlanIcon },
  { id: 'log', label: '记录', icon: LogIcon },
  { id: 'profile', label: '我的', icon: ProfileIcon },
]

interface Toast {
  message: string
  tone: 'success' | 'error'
}

export default function App() {
  const [booting, setBooting] = useState(true)
  const [fatalError, setFatalError] = useState('')
  const [profile, setProfile] = useState<UserProfile | null>(null)
  const [plans, setPlans] = useState<TrainingPlan[]>([])
  const [logs, setLogs] = useState<WorkoutLog[]>([])
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [tab, setTab] = useState<AppTab>('coach')

  const [savingProfile, setSavingProfile] = useState(false)
  const [generatingPlan, setGeneratingPlan] = useState(false)
  const [savingLog, setSavingLog] = useState(false)
  const [toast, setToast] = useState<Toast | null>(null)

  const showToast = useCallback((message: string, tone: Toast['tone'] = 'success') => {
    setToast({ message, tone })
    window.setTimeout(() => {
      setToast((current) => (current?.message === message ? null : current))
    }, 2800)
  }, [])

  const loadWorkspace = useCallback(async (currentProfile: UserProfile) => {
    const [nextPlans, nextLogs, nextMessages] = await Promise.all([
      listTrainingPlans(),
      listWorkoutLogs(),
      listChatMessages('default'),
    ])
    setPlans(nextPlans)
    setLogs(nextLogs)
    setMessages(nextMessages)
    setProfile(currentProfile)
  }, [])

  const bootstrap = useCallback(async () => {
    setBooting(true)
    setFatalError('')
    try {
      const currentProfile = await getProfile()
      if (!currentProfile) {
        setProfile(null)
        return
      }
      await loadWorkspace(currentProfile)
    } catch (error) {
      setFatalError(describeError(error))
    } finally {
      setBooting(false)
    }
  }, [loadWorkspace])

  useEffect(() => {
    void bootstrap()
  }, [bootstrap])

  const handleSaveProfile = useCallback(
    async (nextProfile: UserProfile) => {
      setSavingProfile(true)
      try {
        const saved = await saveProfile(nextProfile)
        if (!profile) {
          await loadWorkspace(saved)
          setTab('plan')
          showToast('档案已建立，下一步生成训练计划')
        } else {
          setProfile(saved)
          showToast('身体档案已更新，后续建议将使用新数据')
        }
      } catch (error) {
        throw new Error(describeError(error))
      } finally {
        setSavingProfile(false)
      }
    },
    [loadWorkspace, profile, showToast],
  )

  const activePlan = useMemo(
    () => plans.find((plan) => plan.status === 'active'),
    [plans],
  )

  const handleGeneratePlan = useCallback(async () => {
    if (generatingPlan) return
    setGeneratingPlan(true)
    try {
      const generated = await generateTrainingPlan()
      setPlans((current) => [
        generated,
        ...current.map((plan) =>
          plan.status === 'active' ? { ...plan, status: 'archived' as const } : plan,
        ),
      ])
      setTab('plan')
      showToast('新训练计划已生成并设为当前计划')
    } catch (error) {
      showToast(describeError(error), 'error')
    } finally {
      setGeneratingPlan(false)
    }
  }, [generatingPlan, showToast])

  const handleCreateLog = useCallback(
    async (input: {
      plan_id: string
      exercise: string
      weight_kg: number
      reps: number
      rpe: number
    }) => {
      setSavingLog(true)
      try {
        const created = await createWorkoutLog(input)
        setLogs((current) => [created, ...current])
        showToast('训练记录已保存，将进入教练复盘上下文')
      } catch (error) {
        throw new Error(describeError(error))
      } finally {
        setSavingLog(false)
      }
    },
    [showToast],
  )

  const handleDeleteLog = useCallback(
    async (id: string) => {
      try {
        await deleteWorkoutLog(id)
        setLogs((current) => current.filter((log) => log.id !== id))
        showToast('训练记录已删除')
      } catch (error) {
        showToast(describeError(error), 'error')
      }
    },
    [showToast],
  )

  const reloadMessages = useCallback(async () => {
    try {
      setMessages(await listChatMessages('default'))
    } catch (error) {
      showToast(describeError(error), 'error')
    }
  }, [showToast])

  if (booting) {
    return (
      <div className="app-shell flex min-h-dvh items-center justify-center bg-gradient-to-b from-spotter-800 to-spotter-600 text-white">
        <div className="text-center">
          <div className="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-[22px] border border-white/20 bg-white/10 text-2xl font-black backdrop-blur">
            S
          </div>
          <div className="text-lg font-black tracking-[0.18em]">SPOTTER</div>
          <div className="mt-2 flex items-center justify-center gap-2 text-xs text-spotter-100/65">
            <RefreshIcon className="h-3.5 w-3.5 animate-spin" />
            正在同步你的训练闭环
          </div>
        </div>
      </div>
    )
  }

  if (fatalError) {
    return (
      <div className="app-shell flex min-h-dvh items-center justify-center px-5">
        <div className="card w-full rounded-[28px] p-6 text-center">
          <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-red-50 text-red-600">
            <AlertIcon className="h-6 w-6" />
          </div>
          <h1 className="mt-4 text-xl font-black text-ink">无法连接 Spotter 服务端</h1>
          <p className="mt-2 text-sm leading-6 text-spotter-900/55">{fatalError}</p>
          <button
            type="button"
            onClick={() => void bootstrap()}
            className="mt-5 w-full rounded-2xl bg-spotter-700 px-4 py-3 font-bold text-white"
          >
            重新连接
          </button>
        </div>
      </div>
    )
  }

  if (!profile) {
    return (
      <div className="app-shell min-h-dvh">
        <Onboarding saving={savingProfile} onSave={handleSaveProfile} />
      </div>
    )
  }

  return (
    <div className="app-shell flex h-dvh flex-col">
      <header className="safe-top shrink-0 border-b border-spotter-900/6 bg-white/82 px-4 pb-3 pt-3 backdrop-blur-xl">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2.5">
            <div className="flex h-9 w-9 items-center justify-center rounded-[13px] bg-spotter-700 text-sm font-black text-white shadow-[0_6px_16px_rgba(25,86,58,.2)]">
              S
            </div>
            <div>
              <div className="text-sm font-black tracking-[0.16em] text-spotter-900">SPOTTER</div>
              <div className="text-[10px] font-semibold text-spotter-900/40">AI FITNESS COACH</div>
            </div>
          </div>
          <div className="flex items-center gap-2 rounded-full border border-spotter-200 bg-spotter-50 px-3 py-1.5">
            <span className="h-1.5 w-1.5 rounded-full bg-spotter-500" />
            <span className="max-w-[130px] truncate text-[11px] font-bold text-spotter-800">
              {profile.goal} · {profile.days_per_week}天/周
            </span>
          </div>
        </div>
      </header>

      {toast && (
        <div className="pointer-events-none absolute left-4 right-4 top-[calc(env(safe-area-inset-top)+64px)] z-50 flex justify-center">
          <div
            className={`rounded-2xl px-4 py-2.5 text-center text-sm font-semibold shadow-xl backdrop-blur ${
              toast.tone === 'error'
                ? 'bg-red-600/94 text-white'
                : 'bg-spotter-900/94 text-white'
            }`}
          >
            {toast.message}
          </div>
        </div>
      )}

      <main className="min-h-0 flex-1 overflow-hidden">
        {tab === 'coach' && (
          <ChatView
            profile={profile}
            activePlan={activePlan}
            messages={messages}
            setMessages={setMessages}
            onReloadMessages={reloadMessages}
            onOpenPlan={() => setTab('plan')}
          />
        )}
        {tab === 'plan' && (
          <PlanView
            plans={plans}
            generating={generatingPlan}
            onGenerate={handleGeneratePlan}
            onOpenLog={() => setTab('log')}
          />
        )}
        {tab === 'log' && (
          <LogView
            activePlan={activePlan}
            logs={logs}
            submitting={savingLog}
            onSubmit={handleCreateLog}
            onDelete={handleDeleteLog}
            onOpenPlan={() => setTab('plan')}
            onAskCoach={() => setTab('coach')}
          />
        )}
        {tab === 'profile' && (
          <ProfileView
            profile={profile}
            saving={savingProfile}
            onSave={handleSaveProfile}
          />
        )}
      </main>

      <nav className="safe-bottom shrink-0 border-t border-spotter-900/6 bg-white/92 px-3 pt-2 backdrop-blur-xl">
        <div className="grid grid-cols-4 gap-1">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon
            const selected = tab === item.id
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setTab(item.id)}
                className={`flex flex-col items-center gap-1 rounded-2xl px-2 py-2 text-[10px] font-bold transition ${
                  selected
                    ? 'bg-spotter-50 text-spotter-800'
                    : 'text-spotter-900/38 hover:text-spotter-700'
                }`}
              >
                <span
                  className={`flex h-7 w-10 items-center justify-center rounded-xl transition ${
                    selected ? 'bg-spotter-700 text-white shadow-sm' : ''
                  }`}
                >
                  <Icon className="h-5 w-5" />
                </span>
                {item.label}
              </button>
            )
          })}
        </div>
      </nav>
    </div>
  )
}
