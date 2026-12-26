import { useEffect, useRef, useState } from 'react'
import { Check, CheckCircle2, Copy, Loader2, Terminal, X, XCircle } from 'lucide-react'
import type { ActionRunState } from '../types'

interface ActionDrawerProps {
  run: ActionRunState
  onClose: () => void
}

export function ActionDrawer({ run, onClose }: ActionDrawerProps) {
  const scrollRef = useRef<HTMLDivElement>(null)
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    const el = scrollRef.current
    if (el) {
      el.scrollTop = el.scrollHeight
    }
  }, [run.lines.length])

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(run.lines.join('\n'))
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      // ignore clipboard errors on non-HTTPS LAN origins
    }
  }

  return (
    <div className="fixed inset-x-0 bottom-0 z-40 border-t border-zinc-800 bg-zinc-950/95 shadow-2xl backdrop-blur">
      <div className="mx-auto max-w-6xl">
        {/* Drawer Header */}
        <div className="flex items-center justify-between border-b border-zinc-800/80 px-4 py-2.5 sm:px-6">
          <div className="flex items-center gap-2.5 min-w-0">
            <Terminal className="h-4 w-4 text-emerald-400 shrink-0" />
            <span className="text-xs font-semibold text-zinc-100 truncate">
              {run.appName} / {run.actionLabel}
            </span>

            {run.status === 'running' && (
              <span className="inline-flex items-center gap-1 rounded-full bg-amber-500/15 border border-amber-500/30 px-2 py-0.5 text-[11px] font-medium text-amber-300">
                <Loader2 className="h-3 w-3 animate-spin" />
                Running
              </span>
            )}
            {run.status === 'success' && (
              <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 border border-emerald-500/30 px-2 py-0.5 text-[11px] font-medium text-emerald-300">
                <CheckCircle2 className="h-3 w-3" />
                Exit 0 {run.durationMs !== undefined ? `(${(run.durationMs / 1000).toFixed(1)}s)` : ''}
              </span>
            )}
            {run.status === 'error' && (
              <span className="inline-flex items-center gap-1 rounded-full bg-red-500/15 border border-red-500/30 px-2 py-0.5 text-[11px] font-medium text-red-300">
                <XCircle className="h-3 w-3" />
                {run.exitCode !== undefined ? `Exit ${run.exitCode}` : 'Failed'}
                {run.durationMs !== undefined ? ` (${(run.durationMs / 1000).toFixed(1)}s)` : ''}
              </span>
            )}
          </div>

          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={handleCopy}
              className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs text-zinc-400 hover:bg-zinc-800 hover:text-zinc-200 transition-colors"
              title="Copy output"
            >
              {copied ? <Check className="h-3.5 w-3.5 text-emerald-400" /> : <Copy className="h-3.5 w-3.5" />}
              <span className="hidden sm:inline">{copied ? 'Copied' : 'Copy'}</span>
            </button>
            <button
              type="button"
              onClick={onClose}
              className="rounded-md p-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100 transition-colors"
              aria-label="Close output panel"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>

        {/* Terminal Output */}
        <div
          ref={scrollRef}
          className="h-64 sm:h-72 overflow-y-auto px-4 py-3 sm:px-6 font-mono text-xs leading-relaxed text-zinc-300"
        >
          {run.lines.length === 0 && run.status === 'running' && (
            <div className="text-zinc-500">Waiting for output...</div>
          )}
          {run.lines.map((line, i) => (
            <div key={i} className="whitespace-pre-wrap break-words">
              {line || '\u00A0'}
            </div>
          ))}
          {run.error && (
            <div className="mt-2 rounded border border-red-500/30 bg-red-500/10 px-2.5 py-1.5 text-red-300">
              Error: {run.error}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
