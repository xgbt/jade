export type JsonTime =
  | string
  | {
      seconds?: number | string
      nanos?: number
    }

export interface UserProfile {
  id?: string
  height_cm: number
  weight_kg: number
  goal: string
  equipment: string
  days_per_week: number
}

export interface PlanExercise {
  name: string
  sets: number
  reps: number
  weight_kg: number
  notes: string
}

export interface PlanDay {
  day: string
  focus: string
  exercises: PlanExercise[]
}

export interface TrainingPlan {
  id: string
  name: string
  status: 'active' | 'archived'
  summary: string
  days: PlanDay[]
  created_at?: JsonTime
}

export interface WorkoutLog {
  id: string
  plan_id: string
  exercise: string
  weight_kg: number
  reps: number
  rpe: number
  logged_at?: JsonTime
}

export interface ChatMessage {
  id: string
  session_id: string
  role: 'user' | 'assistant' | string
  content: string
  created_at?: JsonTime
  optimistic?: boolean
}

export interface ChatEvent {
  delta?: string
  message?: ChatMessage
  done?: boolean
}

export interface ApiErrorPayload {
  code?: number
  reason?: string
  message?: string
  metadata?: Record<string, string>
}

export type AppTab = 'coach' | 'plan' | 'log' | 'profile'
