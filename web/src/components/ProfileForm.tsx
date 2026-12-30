import { useState } from 'react'
import type { UserProfile } from '../types'
import { CheckIcon, SparklesIcon } from './Icons'

const GOALS = ['减脂塑形', '增肌增重', '提升力量', '改善体态', '提升体能']
const EQUIPMENT_OPTIONS = ['自重', '哑铃', '杠铃', '弹力带', '健身房器械']
const DAYS = [1, 2, 3, 4, 5, 6, 7]

interface ProfileFormProps {
  initial?: UserProfile | null
  saving?: boolean
  submitLabel?: string
  onSubmit: (profile: UserProfile) => Promise<void>
}

function initialEquipment(raw?: string): string[] {
  if (!raw) return ['自重']
  const parts = raw
    .split(/[、,，/+]/)
    .map((item) => item.trim())
    .filter(Boolean)
  return parts.length ? parts : ['自重']
}

export function ProfileForm({
  initial,
  saving = false,
  submitLabel = '保存档案',
  onSubmit,
}: ProfileFormProps) {
  const [height, setHeight] = useState(String(initial?.height_cm ?? 170))
  const [weight, setWeight] = useState(String(initial?.weight_kg ?? 65))
  const [goal, setGoal] = useState(initial?.goal || GOALS[0])
  const [equipment, setEquipment] = useState<string[]>(initialEquipment(initial?.equipment))
  const [daysPerWeek, setDaysPerWeek] = useState(initial?.days_per_week || 3)
  const [error, setError] = useState('')

  const toggleEquipment = (item: string) => {
    setEquipment((current) => {
      if (current.includes(item)) {
        if (current.length === 1) return current
        return current.filter((value) => value !== item)
      }
      return [...current, item]
    })
  }

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault()
    setError('')
    const heightValue = Number(height)
    const weightValue = Number(weight)
    if (!Number.isFinite(heightValue) || heightValue < 100 || heightValue > 250) {
      setError('身高请输入 100-250 cm')
      return
    }
    if (!Number.isFinite(weightValue) || weightValue < 30 || weightValue > 350) {
      setError('体重请输入 30-350 kg')
      return
    }
    try {
      await onSubmit({
        id: initial?.id,
        height_cm: heightValue,
        weight_kg: weightValue,
        goal,
        equipment: equipment.join('、'),
        days_per_week: daysPerWeek,
      })
    } catch (submitError) {
      setError(submitError instanceof Error ? submitError.message : '保存失败，请重试')
    }
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-5">
      <div className="grid grid-cols-2 gap-3">
        <label className="block">
          <span className="mb-2 block text-xs font-semibold text-spotter-800/65">身高 / cm</span>
          <input
            className="field text-lg font-bold"
            inputMode="decimal"
            value={height}
            onChange={(event) => setHeight(event.target.value)}
            placeholder="170"
          />
        </label>
        <label className="block">
          <span className="mb-2 block text-xs font-semibold text-spotter-800/65">体重 / kg</span>
          <input
            className="field text-lg font-bold"
            inputMode="decimal"
            value={weight}
            onChange={(event) => setWeight(event.target.value)}
            placeholder="65"
          />
        </label>
      </div>

      <fieldset>
        <legend className="mb-2 text-xs font-semibold text-spotter-800/65">核心目标</legend>
        <div className="flex flex-wrap gap-2">
          {GOALS.map((item) => {
            const selected = goal === item
            return (
              <button
                type="button"
                key={item}
                onClick={() => setGoal(item)}
                className={`rounded-full px-3.5 py-2 text-sm font-semibold transition ${
                  selected
                    ? 'bg-spotter-700 text-white shadow-[0_6px_16px_rgba(25,86,58,.22)]'
                    : 'bg-spotter-50 text-spotter-800 hover:bg-spotter-100'
                }`}
              >
                {item}
              </button>
            )
          })}
        </div>
      </fieldset>

      <fieldset>
        <legend className="mb-2 text-xs font-semibold text-spotter-800/65">可用器械（可多选）</legend>
        <div className="grid grid-cols-2 gap-2">
          {EQUIPMENT_OPTIONS.map((item) => {
            const selected = equipment.includes(item)
            return (
              <button
                type="button"
                key={item}
                onClick={() => toggleEquipment(item)}
                className={`flex items-center justify-between rounded-2xl border px-3 py-2.5 text-left text-sm font-semibold transition ${
                  selected
                    ? 'border-spotter-500 bg-spotter-50 text-spotter-800'
                    : 'border-spotter-900/8 bg-white text-spotter-900/60'
                }`}
              >
                {item}
                <span
                  className={`flex h-5 w-5 items-center justify-center rounded-full ${
                    selected ? 'bg-spotter-600 text-white' : 'bg-spotter-900/5'
                  }`}
                >
                  {selected && <CheckIcon className="h-3.5 w-3.5" />}
                </span>
              </button>
            )
          })}
        </div>
      </fieldset>

      <fieldset>
        <legend className="mb-2 text-xs font-semibold text-spotter-800/65">每周训练天数</legend>
        <div className="grid grid-cols-4 gap-2 rounded-2xl bg-spotter-50 p-1.5">
          {DAYS.map((day) => (
            <button
              type="button"
              key={day}
              onClick={() => setDaysPerWeek(day)}
              className={`rounded-xl py-2.5 text-sm font-bold transition ${
                daysPerWeek === day
                  ? 'bg-white text-spotter-800 shadow-sm'
                  : 'text-spotter-800/55 hover:text-spotter-800'
              }`}
            >
              {day} 天
            </button>
          ))}
        </div>
      </fieldset>

      {error && (
        <p className="rounded-2xl bg-red-50 px-4 py-3 text-sm font-medium text-red-700">{error}</p>
      )}

      <button
        type="submit"
        disabled={saving}
        className="flex w-full items-center justify-center gap-2 rounded-2xl bg-spotter-700 px-5 py-3.5 font-bold text-white shadow-[0_12px_28px_rgba(25,86,58,.25)] transition enabled:hover:bg-spotter-800 disabled:cursor-wait disabled:opacity-60"
      >
        {!saving && <SparklesIcon className="h-5 w-5" />}
        {saving ? '正在保存…' : submitLabel}
      </button>
    </form>
  )
}
