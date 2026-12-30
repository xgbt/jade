import { useEffect, useMemo, useState } from 'react'
import { AlertIcon, LogIcon, PlusIcon, SparklesIcon, TrashIcon } from '../components/Icons'
import { formatDateTime } from '../time'
import type { TrainingPlan, WorkoutLog } from '../types'

interface NewLogInput {
  plan_id: string
  exercise: string
  weight_kg: number
  reps: number
  rpe: number
}

interface LogViewProps {
  activePlan?: TrainingPlan
  logs: WorkoutLog[]
  submitting: boolean
  onSubmit: (input: NewLogInput) => Promise<void>
  onDelete: (id: string) => Promise<void>
  onOpenPlan: () => void
  onAskCoach: () => void
}

const RPE_HINTS: Record<string, string> = {
  '6': '轻松，还能做很多次',
  '7': '还能做 3 次左右',
  '8': '还能做 2 次左右',
  '9': '只能再做 1 次',
  '10': '极限，无法继续',
}

export function LogView({
  activePlan,
  logs,
  submitting,
  onSubmit,
  onDelete,
  onOpenPlan,
  onAskCoach,
}: LogViewProps) {
  const exercises = useMemo(() => {
    const unique = new Map<string, { weight: number; reps: number }>()
    for (const day of activePlan?.days ?? []) {
      for (const exercise of day.exercises) {
        if (!unique.has(exercise.name)) {
          unique.set(exercise.name, { weight: exercise.weight_kg, reps: exercise.reps })
        }
      }
    }
    return unique
  }, [activePlan])

  const firstExercise = Array.from(exercises.keys())[0] ?? ''
  const [exercise, setExercise] = useState(firstExercise)
  const [weight, setWeight] = useState(String(exercises.get(firstExercise)?.weight ?? 0))
  const [reps, setReps] = useState(String(exercises.get(firstExercise)?.reps ?? 10))
  const [rpe, setRpe] = useState(7.5)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!exercise && firstExercise) {
      handleExerciseChange(firstExercise)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [firstExercise])

  if (!activePlan) {
    return (
      <div className="no-scrollbar h-full overflow-y-auto px-4 pb-6 pt-4">
        <div className="card rounded-[28px] p-6 text-center">
          <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl bg-spotter-100 text-spotter-700">
            <LogIcon className="h-7 w-7" />
          </div>
          <h2 className="mt-4 text-xl font-black text-ink">先有训练计划，再记录完成情况</h2>
          <p className="mt-2 text-sm leading-6 text-spotter-900/55">
            训练记录会关联到当前计划，并自动进入 AI 教练的复盘上下文。
          </p>
          <button
            type="button"
            onClick={onOpenPlan}
            className="mt-5 flex w-full items-center justify-center gap-2 rounded-2xl bg-spotter-700 px-5 py-3.5 font-bold text-white"
          >
            <SparklesIcon className="h-5 w-5" />
            去生成计划
          </button>
        </div>
      </div>
    )
  }

  function handleExerciseChange(name: string) {
    setExercise(name)
    const target = exercises.get(name)
    if (target) {
      setWeight(String(target.weight))
      setReps(String(target.reps))
    }
  }

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault()
    setError('')
    const weightValue = Number(weight)
    const repsValue = Number(reps)
    if (!exercise.trim()) {
      setError('请选择或输入动作名称')
      return
    }
    if (!Number.isFinite(weightValue) || weightValue < 0 || weightValue > 500) {
      setError('重量请输入 0-500 kg')
      return
    }
    if (!Number.isInteger(repsValue) || repsValue < 1 || repsValue > 100) {
      setError('次数请输入 1-100 的整数')
      return
    }
    try {
      await onSubmit({
        plan_id: activePlan.id,
        exercise: exercise.trim(),
        weight_kg: weightValue,
        reps: repsValue,
        rpe,
      })
    } catch (submitError) {
      setError(submitError instanceof Error ? submitError.message : '记录失败')
    }
  }

  return (
    <div className="no-scrollbar h-full overflow-y-auto px-4 pb-6 pt-4">
      <div className="mb-4 flex items-end justify-between">
        <div>
          <p className="text-[11px] font-bold uppercase tracking-[0.2em] text-spotter-600">
            Workout Log
          </p>
          <h2 className="mt-1 text-2xl font-black tracking-tight text-ink">记录这次训练</h2>
        </div>
        <span className="rounded-full bg-spotter-50 px-3 py-1.5 text-xs font-bold text-spotter-700">
          {logs.length} 条记录
        </span>
      </div>

      <form onSubmit={handleSubmit} className="card rounded-[26px] p-4">
        <label className="block">
          <span className="mb-2 block text-xs font-semibold text-spotter-800/60">动作</span>
          <input
            className="field font-bold"
            list="plan-exercise-options"
            value={exercise}
            onChange={(event) => handleExerciseChange(event.target.value)}
            placeholder="例如：杠铃深蹲"
          />
          <datalist id="plan-exercise-options">
            {Array.from(exercises.keys()).map((name) => (
              <option key={name} value={name} />
            ))}
          </datalist>
        </label>

        <div className="mt-4 grid grid-cols-2 gap-3">
          <label className="block">
            <span className="mb-2 block text-xs font-semibold text-spotter-800/60">重量 / kg</span>
            <input
              className="field text-lg font-black"
              inputMode="decimal"
              value={weight}
              onChange={(event) => setWeight(event.target.value)}
            />
          </label>
          <label className="block">
            <span className="mb-2 block text-xs font-semibold text-spotter-800/60">完成次数</span>
            <input
              className="field text-lg font-black"
              inputMode="numeric"
              value={reps}
              onChange={(event) => setReps(event.target.value)}
            />
          </label>
        </div>

        <div className="mt-5">
          <div className="mb-2 flex items-center justify-between">
            <span className="text-xs font-semibold text-spotter-800/60">主观用力程度 RPE</span>
            <span className="rounded-full bg-spotter-700 px-2.5 py-1 text-xs font-black text-white">
              {rpe.toFixed(1)}
            </span>
          </div>
          <input
            type="range"
            min="1"
            max="10"
            step="0.5"
            value={rpe}
            onChange={(event) => setRpe(Number(event.target.value))}
            className="w-full accent-spotter-700"
          />
          <div className="mt-2 flex justify-between text-[10px] font-semibold text-spotter-900/35">
            <span>轻松</span>
            <span>{RPE_HINTS[String(Math.round(rpe))] ?? '接近极限'}</span>
            <span>极限</span>
          </div>
        </div>

        {error && (
          <div className="mt-4 flex items-start gap-2 rounded-2xl bg-red-50 p-3 text-sm text-red-700">
            <AlertIcon className="mt-0.5 h-4 w-4 shrink-0" />
            {error}
          </div>
        )}

        <button
          type="submit"
          disabled={submitting}
          className="mt-5 flex w-full items-center justify-center gap-2 rounded-2xl bg-spotter-700 px-5 py-3.5 font-bold text-white shadow-[0_12px_28px_rgba(25,86,58,.22)] transition enabled:hover:bg-spotter-800 disabled:cursor-wait disabled:opacity-60"
        >
          <PlusIcon className="h-5 w-5" />
          {submitting ? '正在保存…' : '保存训练记录'}
        </button>
      </form>

      <div className="mb-3 mt-6 flex items-center justify-between px-1">
        <h3 className="font-black text-ink">最近记录</h3>
        {logs.length > 0 && (
          <button
            type="button"
            onClick={onAskCoach}
            className="flex items-center gap-1.5 text-xs font-bold text-spotter-700"
          >
            <SparklesIcon className="h-3.5 w-3.5" />
            让教练复盘
          </button>
        )}
      </div>

      {logs.length === 0 ? (
        <div className="rounded-[24px] border border-dashed border-spotter-300 bg-spotter-50/60 p-6 text-center text-sm text-spotter-900/50">
          还没有训练记录。保存第一条后，AI 教练会据此调整下一版计划。
        </div>
      ) : (
        <div className="space-y-2.5">
          {logs.map((log) => (
            <div key={log.id} className="card flex items-center gap-3 rounded-[20px] p-3.5">
              <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-2xl bg-spotter-100 text-spotter-700">
                <LogIcon className="h-5 w-5" />
              </div>
              <div className="min-w-0 flex-1">
                <div className="truncate text-sm font-bold text-ink">{log.exercise}</div>
                <div className="mt-0.5 text-xs text-spotter-900/50">
                  {log.weight_kg || 0} kg × {log.reps} 次 · RPE {log.rpe.toFixed(1)}
                </div>
              </div>
              <div className="text-right">
                <div className="text-[10px] text-spotter-900/35">{formatDateTime(log.logged_at)}</div>
                <button
                  type="button"
                  aria-label="删除训练记录"
                  onClick={() => {
                    if (window.confirm(`删除「${log.exercise}」这条训练记录？`)) {
                      void onDelete(log.id)
                    }
                  }}
                  className="mt-1 rounded-lg p-1.5 text-spotter-900/30 transition hover:bg-red-50 hover:text-red-600"
                >
                  <TrashIcon className="h-4 w-4" />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
