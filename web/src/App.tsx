import { useCallback, useEffect, useState } from 'react'
import { AlertTriangle, Loader2, Server } from 'lucide-react'
import { ApiError, checkAuth, fetchApps, logout, streamAppAction } from './api'
import { ActionDrawer } from './components/ActionDrawer'
import { AppCard } from './components/AppCard'
import { EnvEditorModal } from './components/EnvEditorModal'
import { Header } from './components/Header'
import { LogViewerModal } from './components/LogViewerModal'
import { LoginScreen } from './components/LoginScreen'
import type { ActionConfig, ActionRunState, AppSummary } from './types'

export function App() {
  const [authState, setAuthState] = useState<'loading' | 'authenticated' | 'unauthenticated'>('loading')
  const [apps, setApps] = useState<AppSummary[]>([])
  const [refreshing, setRefreshing] = useState(false)
  const [fetchingGit, setFetchingGit] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const [activeRun, setActiveRun] = useState<ActionRunState | null>(null)
  const [envApp, setEnvApp] = useState<AppSummary | null>(null)
  const [logApp, setLogApp] = useState<AppSummary | null>(null)

  const loadApps = useCallback(async (fetchGit = false) => {
    if (fetchGit) {
      setFetchingGit(true)
    } else {
      setRefreshing(true)
    }
    setError(null)
    try {
      const list = await fetchApps(fetchGit)
      setApps(list)
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setAuthState('unauthenticated')
        return
      }
      setError(err instanceof Error ? err.message : 'Failed to load apps')
    } finally {
      setRefreshing(false)
      setFetchingGit(false)
    }
  }, [])

  useEffect(() => {
    checkAuth()
      .then((ok) => {
        setAuthState(ok ? 'authenticated' : 'unauthenticated')
      })
      .catch(() => {
        setAuthState('unauthenticated')
      })
  }, [])

  useEffect(() => {
    if (authState === 'authenticated') {
      void loadApps(false)
    }
  }, [authState, loadApps])

  const handleLogout = async () => {
    await logout().catch(() => {})
    setApps([])
    setActiveRun(null)
    setAuthState('unauthenticated')
  }

  const handleRunAction = useCallback(
    async (app: AppSummary, action: ActionConfig) => {
      setActiveRun({
        appId: app.id,
        appName: app.name,
        actionId: action.id,
        actionLabel: action.label,
        status: 'running',
        lines: [],
      })

      try {
        await streamAppAction(app.id, action.id, {
          onStart: ({ startedAt }) => {
            setActiveRun((prev) => (prev ? { ...prev, startedAt } : prev))
          },
          onLog: (line) => {
            setActiveRun((prev) => (prev ? { ...prev, lines: [...prev.lines, line] } : prev))
          },
          onDone: ({ exitCode, durationMs, error: doneErr }) => {
            setActiveRun((prev) =>
              prev
                ? {
                    ...prev,
                    status: exitCode === 0 && !doneErr ? 'success' : 'error',
                    exitCode,
                    durationMs,
                    error: doneErr,
                  }
                : prev,
            )
          },
        })
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          setAuthState('unauthenticated')
          return
        }
        setActiveRun((prev) =>
          prev
            ? {
                ...prev,
                status: 'error',
                error: err instanceof Error ? err.message : 'Action stream failed',
              }
            : prev,
        )
      } finally {
        void loadApps(false)
      }
    },
    [loadApps],
  )

  const handleSaveAndRestart = useCallback(
    (app: AppSummary) => {
      if (!app.restartAction) return
      const restartAct = app.actions.find((a) => a.id === app.restartAction)
      if (restartAct) {
        void handleRunAction(app, restartAct)
      }
    },
    [handleRunAction],
  )

  if (authState === 'loading') {
    return (
      <div className="min-h-screen flex items-center justify-center bg-zinc-950 text-zinc-400">
        <Loader2 className="h-5 w-5 animate-spin" />
      </div>
    )
  }

  if (authState === 'unauthenticated') {
    return <LoginScreen onSuccess={() => setAuthState('authenticated')} />
  }

  return (
    <div className={`min-h-screen bg-zinc-950 text-zinc-100 ${activeRun ? 'pb-80' : 'pb-12'}`}>
      <Header
        appCount={apps.length}
        refreshing={refreshing}
        fetchingGit={fetchingGit}
        onRefresh={() => void loadApps(false)}
        onCheckUpdates={() => void loadApps(true)}
        onLogout={() => void handleLogout()}
      />

      <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6">
        {error && (
          <div className="mb-5 flex items-center gap-2 rounded-lg border border-red-500/30 bg-red-500/10 px-4 py-3 text-xs text-red-300">
            <AlertTriangle className="h-4 w-4 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        {apps.length === 0 && !refreshing ? (
          <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-zinc-800 py-16 text-center">
            <Server className="h-8 w-8 text-zinc-600 mb-3" />
            <h2 className="text-sm font-medium text-zinc-300">No apps configured</h2>
            <p className="mt-1 text-xs text-zinc-500 max-w-sm">
              Add your self-hosted apps to <code className="text-zinc-300">apps.json</code> and restart plinlab.
            </p>
          </div>
        ) : (
          <div className="grid gap-4 md:grid-cols-2">
            {apps.map((app) => (
              <AppCard
                key={app.id}
                app={app}
                runningActionId={
                  activeRun?.status === 'running' && activeRun.appId === app.id
                    ? activeRun.actionId
                    : undefined
                }
                onRunAction={(a, act) => void handleRunAction(a, act)}
                onOpenEnv={setEnvApp}
                onOpenLogs={setLogApp}
              />
            ))}
          </div>
        )}
      </main>

      {activeRun && <ActionDrawer run={activeRun} onClose={() => setActiveRun(null)} />}
      {envApp && (
        <EnvEditorModal
          app={envApp}
          onClose={() => setEnvApp(null)}
          onSaveAndRestart={handleSaveAndRestart}
        />
      )}
      {logApp && <LogViewerModal app={logApp} onClose={() => setLogApp(null)} />}
    </div>
  )
}
