import { useEffect, useState } from 'react'
import { Eye, EyeOff, KeyRound, Loader2, Plus, RotateCw, Save, Search, Trash2, X } from 'lucide-react'
import { ApiError, fetchAppEnv, saveAppEnv } from '../api'
import type { AppSummary, EnvEntry } from '../types'

interface EnvEditorModalProps {
  app: AppSummary
  onClose: () => void
  onSaveAndRestart: (app: AppSummary) => void
}

const SECRET_RE = /(KEY|SECRET|TOKEN|PEPPER|PASSWORD)/i

export function EnvEditorModal({ app, onClose, onSaveAndRestart }: EnvEditorModalProps) {
  const [entries, setEntries] = useState<EnvEntry[]>([])
  const [revealed, setRevealed] = useState<Record<number, boolean>>({})
  const [filter, setFilter] = useState('')
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  useEffect(() => {
    let active = true
    setLoading(true)
    setError(null)
    fetchAppEnv(app.id)
      .then((data) => {
        if (active) setEntries(data)
      })
      .catch((err) => {
        if (active) setError(err instanceof ApiError ? err.message : 'Failed to load .env')
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [app.id])

  const updateEntry = (index: number, patch: Partial<EnvEntry>) => {
    setEntries((prev) =>
      prev.map((item, i) => {
        if (i !== index) return item
        const next = { ...item, ...patch }
        if (patch.key !== undefined) {
          next.secret = SECRET_RE.test(next.key)
        }
        return next
      }),
    )
    setNotice(null)
  }

  const addEntry = () => {
    const nextIdx = entries.length
    setEntries((prev) => [...prev, { key: '', value: '', secret: false }])
    setRevealed((prev) => ({ ...prev, [nextIdx]: true }))
    setFilter('')
  }

  const removeEntry = (index: number) => {
    setEntries((prev) => prev.filter((_, i) => i !== index))
    setNotice(null)
  }

  const persist = async (restartAfter: boolean) => {
    const cleaned = entries
      .map((e) => ({ ...e, key: e.key.trim() }))
      .filter((e) => e.key !== '')

    setSaving(true)
    setError(null)
    setNotice(null)
    try {
      await saveAppEnv(app.id, cleaned)
      setEntries(cleaned)
      if (restartAfter) {
        onClose()
        onSaveAndRestart(app)
      } else {
        setNotice('Saved with 0600 permissions.')
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to save .env')
    } finally {
      setSaving(false)
    }
  }

  const q = filter.trim().toLowerCase()

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-xs">
      <div className="flex max-h-[90vh] w-full max-w-3xl flex-col rounded-xl border border-zinc-800 bg-zinc-900 shadow-2xl">
        {/* Header */}
        <div className="flex items-center justify-between border-b border-zinc-800 px-5 py-3.5">
          <div className="flex items-center gap-2.5">
            <KeyRound className="h-4 w-4 text-amber-400" />
            <div>
              <h3 className="text-sm font-semibold text-zinc-100">{app.name} — .env Config</h3>
              <p className="text-[11px] text-zinc-400">
                Comments and key order are preserved. Writes atomically with <code className="text-zinc-300">0600</code> permissions.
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

        {/* Toolbar */}
        <div className="flex items-center gap-2 border-b border-zinc-800/80 px-5 py-2.5">
          <div className="relative flex-1">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-zinc-500" />
            <input
              type="text"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder="Filter keys..."
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 py-1.5 pl-8 pr-3 text-xs text-zinc-100 placeholder-zinc-500 focus:border-emerald-500 focus:outline-none"
            />
          </div>
          <button
            type="button"
            onClick={addEntry}
            className="inline-flex items-center gap-1 rounded-lg border border-zinc-700 bg-zinc-800 px-3 py-1.5 text-xs font-medium text-zinc-200 hover:bg-zinc-700"
          >
            <Plus className="h-3.5 w-3.5" />
            Add Variable
          </button>
        </div>

        {/* Entries List */}
        <div className="flex-1 overflow-y-auto px-5 py-3 space-y-2">
          {loading ? (
            <div className="flex items-center justify-center py-12 text-xs text-zinc-400 gap-2">
              <Loader2 className="h-4 w-4 animate-spin" />
              Loading .env...
            </div>
          ) : entries.length === 0 ? (
            <div className="py-10 text-center text-xs text-zinc-500">
              No environment variables yet. Click &ldquo;Add Variable&rdquo; to create one.
            </div>
          ) : (
            entries.map((entry, idx) => {
              if (q && !entry.key.toLowerCase().includes(q)) return null
              const isMasked = entry.secret && !revealed[idx]
              return (
                <div key={idx} className="flex flex-col sm:flex-row items-stretch sm:items-center gap-2">
                  <input
                    type="text"
                    value={entry.key}
                    onChange={(e) => updateEntry(idx, { key: e.target.value })}
                    placeholder="KEY_NAME"
                    className="sm:w-56 rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-xs text-zinc-200 placeholder-zinc-600 focus:border-emerald-500 focus:outline-none"
                  />
                  <div className="relative flex-1">
                    <input
                      type={isMasked ? 'password' : 'text'}
                      value={entry.value}
                      onChange={(e) => updateEntry(idx, { value: e.target.value })}
                      placeholder="value"
                      className="w-full rounded-lg border border-zinc-800 bg-zinc-950 py-1.5 pl-2.5 pr-9 font-mono text-xs text-zinc-100 placeholder-zinc-600 focus:border-emerald-500 focus:outline-none"
                    />
                    {entry.secret && (
                      <button
                        type="button"
                        onClick={() => setRevealed((prev) => ({ ...prev, [idx]: !prev[idx] }))}
                        className="absolute right-2 top-1/2 -translate-y-1/2 text-zinc-500 hover:text-zinc-200"
                        title={isMasked ? 'Reveal secret' : 'Mask secret'}
                      >
                        {isMasked ? <Eye className="h-3.5 w-3.5" /> : <EyeOff className="h-3.5 w-3.5" />}
                      </button>
                    )}
                  </div>
                  <button
                    type="button"
                    onClick={() => removeEntry(idx)}
                    className="self-end sm:self-auto rounded-lg p-1.5 text-zinc-500 hover:bg-red-500/10 hover:text-red-400"
                    title="Delete variable"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              )
            })
          )}
        </div>

        {/* Footer */}
        <div className="border-t border-zinc-800 px-5 py-3 flex flex-col sm:flex-row sm:items-center justify-between gap-2">
          <div className="text-xs">
            {error && <span className="text-red-400">{error}</span>}
            {notice && <span className="text-emerald-400">{notice}</span>}
          </div>
          <div className="flex items-center justify-end gap-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg border border-zinc-700 px-3 py-1.5 text-xs font-medium text-zinc-300 hover:bg-zinc-800"
            >
              Close
            </button>
            <button
              type="button"
              disabled={saving || loading}
              onClick={() => persist(false)}
              className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-700 bg-zinc-800 px-3 py-1.5 text-xs font-medium text-zinc-100 hover:bg-zinc-700 disabled:opacity-50"
            >
              {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
              Save
            </button>
            {app.restartAction && (
              <button
                type="button"
                disabled={saving || loading}
                onClick={() => persist(true)}
                className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-emerald-500 disabled:opacity-50"
              >
                <RotateCw className="h-3.5 w-3.5" />
                Save &amp; Restart
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}
