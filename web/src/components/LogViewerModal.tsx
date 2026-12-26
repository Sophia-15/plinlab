import { useCallback, useEffect, useRef, useState } from 'react'
import { Loader2, RefreshCw, ScrollText, Search, X } from 'lucide-react'
import { ApiError, fetchAppLogs } from '../api'
import type { AppSummary, LogTailResult } from '../types'

interface LogViewerModalProps {
  app: AppSummary
  onClose: () => void
}

const LEVELS = ['all', 'error', 'warn', 'info', 'debug'] as const
const LINE_COUNTS = [100, 200, 500, 1000] as const

export function LogViewerModal({ app, onClose }: LogViewerModalProps) {
  const [lines, setLines] = useState<number>(200)
  const [level, setLevel] = useState<string>('all')
  const [query, setQuery] = useState('')
  const [autoRefresh, setAutoRefresh] = useState(false)
  const [loading, setLoading] = useState(true)
  const [result, setResult] = useState<LogTailResult | null>(null)
  const [error, setError] = useState<string | null>(null)
  const scrollRef = useRef<HTMLDivElement>(null)

  const loadLogs = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await fetchAppLogs(app.id, { lines, level, q: query })
      setResult(res)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to read logs')
    } finally {
      setLoading(false)
    }
  }, [app.id, lines, level, query])

  useEffect(() => {
    void loadLogs()
  }, [loadLogs])

  useEffect(() => {
    if (!autoRefresh) return
    const id = setInterval(() => {
      void loadLogs()
    }, 3000)
    return () => clearInterval(id)
  }, [autoRefresh, loadLogs])

  useEffect(() => {
    const el = scrollRef.current
    if (el) {
      el.scrollTop = el.scrollHeight
    }
  }, [result?.lines.length])

  const lineClass = (line: string) => {
    const lower = line.toLowerCase()
    if (lower.includes('error') || lower.includes('fatal') || lower.includes('panic')) {
      return 'text-red-300'
    }
    if (lower.includes('warn')) {
      return 'text-amber-300'
    }
    return 'text-zinc-300'
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-xs">
      <div className="flex h-[85vh] w-full max-w-5xl flex-col rounded-xl border border-zinc-800 bg-zinc-900 shadow-2xl">
        {/* Header */}
        <div className="flex items-center justify-between border-b border-zinc-800 px-5 py-3.5">
          <div className="flex items-center gap-2.5">
            <ScrollText className="h-4 w-4 text-sky-400" />
            <div>
              <h3 className="text-sm font-semibold text-zinc-100">{app.name} — Logs</h3>
              <p className="text-[11px] text-zinc-400">
                {result
                  ? result.fileExists
                    ? `Showing ${result.lines.length} of ${result.totalRead} matching lines`
                    : 'Log file does not exist yet'
                  : 'Loading...'}
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-md p-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* Filters */}
        <div className="flex flex-wrap items-center gap-2 border-b border-zinc-800/80 px-5 py-2.5">
          <div className="flex items-center rounded-lg border border-zinc-800 bg-zinc-950 p-0.5">
            {LEVELS.map((lvl) => (
              <button
                key={lvl}
                type="button"
                onClick={() => setLevel(lvl)}
                className={`rounded-md px-2.5 py-1 text-xs font-medium capitalize transition-colors ${
                  level === lvl
                    ? 'bg-zinc-800 text-zinc-100'
                    : 'text-zinc-400 hover:text-zinc-200'
                }`}
              >
                {lvl}
              </button>
            ))}
          </div>

          <div className="relative flex-1 min-w-44">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-zinc-500" />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Filter text..."
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 py-1.5 pl-8 pr-3 text-xs text-zinc-100 placeholder-zinc-500 focus:border-emerald-500 focus:outline-none"
            />
          </div>

          <select
            value={lines}
            onChange={(e) => setLines(Number(e.target.value))}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-xs text-zinc-200 focus:border-emerald-500 focus:outline-none"
          >
            {LINE_COUNTS.map((n) => (
              <option key={n} value={n}>
                Last {n} lines
              </option>
            ))}
          </select>

          <label className="inline-flex items-center gap-1.5 text-xs text-zinc-300 select-none cursor-pointer">
            <input
              type="checkbox"
              checked={autoRefresh}
              onChange={(e) => setAutoRefresh(e.target.checked)}
              className="rounded border-zinc-700 bg-zinc-950 accent-emerald-500"
            />
            Auto (3s)
          </label>

          <button
            type="button"
            onClick={() => void loadLogs()}
            disabled={loading}
            className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-700 bg-zinc-800 px-2.5 py-1.5 text-xs font-medium text-zinc-200 hover:bg-zinc-700 disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            Refresh
          </button>
        </div>

        {/* Log Output */}
        <div
          ref={scrollRef}
          className="flex-1 overflow-y-auto bg-zinc-950 px-5 py-3 font-mono text-xs leading-relaxed"
        >
          {error ? (
            <div className="rounded border border-red-500/30 bg-red-500/10 p-3 text-red-300">{error}</div>
          ) : loading && !result ? (
            <div className="flex items-center justify-center py-12 text-zinc-500 gap-2">
              <Loader2 className="h-4 w-4 animate-spin" />
              Reading log file...
            </div>
          ) : result && result.lines.length === 0 ? (
            <div className="py-10 text-center text-zinc-500">No matching log lines.</div>
          ) : (
            result?.lines.map((line, i) => (
              <div key={i} className={`whitespace-pre-wrap break-words ${lineClass(line)}`}>
                {line || '\u00A0'}
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  )
}
