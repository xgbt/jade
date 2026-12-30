import { ProfileForm } from '../components/ProfileForm'
import type { UserProfile } from '../types'

interface ProfileViewProps {
  profile: UserProfile
  saving: boolean
  onSave: (profile: UserProfile) => Promise<void>
}

export function ProfileView({ profile, saving, onSave }: ProfileViewProps) {
  return (
    <div className="no-scrollbar h-full overflow-y-auto px-4 pb-6 pt-4">
      <div className="mb-4">
        <p className="text-[11px] font-bold uppercase tracking-[0.2em] text-spotter-600">
          Body Profile
        </p>
        <h2 className="mt-1 text-2xl font-black tracking-tight text-ink">我的身体档案</h2>
        <p className="mt-1.5 text-sm leading-6 text-spotter-900/50">
          修改后会立即影响下一次对话和新生成的训练计划。
        </p>
      </div>

      <div className="card mb-4 rounded-[26px] p-4">
        <div className="grid grid-cols-3 gap-2 text-center">
          <div className="rounded-2xl bg-spotter-50 px-2 py-3">
            <div className="text-lg font-black text-spotter-800">{profile.height_cm}</div>
            <div className="text-[10px] font-semibold text-spotter-800/45">身高 cm</div>
          </div>
          <div className="rounded-2xl bg-spotter-50 px-2 py-3">
            <div className="text-lg font-black text-spotter-800">{profile.weight_kg}</div>
            <div className="text-[10px] font-semibold text-spotter-800/45">体重 kg</div>
          </div>
          <div className="rounded-2xl bg-spotter-50 px-2 py-3">
            <div className="text-lg font-black text-spotter-800">{profile.days_per_week}</div>
            <div className="text-[10px] font-semibold text-spotter-800/45">每周天数</div>
          </div>
        </div>
        <div className="mt-3 rounded-2xl bg-spotter-900 px-4 py-3 text-white">
          <div className="text-[10px] font-bold uppercase tracking-[0.18em] text-spotter-200/65">
            Current Goal
          </div>
          <div className="mt-1 text-sm font-bold">{profile.goal}</div>
          <div className="mt-1 text-xs text-spotter-100/65">器械：{profile.equipment}</div>
        </div>
      </div>

      <div className="card rounded-[26px] p-4">
        <ProfileForm
          key={`${profile.id}-${profile.height_cm}-${profile.weight_kg}-${profile.goal}-${profile.equipment}-${profile.days_per_week}`}
          initial={profile}
          saving={saving}
          submitLabel="更新身体档案"
          onSubmit={onSave}
        />
      </div>

      <div className="mt-4 rounded-[22px] border border-spotter-900/6 bg-white/55 p-4 text-xs leading-5 text-spotter-900/45">
        当前是单用户原型（目标形态见 ROADMAP：单实例云端多用户）：身体档案、训练计划、训练记录
        和对话历史分别保存在 user_profile、training_plans、workout_logs、chat_messages 四张核心表中。
      </div>
    </div>
  )
}
