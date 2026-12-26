import type { AppSummary, EnvEntry, LogTailResult } from './types'

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    credentials: 'same-origin',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
    ...init,
  })

  if (!res.ok) {
    let msg = res.statusText || 'Request failed'
    try {
      const data = (await res.json()) as { error?: string }
      if (data.error) msg = data.error
    } catch {
      // ignore json parse failure
    }
    throw new ApiError(res.status, msg)
  }

  return (await res.json()) as T
}

export async function checkAuth(): Promise<boolean> {
  const res = await request<{ authenticated: boolean }>('/api/auth/me')
  return res.authenticated
}

export async function login(token: string): Promise<void> {
  await request<{ authenticated: boolean }>('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify({ token }),
  })
}

export async function logout(): Promise<void> {
  await request<{ authenticated: boolean }>('/api/auth/logout', {
    method: 'POST',
  })
}

export async function fetchApps(fetchGit = false): Promise<AppSummary[]> {
  const qs = fetchGit ? '?fetch=1' : ''
  const res = await request<{ apps: AppSummary[] }>(`/api/apps${qs}`)
  return res.apps
}

export async function fetchAppEnv(appId: string): Promise<EnvEntry[]> {
  const res = await request<{ entries: EnvEntry[] }>(`/api/apps/${encodeURIComponent(appId)}/env`)
  return res.entries
}

export async function saveAppEnv(appId: string, entries: EnvEntry[]): Promise<void> {
  await request<{ saved: boolean; count: number }>(`/api/apps/${encodeURIComponent(appId)}/env`, {
    method: 'PUT',
    body: JSON.stringify({ entries }),
  })
}

export async function fetchAppLogs(
  appId: string,
  opts: { lines: number; level: string; q: string },
): Promise<LogTailResult> {
  const params = new URLSearchParams({
    lines: String(opts.lines),
    level: opts.level,
  })
  if (opts.q.trim()) {
    params.set('q', opts.q.trim())
  }
  return request<LogTailResult>(`/api/apps/${encodeURIComponent(appId)}/logs?${params.toString()}`)
}

export interface StreamHandlers {
  onStart?: (data: { startedAt: string }) => void
  onLog: (line: string) => void
  onDone: (data: { exitCode: number; durationMs: number; error?: string }) => void
}

export async function streamAppAction(
  appId: string,
  actionId: string,
  handlers: StreamHandlers,
  signal?: AbortSignal,
): Promise<void> {
  const res = await fetch(
    `/api/apps/${encodeURIComponent(appId)}/actions/${encodeURIComponent(actionId)}/stream`,
    {
      method: 'POST',
      credentials: 'same-origin',
      signal,
    },
  )

  if (!res.ok) {
    let msg = res.statusText || 'Failed to start action'
    try {
      const data = (await res.json()) as { error?: string }
      if (data.error) msg = data.error
    } catch {
      // ignore
    }
    throw new ApiError(res.status, msg)
  }

  if (!res.body) {
    throw new Error('Streaming response body unavailable')
  }

  const reader = res.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''

  const processEventBlock = (block: string) => {
    let eventName = 'message'
    const dataLines: string[] = []
    for (const rawLine of block.split('\n')) {
      if (rawLine.startsWith('event:')) {
        eventName = rawLine.slice(6).trim()
      } else if (rawLine.startsWith('data:')) {
        dataLines.push(rawLine.slice(5).trim())
      }
    }
    if (dataLines.length === 0) return
    const rawData = dataLines.join('\n')
    try {
      const parsed = JSON.parse(rawData) as Record<string, unknown>
      if (eventName === 'start') {
        handlers.onStart?.({ startedAt: String(parsed.startedAt ?? '') })
      } else if (eventName === 'log') {
        handlers.onLog(String(parsed.line ?? ''))
      } else if (eventName === 'done') {
        handlers.onDone({
          exitCode: Number(parsed.exitCode ?? -1),
          durationMs: Number(parsed.durationMs ?? 0),
          error: parsed.error ? String(parsed.error) : undefined,
        })
      }
    } catch {
      handlers.onLog(rawData)
    }
  }

  while (true) {
    const { value, done } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true })
    const parts = buffer.split('\n\n')
    buffer = parts.pop() ?? ''
    for (const part of parts) {
      if (part.trim()) processEventBlock(part)
    }
  }

  if (buffer.trim()) {
    processEventBlock(buffer)
  }
}
