import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  Check,
  Cloud,
  Copy,
  Download,
  ExternalLink,
  FileText,
  Image as ImageIcon,
  Paperclip,
  Pin,
  Search,
  Send,
  Settings,
  Trash2,
  Upload,
  X,
} from 'lucide-react'
import {
  ClientConfig,
  SyncItem,
  UploadProgress,
  deleteItem,
  listItems,
  loadConfig,
  resolveFileUrl,
  saveConfig,
  sendText,
  setPinned,
  subscribeEvents,
  uploadFile,
} from './api'

type FilterTab = 'all' | 'text' | 'image' | 'file' | 'pinned'

function formatSize(bytes?: number): string {
  if (!bytes) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`
  return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`
}

function formatTime(ts: number): string {
  const diff = Date.now() - ts
  if (diff < 60_000) return '刚刚'
  if (diff < 3_600_000) return `${Math.floor(diff / 60_000)} 分钟前`
  if (diff < 86_400_000) return `${Math.floor(diff / 3_600_000)} 小时前`
  const d = new Date(ts)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getMonth() + 1}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

function extractUrl(text: string): string | null {
  const trimmed = text.trim()
  if (/^https?:\/\/\S+$/i.test(trimmed)) return trimmed
  return null
}

export default function App() {
  const [cfg, setCfg] = useState<ClientConfig>(() => loadConfig())
  const [items, setItems] = useState<SyncItem[]>([])
  const [loading, setLoading] = useState(true)
  const [connected, setConnected] = useState(false)
  const [authError, setAuthError] = useState(false)

  const [tab, setTab] = useState<FilterTab>('all')
  const [query, setQuery] = useState('')
  const [draft, setDraft] = useState('')
  const [sending, setSending] = useState(false)
  const [uploadProgress, setUploadProgress] = useState<UploadProgress | null>(null)
  const [dragging, setDragging] = useState(false)

  const [copiedId, setCopiedId] = useState<string | null>(null)
  const [toast, setToast] = useState<string | null>(null)
  const [previewUrl, setPreviewUrl] = useState<string | null>(null)
  const [showSettings, setShowSettings] = useState(false)
  const [settingsForm, setSettingsForm] = useState<ClientConfig>(cfg)

  const fileInputRef = useRef<HTMLInputElement>(null)
  const toastTimer = useRef<number | null>(null)
  const uploadAbortRef = useRef<AbortController | null>(null)

  const showToast = useCallback((msg: string) => {
    setToast(msg)
    if (toastTimer.current) window.clearTimeout(toastTimer.current)
    toastTimer.current = window.setTimeout(() => setToast(null), 2200)
  }, [])

  const fetchList = useCallback(async () => {
    try {
      setLoading(true)
      const data = await listItems(cfg, {
        q: query.trim() || undefined,
        type: tab === 'all' || tab === 'pinned' ? undefined : tab,
        pinned: tab === 'pinned',
        limit: 80,
      })
      setItems(data)
      setAuthError(false)
    } catch (err: any) {
      if (err?.message === 'UNAUTHORIZED') {
        setAuthError(true)
        setShowSettings(true)
      } else {
        showToast(err?.message || '加载失败')
      }
    } finally {
      setLoading(false)
    }
  }, [cfg, query, tab, showToast])

  // Debounced fetch when search or filter changes
  useEffect(() => {
    const t = window.setTimeout(() => {
      void fetchList()
    }, 150)
    return () => window.clearTimeout(t)
  }, [fetchList])

  // Real-time SSE subscription
  useEffect(() => {
    const close = subscribeEvents(cfg, {
      onOpen: () => setConnected(true),
      onError: () => setConnected(false),
      onEvent: (ev) => {
        if (ev.type === 'item.created' && ev.data) {
          const created = ev.data as SyncItem
          setItems((prev) => {
            if (prev.some((x) => x.id === created.id)) return prev
            const pinned = prev.filter((x) => x.pinned)
            const normal = prev.filter((x) => !x.pinned)
            return created.pinned ? [created, ...pinned, ...normal] : [...pinned, created, ...normal]
          })
        } else if (ev.type === 'item.updated' && ev.data) {
          const updated = ev.data as SyncItem
          setItems((prev) => {
            const next = prev.map((x) => (x.id === updated.id ? updated : x))
            return next.sort((a, b) => Number(b.pinned) - Number(a.pinned) || b.created_at - a.created_at)
          })
        } else if (ev.type === 'item.deleted' && ev.data?.id) {
          setItems((prev) => prev.filter((x) => x.id !== ev.data.id))
        }
      },
    })
    return close
  }, [cfg])

  const handleSendText = async () => {
    const text = draft.trim()
    if (!text || sending) return
    try {
      setSending(true)
      const created = await sendText(cfg, text)
      setDraft('')
      setItems((prev) => (prev.some((x) => x.id === created.id) ? prev : [created, ...prev]))
      showToast('已发送到云端')
    } catch (err: any) {
      showToast(err?.message || '发送失败')
    } finally {
      setSending(false)
    }
  }

  const handleFiles = async (files: FileList | File[]) => {
    const list = Array.from(files)
    if (list.length === 0 || sending) return
    const controller = new AbortController()
    uploadAbortRef.current = controller
    try {
      setSending(true)
      for (const file of list) {
        setUploadProgress({
          fileName: file.name,
          loaded: 0,
          total: file.size,
          percent: 0,
          speedBps: 0,
        })
        const created = await uploadFile(cfg, file, '', {
          onProgress: (p) => setUploadProgress(p),
          signal: controller.signal,
        })
        setItems((prev) => (prev.some((x) => x.id === created.id) ? prev : [created, ...prev]))
      }
      showToast(list.length === 1 ? `已上传 ${list[0].name}` : `已上传 ${list.length} 个文件`)
    } catch (err: any) {
      if (err?.message === 'ABORTED') {
        showToast('已取消上传')
      } else {
        showToast(err?.message || '上传失败')
      }
    } finally {
      uploadAbortRef.current = null
      setUploadProgress(null)
      setSending(false)
    }
  }

  const handlePaste = (e: React.ClipboardEvent<HTMLTextAreaElement>) => {
    const files: File[] = []
    for (const item of Array.from(e.clipboardData.items)) {
      if (item.kind === 'file') {
        const f = item.getAsFile()
        if (f) files.push(f)
      }
    }
    if (files.length > 0) {
      e.preventDefault()
      void handleFiles(files)
    }
  }

  const handleCopyText = async (item: SyncItem) => {
    try {
      await navigator.clipboard.writeText(item.content)
      setCopiedId(item.id)
      showToast('已复制到剪贴板')
      window.setTimeout(() => setCopiedId((cur) => (cur === item.id ? null : cur)), 1500)
    } catch {
      showToast('复制失败，请检查浏览器权限')
    }
  }

  const handleTogglePin = async (item: SyncItem) => {
    try {
      const updated = await setPinned(cfg, item.id, !item.pinned)
      setItems((prev) =>
        prev
          .map((x) => (x.id === updated.id ? updated : x))
          .sort((a, b) => Number(b.pinned) - Number(a.pinned) || b.created_at - a.created_at),
      )
    } catch (err: any) {
      showToast(err?.message || '操作失败')
    }
  }

  const handleDelete = async (item: SyncItem) => {
    try {
      await deleteItem(cfg, item.id)
      setItems((prev) => prev.filter((x) => x.id !== item.id))
      showToast('已删除')
    } catch (err: any) {
      showToast(err?.message || '删除失败')
    }
  }

  const handleSaveSettings = (e: React.FormEvent) => {
    e.preventDefault()
    saveConfig(settingsForm)
    setCfg({ ...settingsForm, serverUrl: settingsForm.serverUrl.replace(/\/+$/, '') })
    setShowSettings(false)
    showToast('设置已保存')
  }

  const visibleItems = useMemo(() => {
    return items.filter((item) => {
      if (tab === 'pinned' && !item.pinned) return false
      if (tab !== 'all' && tab !== 'pinned' && item.type !== tab) return false
      return true
    })
  }, [items, tab])

  return (
    <div
      className="min-h-screen flex flex-col bg-slate-50 text-slate-900"
      onDragOver={(e) => {
        e.preventDefault()
        setDragging(true)
      }}
      onDragLeave={(e) => {
        if (e.currentTarget === e.target) setDragging(false)
      }}
      onDrop={(e) => {
        e.preventDefault()
        setDragging(false)
        if (e.dataTransfer.files?.length) {
          void handleFiles(e.dataTransfer.files)
        }
      }}
    >
      {/* Drag overlay */}
      {dragging && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-blue-600/15 backdrop-blur-xs border-2 border-dashed border-blue-500 m-3 rounded-2xl pointer-events-none">
          <div className="bg-white/95 px-6 py-4 rounded-xl shadow-lg flex items-center gap-3 text-blue-600 font-medium">
            <Upload className="w-5 h-5" />
            <span>松手立即上传到简云</span>
          </div>
        </div>
      )}

      {/* Header */}
      <header className="sticky top-0 z-20 bg-white/85 backdrop-blur-md border-b border-slate-200/80">
        <div className="max-w-3xl mx-auto px-4 h-13 flex items-center justify-between">
          <div className="flex items-center gap-2.5">
            <div className="w-8 h-8 rounded-xl bg-gradient-to-br from-blue-500 to-indigo-600 text-white flex items-center justify-center shadow-xs">
              <Cloud className="w-4.5 h-4.5" />
            </div>
            <div>
              <h1 className="text-base font-semibold tracking-tight leading-none">简云</h1>
              <div className="flex items-center gap-1.5 mt-0.5 text-[11px] text-slate-500">
                <span className={`inline-block w-1.5 h-1.5 rounded-full ${connected ? 'bg-emerald-500' : 'bg-amber-400'}`} />
                <span>{connected ? '实时同步中' : '连接中...'}</span>
                <span className="text-slate-300">·</span>
                <span>{cfg.device}</span>
              </div>
            </div>
          </div>

          <button
            onClick={() => {
              setSettingsForm(cfg)
              setShowSettings(true)
            }}
            className="p-2 rounded-lg text-slate-500 hover:text-slate-800 hover:bg-slate-100 transition"
            title="连接设置"
          >
            <Settings className="w-4.5 h-4.5" />
          </button>
        </div>
      </header>

      {/* Main */}
      <main className="flex-1 max-w-3xl w-full mx-auto px-4 py-4 flex flex-col gap-3.5">
        {/* Composer */}
        <section className="bg-white rounded-2xl border border-slate-200/90 shadow-xs p-3 focus-within:border-blue-400 focus-within:ring-2 focus-within:ring-blue-100 transition">
          <textarea
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onPaste={handlePaste}
            onKeyDown={(e) => {
              if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
                e.preventDefault()
                void handleSendText()
              }
            }}
            placeholder="输入文字、粘贴截图 (⌘V)，或拖入任意文件发送...  (⌘ + Enter 发送)"
            rows={2}
            className="w-full resize-none bg-transparent text-sm text-slate-800 placeholder:text-slate-400 focus:outline-none"
          />
          <div className="flex items-center justify-between pt-2 mt-1 border-t border-slate-100">
            <div className="flex items-center gap-1">
              <input
                ref={fileInputRef}
                type="file"
                multiple
                className="hidden"
                onChange={(e) => {
                  if (e.target.files?.length) {
                    void handleFiles(e.target.files)
                    e.target.value = ''
                  }
                }}
              />
              <button
                type="button"
                disabled={sending}
                onClick={() => fileInputRef.current?.click()}
                className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-medium text-slate-600 hover:bg-slate-100 transition disabled:opacity-50"
              >
                <Paperclip className="w-3.5 h-3.5" />
                <span>图片 / 文件</span>
              </button>
            </div>

            <button
              type="button"
              disabled={sending || !draft.trim()}
              onClick={() => void handleSendText()}
              className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-xl bg-blue-600 text-white text-xs font-medium hover:bg-blue-700 active:scale-[0.98] transition disabled:opacity-40"
            >
              <Send className="w-3.5 h-3.5" />
              <span>{sending ? '发送中...' : '发送'}</span>
            </button>
          </div>

          {uploadProgress && (
            <div className="mt-2.5 pt-2.5 border-t border-slate-100 flex flex-col gap-1.5">
              <div className="flex items-center justify-between text-xs gap-2">
                <span className="text-slate-700 font-medium truncate">
                  正在上传：{uploadProgress.fileName}
                </span>
                <div className="flex items-center gap-2 shrink-0 text-slate-500">
                  <span>
                    {formatSize(uploadProgress.loaded)} / {formatSize(uploadProgress.total)}
                  </span>
                  {uploadProgress.speedBps > 0 && (
                    <span className="text-blue-600 font-medium">
                      {formatSize(uploadProgress.speedBps)}/s
                    </span>
                  )}
                  <span className="font-semibold text-slate-700">{uploadProgress.percent}%</span>
                  <button
                    type="button"
                    onClick={() => uploadAbortRef.current?.abort()}
                    className="text-slate-400 hover:text-red-600 transition"
                    title="取消上传"
                  >
                    <X className="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>
              <div className="w-full h-1.5 bg-slate-100 rounded-full overflow-hidden">
                <div
                  className="h-full bg-blue-600 rounded-full transition-all duration-150"
                  style={{ width: `${uploadProgress.percent}%` }}
                />
              </div>
            </div>
          )}
        </section>

        {/* Search & Tabs */}
        <section className="flex flex-col sm:flex-row sm:items-center gap-2">
          <div className="relative flex-1">
            <Search className="w-4 h-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="搜索历史文本、文件名、设备..."
              className="w-full pl-9 pr-8 py-1.5 text-sm bg-white rounded-xl border border-slate-200/90 focus:outline-none focus:border-blue-400"
            />
            {query && (
              <button
                onClick={() => setQuery('')}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600"
              >
                <X className="w-3.5 h-3.5" />
              </button>
            )}
          </div>

          <div className="flex items-center gap-1 bg-slate-200/60 p-1 rounded-xl self-start sm:self-auto">
            {([
              ['all', '全部'],
              ['text', '文本'],
              ['image', '图片'],
              ['file', '文件'],
              ['pinned', '置顶'],
            ] as [FilterTab, string][]).map(([key, label]) => (
              <button
                key={key}
                onClick={() => setTab(key)}
                className={`px-2.5 py-1 rounded-lg text-xs font-medium transition ${
                  tab === key
                    ? 'bg-white text-slate-900 shadow-2xs'
                    : 'text-slate-600 hover:text-slate-900'
                }`}
              >
                {label}
              </button>
            ))}
          </div>
        </section>

        {/* Items list */}
        <section className="flex flex-col gap-2.5 pb-8">
          {authError && (
            <div className="bg-amber-50 border border-amber-200 text-amber-800 rounded-xl p-3 text-xs flex items-center justify-between">
              <span>API Token 未通过验证，请点击设置填写正确的密钥。</span>
              <button
                onClick={() => setShowSettings(true)}
                className="px-2.5 py-1 bg-amber-600 text-white rounded-lg font-medium"
              >
                去设置
              </button>
            </div>
          )}

          {loading && visibleItems.length === 0 ? (
            <div className="text-center py-14 text-sm text-slate-400">加载中...</div>
          ) : visibleItems.length === 0 ? (
            <div className="text-center py-14 bg-white/70 rounded-2xl border border-dashed border-slate-200">
              <Cloud className="w-8 h-8 text-slate-300 mx-auto mb-2" />
              <p className="text-sm text-slate-500">暂无内容</p>
              <p className="text-xs text-slate-400 mt-1">在上方输入、粘贴截图，或在 Mac 上选中内容按 ⌥S 发送</p>
            </div>
          ) : (
            visibleItems.map((item) => {
              const link = item.type === 'text' ? extractUrl(item.content) : null
              const viewUrl = resolveFileUrl(cfg, item, false)
              const downloadUrl = resolveFileUrl(cfg, item, true)

              return (
                <article
                  key={item.id}
                  className={`group bg-white rounded-2xl border p-3.5 shadow-2xs transition hover:shadow-xs ${
                    item.pinned ? 'border-blue-200 bg-blue-50/20' : 'border-slate-200/80'
                  }`}
                >
                  {/* Body */}
                  {item.type === 'text' && (
                    <div className="text-sm text-slate-800 whitespace-pre-wrap break-words leading-relaxed max-h-60 overflow-y-auto">
                      {item.content}
                    </div>
                  )}

                  {item.type === 'image' && (
                    <div className="flex flex-col gap-2">
                      {item.content && <p className="text-sm text-slate-700">{item.content}</p>}
                      <img
                        src={viewUrl}
                        alt={item.file_name || 'image'}
                        onClick={() => setPreviewUrl(viewUrl)}
                        className="max-h-64 w-auto max-w-full rounded-xl border border-slate-200/80 object-contain cursor-zoom-in bg-slate-100 self-start"
                        loading="lazy"
                      />
                      <div className="text-xs text-slate-400 flex items-center gap-2">
                        <ImageIcon className="w-3.5 h-3.5" />
                        <span className="truncate">{item.file_name}</span>
                        <span>{formatSize(item.file_size)}</span>
                      </div>
                    </div>
                  )}

                  {item.type === 'file' && (
                    <div className="flex items-center gap-3 bg-slate-50 rounded-xl p-2.5 border border-slate-200/70">
                      <div className="w-9 h-9 rounded-lg bg-blue-100 text-blue-600 flex items-center justify-center shrink-0">
                        <FileText className="w-4.5 h-4.5" />
                      </div>
                      <div className="min-w-0 flex-1">
                        <p className="text-sm font-medium text-slate-800 truncate">{item.file_name}</p>
                        <p className="text-xs text-slate-400">
                          {formatSize(item.file_size)} · {item.mime_type || '文件'}
                        </p>
                      </div>
                      <a
                        href={downloadUrl}
                        target="_blank"
                        rel="noreferrer"
                        className="px-3 py-1.5 rounded-lg bg-white border border-slate-200 text-xs font-medium text-slate-700 hover:bg-slate-100 inline-flex items-center gap-1 shrink-0"
                      >
                        <Download className="w-3.5 h-3.5" />
                        <span>下载</span>
                      </a>
                    </div>
                  )}

                  {/* Footer meta + actions */}
                  <div className="flex items-center justify-between mt-3 pt-2 border-t border-slate-100 text-xs text-slate-400">
                    <div className="flex items-center gap-2">
                      <span className="px-1.5 py-0.5 rounded-md bg-slate-100 text-slate-600 font-medium text-[11px]">
                        {item.device || '未知设备'}
                      </span>
                      <span>{formatTime(item.created_at)}</span>
                      {item.pinned && <span className="text-blue-600 font-medium">· 已置顶</span>}
                    </div>

                    <div className="flex items-center gap-1">
                      {item.type === 'text' && (
                        <button
                          onClick={() => void handleCopyText(item)}
                          className="inline-flex items-center gap-1 px-2 py-1 rounded-lg text-slate-600 hover:bg-slate-100 transition"
                          title="复制文本"
                        >
                          {copiedId === item.id ? (
                            <>
                              <Check className="w-3.5 h-3.5 text-emerald-600" />
                              <span className="text-emerald-600">已复制</span>
                            </>
                          ) : (
                            <>
                              <Copy className="w-3.5 h-3.5" />
                              <span>复制</span>
                            </>
                          )}
                        </button>
                      )}

                      {link && (
                        <a
                          href={link}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 px-2 py-1 rounded-lg text-blue-600 hover:bg-blue-50 transition"
                          title="打开链接"
                        >
                          <ExternalLink className="w-3.5 h-3.5" />
                          <span>打开</span>
                        </a>
                      )}

                      {item.type === 'image' && (
                        <a
                          href={downloadUrl}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 px-2 py-1 rounded-lg text-slate-600 hover:bg-slate-100 transition"
                          title="下载原图"
                        >
                          <Download className="w-3.5 h-3.5" />
                          <span>原图</span>
                        </a>
                      )}

                      <button
                        onClick={() => void handleTogglePin(item)}
                        className={`p-1.5 rounded-lg transition ${
                          item.pinned
                            ? 'text-blue-600 bg-blue-50 hover:bg-blue-100'
                            : 'text-slate-400 hover:text-slate-700 hover:bg-slate-100'
                        }`}
                        title={item.pinned ? '取消置顶' : '置顶'}
                      >
                        <Pin className="w-3.5 h-3.5" />
                      </button>

                      <button
                        onClick={() => void handleDelete(item)}
                        className="p-1.5 rounded-lg text-slate-400 hover:text-red-600 hover:bg-red-50 transition"
                        title="删除"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </div>
                </article>
              )
            })
          )}
        </section>
      </main>

      {/* Image preview modal */}
      {previewUrl && (
        <div
          className="fixed inset-0 z-50 bg-black/80 flex items-center justify-center p-4"
          onClick={() => setPreviewUrl(null)}
        >
          <img src={previewUrl} alt="preview" className="max-h-[90vh] max-w-[92vw] rounded-xl shadow-2xl object-contain" />
        </div>
      )}

      {/* Settings modal */}
      {showSettings && (
        <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-xs flex items-center justify-center p-4">
          <form
            onSubmit={handleSaveSettings}
            className="bg-white rounded-2xl shadow-xl w-full max-w-md p-5 flex flex-col gap-4"
          >
            <div className="flex items-center justify-between">
              <h2 className="text-base font-semibold">连接设置</h2>
              <button
                type="button"
                onClick={() => setShowSettings(false)}
                className="p-1 rounded-lg text-slate-400 hover:bg-slate-100"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <div className="flex flex-col gap-1">
              <label className="text-xs font-medium text-slate-600">服务器地址（留空表示当前域名）</label>
              <input
                type="text"
                value={settingsForm.serverUrl}
                onChange={(e) => setSettingsForm({ ...settingsForm, serverUrl: e.target.value })}
                placeholder="例如 http://localhost:8080 或 https://clip.yourdomain.com"
                className="px-3 py-2 text-sm rounded-xl border border-slate-200 focus:outline-none focus:border-blue-400"
              />
            </div>

            <div className="flex flex-col gap-1">
              <label className="text-xs font-medium text-slate-600">API Token</label>
              <input
                type="password"
                value={settingsForm.token}
                onChange={(e) => setSettingsForm({ ...settingsForm, token: e.target.value })}
                placeholder="服务端配置的 API_TOKEN"
                className="px-3 py-2 text-sm rounded-xl border border-slate-200 focus:outline-none focus:border-blue-400"
              />
            </div>

            <div className="flex flex-col gap-1">
              <label className="text-xs font-medium text-slate-600">当前设备名称</label>
              <input
                type="text"
                value={settingsForm.device}
                onChange={(e) => setSettingsForm({ ...settingsForm, device: e.target.value })}
                placeholder="例如 MacBook Pro / 小米手机"
                className="px-3 py-2 text-sm rounded-xl border border-slate-200 focus:outline-none focus:border-blue-400"
              />
            </div>

            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setShowSettings(false)}
                className="px-4 py-2 text-xs font-medium rounded-xl text-slate-600 hover:bg-slate-100"
              >
                取消
              </button>
              <button
                type="submit"
                className="px-4 py-2 text-xs font-medium rounded-xl bg-blue-600 text-white hover:bg-blue-700"
              >
                保存并重连
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Toast */}
      {toast && (
        <div className="fixed bottom-5 left-1/2 -translate-x-1/2 z-50 bg-slate-900 text-white text-xs font-medium px-4 py-2 rounded-full shadow-lg">
          {toast}
        </div>
      )}
    </div>
  )
}
