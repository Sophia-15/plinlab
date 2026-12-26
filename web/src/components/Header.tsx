import { CloudDownload, LogOut, RefreshCw } from 'lucide-react'

interface HeaderProps {
  appCount: number
  refreshing: boolean
  fetchingGit: boolean
  onRefresh: () => void
  onCheckUpdates: () => void
  onLogout: () => void
}

export function Header({
  appCount,
  refreshing,
  fetchingGit,
  onRefresh,
  onCheckUpdates,
  onLogout,
}: HeaderProps) {
  return (
    <header className="sticky top-0 z-20 border-b border-zinc-800/80 bg-zinc-950/90 backdrop-blur">
      <div className="mx-auto flex max-w-6xl items-center justify-between px-4 py-3 sm:px-6">
        <div className="flex items-center gap-3">
          <img
            src="/plinlab.svg"
            alt="plinlab"
            className="h-7 w-auto select-none"
          />
          <span className="rounded-full bg-zinc-800 px-2 py-0.5 text-[11px] font-medium text-zinc-400">
            {appCount} {appCount === 1 ? 'app' : 'apps'}
          </span>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={onCheckUpdates}
            disabled={fetchingGit || refreshing}
            className="inline-flex h-8 items-center justify-center gap-1.5 rounded-lg border border-zinc-700/80 bg-zinc-900 px-3 text-xs font-medium leading-4 text-zinc-200 hover:bg-zinc-800 disabled:opacity-50 transition-colors"
            title="Run git fetch on all apps to check for remote updates"
          >
            <CloudDownload className={`h-3.5 w-3.5 shrink-0 ${fetchingGit ? 'animate-pulse text-sky-400' : 'text-zinc-400'}`} />
            <span className="hidden sm:inline">{fetchingGit ? 'Checking...' : 'Check Updates'}</span>
          </button>

          <button
            type="button"
            onClick={onRefresh}
            disabled={refreshing}
            className="inline-flex h-8 items-center justify-center gap-1.5 rounded-lg border border-zinc-700/80 bg-zinc-900 px-3 text-xs font-medium leading-4 text-zinc-200 hover:bg-zinc-800 disabled:opacity-50 transition-colors"
          >
            <RefreshCw className={`h-3.5 w-3.5 shrink-0 ${refreshing ? 'animate-spin text-emerald-400' : 'text-zinc-400'}`} />
            <span className="hidden sm:inline">Refresh</span>
          </button>

          <button
            type="button"
            onClick={onLogout}
            className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-zinc-800 bg-zinc-900/60 text-zinc-400 hover:text-zinc-100 hover:bg-zinc-800 transition-colors"
            title="Sign out"
            aria-label="Sign out"
          >
            <LogOut className="h-3.5 w-3.5 shrink-0" />
          </button>
        </div>
      </div>
    </header>
  )
}
