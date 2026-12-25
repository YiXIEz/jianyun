export type ItemType = 'text' | 'image' | 'file'

export interface SyncItem {
  id: string
  type: ItemType
  content: string
  file_key?: string
  file_name?: string
  mime_type?: string
  file_size?: number
  file_url?: string
  device: string
  pinned: boolean
  created_at: number
}

export interface ClientConfig {
  serverUrl: string // "" means same origin
  token: string
  device: string
}

const STORAGE_KEY = 'jianyun_config_v1'

export function loadConfig(): ClientConfig {
  const params = new URLSearchParams(window.location.search)
  const urlToken = params.get('token')
  const urlDevice = params.get('device')
  const urlServer = params.get('server')

  let saved: Partial<ClientConfig> = {}
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (raw) saved = JSON.parse(raw)
  } catch {
    // ignore
  }

  const guessDevice = () => {
    const ua = navigator.userAgent
    if (/Android/i.test(ua)) return 'Android'
    if (/Macintosh|Mac OS X/i.test(ua)) return 'Mac'
    if (/iPhone|iPad/i.test(ua)) return 'iOS'
    return 'Web'
  }

  const cfg: ClientConfig = {
    serverUrl: (urlServer ?? saved.serverUrl ?? '').replace(/\/+$/, ''),
    token: urlToken ?? saved.token ?? 'jianyun-dev-token',
    device: urlDevice ?? saved.device ?? guessDevice(),
  }

  if (urlToken || urlDevice || urlServer) {
    saveConfig(cfg)
  }
  return cfg
}

export function saveConfig(cfg: ClientConfig) {
  localStorage.setItem(STORAGE_KEY, JSON.stringify({
    serverUrl: cfg.serverUrl.replace(/\/+$/, ''),
    token: cfg.token.trim(),
    device: cfg.device.trim() || 'Web',
  }))
}

export function apiUrl(cfg: ClientConfig, path: string): string {
  return `${cfg.serverUrl}${path}`
}

export function resolveFileUrl(cfg: ClientConfig, item: SyncItem, download = false): string {
  if (!item.file_url) return ''
  if (item.file_url.startsWith('http://') || item.file_url.startsWith('https://')) {
    if (!download) return item.file_url
    return `${apiUrl(cfg, `/api/v1/files/${item.id}`)}?token=${encodeURIComponent(cfg.token)}&download=1`
  }
  const base = apiUrl(cfg, item.file_url)
  return download ? `${base}&download=1` : base
}

async function request<T>(cfg: ClientConfig, path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  headers.set('Authorization', `Bearer ${cfg.token}`)
  headers.set('X-Device-Name', cfg.device)

  const res = await fetch(apiUrl(cfg, path), { ...init, headers })
  if (res.status === 401) {
    throw new Error('UNAUTHORIZED')
  }
  if (!res.ok) {
    let msg = `请求失败 (${res.status})`
    try {
      const data = await res.json()
      if (data.error) msg = data.error
    } catch {
      // ignore
    }
    throw new Error(msg)
  }
  return res.json() as Promise<T>
}

export async function listItems(
  cfg: ClientConfig,
  opts: { q?: string; type?: string; pinned?: boolean; limit?: number } = {},
): Promise<SyncItem[]> {
  const params = new URLSearchParams()
  if (opts.q) params.set('q', opts.q)
  if (opts.type && opts.type !== 'all') params.set('type', opts.type)
  if (opts.pinned) params.set('pinned', '1')
  if (opts.limit) params.set('limit', String(opts.limit))
  const qs = params.toString()
  const data = await request<{ items: SyncItem[] }>(cfg, `/api/v1/items${qs ? `?${qs}` : ''}`)
  return data.items ?? []
}

export async function sendText(cfg: ClientConfig, content: string): Promise<SyncItem> {
  return request<SyncItem>(cfg, '/api/v1/items/text', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content, device: cfg.device }),
  })
}

export async function uploadFile(cfg: ClientConfig, file: File, caption = ''): Promise<SyncItem> {
  // 1. Ask backend whether to use S3/R2 direct presigned PUT or multipart upload
  const presign = await request<{ mode: 'presigned' | 'multipart'; upload_url: string; file_key?: string }>(
    cfg,
    '/api/v1/uploads/presign',
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        file_name: file.name,
        mime_type: file.type || 'application/octet-stream',
        file_size: file.size,
      }),
    },
  )

  if (presign.mode === 'presigned' && presign.file_key) {
    const putRes = await fetch(presign.upload_url, {
      method: 'PUT',
      headers: { 'Content-Type': file.type || 'application/octet-stream' },
      body: file,
    })
    if (!putRes.ok) {
      throw new Error(`直传云存储失败 (${putRes.status})`)
    }
    return request<SyncItem>(cfg, '/api/v1/items/file', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        file_key: presign.file_key,
        file_name: file.name,
        mime_type: file.type || 'application/octet-stream',
        file_size: file.size,
        content: caption,
        device: cfg.device,
      }),
    })
  }

  // Multipart fallback (local storage mode)
  const form = new FormData()
  form.append('file', file)
  form.append('device', cfg.device)
  if (caption) form.append('content', caption)

  return request<SyncItem>(cfg, '/api/v1/items/upload', {
    method: 'POST',
    body: form,
  })
}

export async function setPinned(cfg: ClientConfig, id: string, pinned: boolean): Promise<SyncItem> {
  return request<SyncItem>(cfg, `/api/v1/items/${id}/pin`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ pinned }),
  })
}

export async function deleteItem(cfg: ClientConfig, id: string): Promise<void> {
  await request(cfg, `/api/v1/items/${id}`, { method: 'DELETE' })
}

export function subscribeEvents(
  cfg: ClientConfig,
  handlers: {
    onOpen?: () => void
    onError?: () => void
    onEvent: (ev: { type: string; data?: any }) => void
  },
): () => void {
  const url = `${apiUrl(cfg, '/api/v1/events')}?token=${encodeURIComponent(cfg.token)}`
  const es = new EventSource(url)

  es.addEventListener('connected', () => handlers.onOpen?.())
  es.onopen = () => handlers.onOpen?.()
  es.onerror = () => handlers.onError?.()
  es.onmessage = (e) => {
    try {
      const parsed = JSON.parse(e.data)
      handlers.onEvent(parsed)
    } catch {
      // ignore
    }
  }

  return () => es.close()
}
