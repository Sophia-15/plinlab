export interface ActionConfig {
  id: string
  label: string
  cmd: string
}

export interface HealthStatus {
  status: 'UP' | 'DOWN' | 'UNKNOWN'
  httpCode?: number
  latencyMs?: number
  error?: string
  checkedAt: string
}

export interface GitStatus {
  branch: string
  commit: string
  commitMessage?: string
  behindCount: number
  updateAvailable: boolean
  dirty: boolean
  error?: string
}

export interface AppSummary {
  id: string
  name: string
  description: string
  branch: string
  hasEnv: boolean
  hasLog: boolean
  restartAction?: string
  busy: boolean
  health: HealthStatus
  git: GitStatus
  actions: ActionConfig[]
}

export interface EnvEntry {
  key: string
  value: string
  secret: boolean
}

export interface LogTailResult {
  lines: string[]
  totalRead: number
  truncated: boolean
  fileExists: boolean
}

export interface ActionRunState {
  appId: string
  appName: string
  actionId: string
  actionLabel: string
  status: 'running' | 'success' | 'error'
  lines: string[]
  exitCode?: number
  durationMs?: number
  error?: string
  startedAt?: string
}
