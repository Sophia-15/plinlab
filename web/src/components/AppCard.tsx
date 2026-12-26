import {
  Activity,
  Archive,
  ArrowUpCircle,
  CheckCircle2,
  Database,
  FileCode2,
  GitBranch,
  GitCommitHorizontal,
  Loader2,
  Play,
  Rocket,
  RotateCw,
  ScrollText,
  Square,
  Terminal,
  Trash2,
} from 'lucide-react'
import type { ActionConfig, AppSummary } from '../types'

interface AppCardProps {
  app: AppSummary
  runningActionId?: string
  onRunAction: (app: AppSummary, action: ActionConfig) => void
  onOpenEnv: (app: AppSummary) => void
  onOpenLogs: (app: AppSummary) => void
}

function ActionIcon({ action }: { action: ActionConfig }) {
  const key = `${action.id} ${action.label}`.toLowerCase()
  const cls = 'h-3.5 w-3.5 shrink-0'

  if (key.includes('deploy') || key.includes('update') || key.includes('build')) {
    return <Rocket className={cls} />
  }
  if (key.includes('restart') || key.includes('reload') || key.includes('reboot')) {
    return <RotateCw className={cls} />
  }
  if (key.includes('backup') || key.includes('dump') || key.includes('snapshot')) {
    return <Archive className={cls} />
  }
  if (key.includes('seed') || key.includes('migrat') || key.includes('db')) {
    return <Database className={cls} />
  }
  if (key.includes('stop') || key.includes('down') || key.includes('kill')) {
    return <Square className={cls} />
  }
  if (key.includes('start') || key.includes('run')) {
    return <Play className={cls} />
  }
  if (key.includes('clean') || key.includes('prune') || key.includes('reset')) {
    return <Trash2 className={cls} />
  }
  if (key.includes('test') || key.includes('check') || key.includes('verify')) {
    return <CheckCircle2 className={cls} />
  }
  return <Terminal className={cls} />
}

export function AppCard({
  app,
  runningActionId,
  onRunAction,
  onOpenEnv,
  onOpenLogs,
}: AppCardProps) {
  const isUp = app.health.status === 'UP'
  const isDown = app.health.status === 'DOWN'
  const isBusy = app.busy || Boolean(runningActionId)

  return (
    <div className="flex flex-col rounded-xl border border-zinc-800 bg-zinc-900/70 p-5 shadow-sm hover:border-zinc-700/90 transition-colors">
      {/* Header row */}
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <h2 className="text-base font-semibold text-zinc-100 truncate">{app.name}</h2>
            <span className="rounded bg-zinc-800 px-1.5 py-0.5 font-mono text-[11px] text-zinc-400">
              {app.id}
            </span>
          </div>
          {app.description && (
            <p className="mt-1 text-xs text-zinc-400 line-clamp-2">{app.description}</p>
          )}
        </div>

        {/* Health Badge */}
        <div
          className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium border ${
            isUp
              ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
              : isDown
                ? 'border-red-500/30 bg-red-500/10 text-red-300'
                : 'border-zinc-700 bg-zinc-800 text-zinc-400'
          }`}
          title={app.health.error || `Checked at ${app.health.checkedAt}`}
        >
          <span
            className={`h-2 w-2 rounded-full ${
              isUp ? 'bg-emerald-400 animate-pulse' : isDown ? 'bg-red-400' : 'bg-zinc-500'
            }`}
          />
          <span>{app.health.status}</span>
          {isUp && app.health.latencyMs !== undefined && (
            <span className="text-[11px] opacity-75">{app.health.latencyMs}ms</span>
          )}
        </div>
      </div>

      {/* Git Status Box */}
      <div className="mt-4 rounded-lg border border-zinc-800/90 bg-zinc-950/70 px-3 py-2.5 text-xs">
        {app.git.error ? (
          <div className="flex items-center gap-2 text-zinc-500">
            <Activity className="h-3.5 w-3.5 shrink-0" />
            <span className="truncate">{app.git.error}</span>
          </div>
        ) : (
          <div className="space-y-1.5">
            <div className="flex items-center justify-between gap-2 flex-wrap">
              <div className="flex items-center gap-3 text-zinc-300">
                <span className="inline-flex items-center gap-1 font-mono">
                  <GitBranch className="h-3.5 w-3.5 text-zinc-500" />
                  {app.git.branch || app.branch}
                </span>
                <span className="inline-flex items-center gap-1 font-mono text-zinc-400">
                  <GitCommitHorizontal className="h-3.5 w-3.5 text-zinc-500" />
                  {app.git.commit || '—'}
                </span>
                {app.git.dirty && (
                  <span className="rounded bg-amber-500/15 border border-amber-500/30 px-1.5 py-0.5 text-[10px] font-medium text-amber-300">
                    dirty
                  </span>
                )}
              </div>

              {app.git.updateAvailable && (
                <span className="inline-flex items-center gap-1 rounded-full border border-sky-500/30 bg-sky-500/15 px-2 py-0.5 text-[11px] font-medium text-sky-300">
                  <ArrowUpCircle className="h-3 w-3" />
                  {app.git.behindCount} update{app.git.behindCount === 1 ? '' : 's'}
                </span>
              )}
            </div>

            {app.git.commitMessage && (
              <p className="truncate text-[11px] text-zinc-500" title={app.git.commitMessage}>
                {app.git.commitMessage}
              </p>
            )}
          </div>
        )}
      </div>

      {/* Actions */}
      <div className="mt-4 flex flex-wrap items-center gap-2">
        {app.actions.map((action, idx) => {
          const isThisRunning = runningActionId === action.id
          const isPrimary = idx === 0
          return (
            <button
              key={action.id}
              type="button"
              disabled={isBusy}
              onClick={() => onRunAction(app, action)}
              title={action.cmd}
              className={`inline-flex items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium leading-4 transition-colors disabled:opacity-50 disabled:cursor-not-allowed ${
                isPrimary
                  ? 'bg-emerald-600 text-white hover:bg-emerald-500'
                  : 'border border-zinc-700/80 bg-zinc-800/80 text-zinc-200 hover:bg-zinc-700'
              }`}
            >
              {isThisRunning ? (
                <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin" />
              ) : (
                <ActionIcon action={action} />
              )}
              <span>{action.label}</span>
            </button>
          )
        })}
      </div>

      {/* Footer tools: .env & Logs */}
      <div className="mt-4 flex items-center gap-2 border-t border-zinc-800/80 pt-3">
        {app.hasEnv && (
          <button
            type="button"
            onClick={() => onOpenEnv(app)}
            className="inline-flex items-center justify-center gap-1.5 rounded-md px-2.5 py-1.5 text-xs font-medium leading-4 text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100 transition-colors"
          >
            <FileCode2 className="h-3.5 w-3.5 shrink-0 text-amber-400" />
            <span>.env Config</span>
          </button>
        )}
        {app.hasLog && (
          <button
            type="button"
            onClick={() => onOpenLogs(app)}
            className="inline-flex items-center justify-center gap-1.5 rounded-md px-2.5 py-1.5 text-xs font-medium leading-4 text-zinc-300 hover:bg-zinc-800 hover:text-zinc-100 transition-colors"
          >
            <ScrollText className="h-3.5 w-3.5 shrink-0 text-sky-400" />
            <span>Logs</span>
          </button>
        )}
      </div>
    </div>
  )
}
