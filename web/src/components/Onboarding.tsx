import type { UserProfile } from '../types'
import { ProfileForm } from './ProfileForm'

interface OnboardingProps {
  saving: boolean
  onSave: (profile: UserProfile) => Promise<void>
}

export function Onboarding({ saving, onSave }: OnboardingProps) {
  return (
    <div className="min-h-dvh bg-gradient-to-b from-spotter-800 via-spotter-700 to-spotter-50">
      <div className="safe-top mx-auto w-full max-w-[460px] px-5 pb-10 pt-10 text-white">
        <div className="mb-7">
          <div className="mb-4 inline-flex items-center gap-2 rounded-full border border-white/20 bg-white/10 px-3 py-1.5 text-xs font-semibold backdrop-blur">
            <span className="h-2 w-2 rounded-full bg-lime-300" />
            AI 健身闭环 · 本地演示可直接运行
          </div>
          <h1 className="text-[2.35rem] font-black leading-[1.05] tracking-tight">
            先建立你的
            <br />
            身体基线
          </h1>
          <p className="mt-3 max-w-sm text-sm leading-6 text-spotter-50/75">
            这些信息会注入每次教练对话和计划生成，让建议真正围绕你的目标、器械和训练频率。
          </p>
        </div>

        <div className="card rounded-[28px] p-5 text-ink">
          <ProfileForm
            saving={saving}
            submitLabel="开始我的训练闭环"
            onSubmit={onSave}
          />
        </div>
      </div>
    </div>
  )
}
