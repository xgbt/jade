import { useEffect, useState } from 'react'
import { AlertIcon, CheckIcon, LogIcon, RefreshIcon, SparklesIcon } from '../components/Icons'
import type { TrainingPlan } from '../types'

interface PlanViewProps {
  plans: TrainingPlan[]
  generating: boolean
  onGenerate: () => Promise<void>
  onOpenLog: () => void
}

function formatWeight(weight: number): string {
  if (!weight) return '自重 / 未指定'
  return `${Number.isInteger(weight) ? weight : weight.toFixed(1)} kg`
}

export function PlanView({ plans, generating, onGenerate, onOpenLog }: PlanViewProps) {
  const activePlan = plans.find((plan) => plan.status === 'active') ?? (plans[0]?.status === 'active' ? plans[0] : undefined)
  const archivedCount = plans.filter((plan) => plan.status === 'archived').length
  const [selectedDay, setSelectedDay] = useState(0)

  useEffect(() => {
    setSelectedDay(0)
  }, [activePlan?.id])

  if (!activePlan) {
    return (
      <div className="no-scrollbar h-full overflow-y-auto px-4 pb-6 pt-4">
        <div className="relative overflow-hidden rounded-[30px] bg-gradient-to-br from-spotter-800 via-spotter-700 to-spotter-500 p-6 text-white shadow-[0_20px_50px_rgba(22,68,48,.24)]">
          <div className="absolute -right-12 -top-12 h-40 w-40 rounded-full border-[28px] border-white/8" />
          <div className="relative">
            <div className="mb-5 flex h-12 w-12 items-center justify-center rounded-2xl bg-white/12 backdrop-blur">
              <SparklesIcon className="h-6 w-6 text-lime-200" />
            </div>
            <p className="text-xs font-bold uppercase tracking-[0.22em] text-spotter-100/70">
              Eino Structured Output
            </p>
            <h2 className="mt-2 text-2xl font-black leading-tight">
              让 AI 教练生成
              <br />
              你的第一份周计划
            </h2>
            <p className="mt-3 text-sm leading-6 text-spotter-50/80">
              系统会结合身体档案、可用器械、每周训练天数与近期训练记录，生成结构化动作、组数、次数和重量。
            </p>
            <button
              type="button"
              disabled={generating}
              onClick={() => void onGenerate()}
              className="mt-6 flex w-full items-center justify-center gap-2 rounded-2xl bg-white px-5 py-3.5 font-bold text-spotter-800 shadow-lg transition enabled:hover:bg-spotter-50 disabled:cursor-wait disabled:opacity-70"
            >
              {generating ? (
                <>
                  <RefreshIcon className="h-5 w-5 animate-spin" />
                  正在编排训练计划…
                </>
              ) : (
                <>
                  <SparklesIcon className="h-5 w-5" />
                  生成训练计划
                </>
              )}
            </button>
          </div>
        </div>

        <div className="mt-4 grid grid-cols-3 gap-2.5">
          {[
            ['01', '读取档案'],
            ['02', 'Eino 编排'],
            ['03', '保存计划'],
          ].map(([step, label]) => (
            <div key={step} className="card rounded-2xl px-3 py-3.5 text-center">
              <div className="text-[10px] font-black tracking-widest text-spotter-500">{step}</div>
              <div className="mt-1 text-xs font-semibold text-spotter-900/65">{label}</div>
            </div>
          ))}
        </div>
      </div>
    )
  }

  const selected = activePlan.days[selectedDay] ?? activePlan.days[0]
  const exerciseCount = activePlan.days.reduce(
    (total, day) => total + day.exercises.length,
    0,
  )

  return (
    <div className="no-scrollbar h-full overflow-y-auto px-4 pb-6 pt-4">
      <div className="mb-4 flex items-start justify-between gap-3">
        <div>
          <p className="text-[11px] font-bold uppercase tracking-[0.2em] text-spotter-600">
            Active Plan
          </p>
          <h2 className="mt-1 text-2xl font-black leading-tight tracking-tight text-ink">
            {activePlan.name}
          </h2>
        </div>
        <button
          type="button"
          disabled={generating}
          onClick={() => void onGenerate()}
          className="flex shrink-0 items-center gap-1.5 rounded-full border border-spotter-200 bg-white px-3.5 py-2 text-xs font-bold text-spotter-800 shadow-sm transition enabled:hover:bg-spotter-50 disabled:opacity-50"
        >
          <RefreshIcon className={`h-4 w-4 ${generating ? 'animate-spin' : ''}`} />
          {generating ? '生成中' : '重新生成'}
        </button>
      </div>

      <div className="card mb-4 rounded-[26px] p-4">
        <div className="flex items-start gap-3">
          <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-2xl bg-spotter-100 text-spotter-700">
            <CheckIcon className="h-5 w-5" />
          </div>
          <div>
            <p className="text-sm font-bold text-ink">计划摘要</p>
            <p className="mt-1 text-sm leading-6 text-spotter-900/65">
              {activePlan.summary || '已根据你的档案与训练记录生成。'}
            </p>
          </div>
        </div>
        <div className="mt-4 grid grid-cols-3 gap-2 rounded-2xl bg-spotter-50 p-2.5 text-center">
          <div>
            <div className="text-lg font-black text-spotter-800">{activePlan.days.length}</div>
            <div className="text-[10px] font-semibold text-spotter-800/50">训练日</div>
          </div>
          <div className="border-x border-spotter-200/70">
            <div className="text-lg font-black text-spotter-800">{exerciseCount}</div>
            <div className="text-[10px] font-semibold text-spotter-800/50">动作安排</div>
          </div>
          <div>
            <div className="text-lg font-black text-spotter-800">{archivedCount}</div>
            <div className="text-[10px] font-semibold text-spotter-800/50">历史版本</div>
          </div>
        </div>
      </div>

      <div className="no-scrollbar -mx-1 mb-3 flex gap-2 overflow-x-auto px-1 pb-1">
        {activePlan.days.map((day, index) => (
          <button
            key={`${day.day}-${index}`}
            type="button"
            onClick={() => setSelectedDay(index)}
            className={`shrink-0 rounded-2xl px-4 py-2.5 text-left transition ${
              selectedDay === index
                ? 'bg-spotter-700 text-white shadow-[0_8px_20px_rgba(25,86,58,.22)]'
                : 'border border-spotter-900/8 bg-white text-spotter-900/65'
            }`}
          >
            <div className="text-xs font-black">{day.day}</div>
            <div className={`mt-0.5 text-[10px] ${selectedDay === index ? 'text-spotter-100/80' : 'text-spotter-900/40'}`}>
              {day.focus}
            </div>
          </button>
        ))}
      </div>

      {selected && (
        <div className="space-y-3">
          <div className="flex items-end justify-between px-1">
            <div>
              <p className="text-xs font-bold text-spotter-600">{selected.day}</p>
              <h3 className="text-lg font-black text-ink">{selected.focus}</h3>
            </div>
            <span className="text-xs font-semibold text-spotter-900/40">
              {selected.exercises.length} 个动作
            </span>
          </div>

          {selected.exercises.map((exercise, index) => (
            <div key={`${exercise.name}-${index}`} className="card rounded-[22px] p-4">
              <div className="flex items-start justify-between gap-3">
                <div className="flex min-w-0 items-start gap-3">
                  <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-spotter-50 text-xs font-black text-spotter-700">
                    {String(index + 1).padStart(2, '0')}
                  </span>
                  <div className="min-w-0">
                    <h4 className="font-bold leading-5 text-ink">{exercise.name}</h4>
                    {exercise.notes && (
                      <p className="mt-1 text-xs leading-5 text-spotter-900/50">{exercise.notes}</p>
                    )}
                  </div>
                </div>
              </div>
              <div className="mt-3 grid grid-cols-3 gap-2 rounded-2xl bg-spotter-50/80 p-2.5 text-center">
                <div>
                  <div className="text-sm font-black text-spotter-800">{exercise.sets}</div>
                  <div className="text-[10px] text-spotter-800/45">组数</div>
                </div>
                <div className="border-x border-spotter-200/70">
                  <div className="text-sm font-black text-spotter-800">{exercise.reps}</div>
                  <div className="text-[10px] text-spotter-800/45">次数</div>
                </div>
                <div>
                  <div className="text-sm font-black text-spotter-800">{formatWeight(exercise.weight_kg)}</div>
                  <div className="text-[10px] text-spotter-800/45">建议重量</div>
                </div>
              </div>
            </div>
          ))}

          <button
            type="button"
            onClick={onOpenLog}
            className="flex w-full items-center justify-center gap-2 rounded-2xl bg-spotter-700 px-5 py-3.5 font-bold text-white shadow-[0_12px_26px_rgba(25,86,58,.22)] transition hover:bg-spotter-800"
          >
            <LogIcon className="h-5 w-5" />
            完成训练，去记录数据
          </button>

          <div className="flex items-start gap-2 rounded-2xl bg-amber-50 p-3 text-xs leading-5 text-amber-900/75">
            <AlertIcon className="mt-0.5 h-4 w-4 shrink-0" />
            训练中若出现明显关节刺痛、眩晕或胸痛，请立即停止并咨询专业人员。
          </div>
        </div>
      )}
    </div>
  )
}
