import { useEffect, useMemo, useState } from 'react'
import { getTelemetryDebugInfo, setTelemetryUser, trackAction } from './telemetry'

const API_BASE_URL = 'http://localhost:8080/api/v1'
const TOKEN_KEY = 'blog_frontend_token'

const initialForm = {
  title: '',
  excerpt: '',
  content: '',
  status: 'published',
}

function App() {
  const [token, setToken] = useState(() => localStorage.getItem(TOKEN_KEY) || '')
  const [me, setMe] = useState(null)
  const [posts, setPosts] = useState([])
  const [selectedPostId, setSelectedPostId] = useState(null)
  const [selectedPost, setSelectedPost] = useState(null)
  const [loginForm, setLoginForm] = useState({
    identity: 'user0100@example.com',
    password: 'password123',
  })
  const [postForm, setPostForm] = useState(initialForm)
  const [feedback, setFeedback] = useState({ type: '', message: '' })
  const [telemetryInfo, setTelemetryInfo] = useState(() => getTelemetryDebugInfo())
  const [loading, setLoading] = useState({
    posts: false,
    login: false,
    me: false,
    detail: false,
    create: false,
    delete: false,
  })

  const authHeaders = useMemo(() => {
    if (!token) {
      return {}
    }

    return { Authorization: `Bearer ${token}` }
  }, [token])

  const canDeletePost =
    Boolean(me) &&
    Boolean(selectedPost) &&
    (me?.role === 'admin' || Number(me?.id) === Number(selectedPost?.author?.id))

  async function request(path, options = {}) {
    const response = await fetch(`${API_BASE_URL}${path}`, options)
    const contentType = response.headers.get('content-type') || ''
    const data = contentType.includes('application/json') ? await response.json() : null

    if (!response.ok) {
      throw new Error(data?.error || 'Request failed')
    }

    return data
  }

  function refreshTelemetryInfo() {
    const info = getTelemetryDebugInfo()
    setTelemetryInfo(info)
    return info
  }

  function showFeedback(type, message) {
    setFeedback({ type, message })
    refreshTelemetryInfo()
  }

  async function fetchPosts() {
    setLoading((current) => ({ ...current, posts: true }))
    try {
      const data = await request('/posts?limit=12')
      setPosts(data.data || [])
      if (!selectedPostId && data.data?.length) {
        setSelectedPostId(data.data[0].id)
      }
    } catch (error) {
      showFeedback('error', error.message)
    } finally {
      setLoading((current) => ({ ...current, posts: false }))
    }
  }

  async function fetchPostDetail(postId) {
    setLoading((current) => ({ ...current, detail: true }))
    try {
      const data = await request(`/posts/${postId}`)
      setSelectedPost(data.data)
    } catch (error) {
      showFeedback('error', error.message)
    } finally {
      setLoading((current) => ({ ...current, detail: false }))
    }
  }

  async function fetchMe(nextToken = token) {
    if (!nextToken) {
      return
    }

    setLoading((current) => ({ ...current, me: true }))
    try {
      const data = await request('/auth/me', {
        headers: {
          Authorization: `Bearer ${nextToken}`,
        },
      })
      setMe(data.user)
    } catch {
      logout()
    } finally {
      setLoading((current) => ({ ...current, me: false }))
    }
  }

  async function handleLogin(event) {
    event.preventDefault()
    setLoading((current) => ({ ...current, login: true }))

    try {
      const data = await request('/auth/login', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify(loginForm),
      })

      localStorage.setItem(TOKEN_KEY, data.token)
      setToken(data.token)
      setMe(data.user)
      trackAction('login-success', {
        userEmail: data.user.email,
        userRole: data.user.role,
      })
      showFeedback('success', `Login success: ${data.user.email}`)
    } catch (error) {
      trackAction('login-failed', {
        identity: loginForm.identity,
        error: error.message,
      })
      showFeedback('error', error.message)
    } finally {
      setLoading((current) => ({ ...current, login: false }))
    }
  }

  async function handleCreatePost(event) {
    event.preventDefault()
    setLoading((current) => ({ ...current, create: true }))

    try {
      const data = await request('/posts', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          ...authHeaders,
        },
        body: JSON.stringify(postForm),
      })

      setPostForm(initialForm)
      trackAction('post-created', {
        postId: data.data.id,
        title: data.data.title,
        status: data.data.status,
      })
      showFeedback('success', `Created post: ${data.data.title}`)
      await fetchPosts()
      setSelectedPostId(data.data.id)
    } catch (error) {
      showFeedback('error', error.message)
    } finally {
      setLoading((current) => ({ ...current, create: false }))
    }
  }

  async function handleDeletePost() {
    if (!selectedPost) {
      return
    }

    const confirmed = window.confirm(`Delete post "${selectedPost.title}" ?`)
    if (!confirmed) {
      return
    }

    setLoading((current) => ({ ...current, delete: true }))

    try {
      const deletingPost = selectedPost
      await request(`/posts/${deletingPost.id}`, {
        method: 'DELETE',
        headers: authHeaders,
      })

      trackAction('post-deleted', {
        postId: deletingPost.id,
        title: deletingPost.title,
      })
      showFeedback('success', `Deleted post: ${deletingPost.title}`)

      setSelectedPost(null)
      setSelectedPostId(null)
      setPosts((current) => current.filter((post) => post.id !== deletingPost.id))
      await fetchPosts()
    } catch (error) {
      trackAction('post-delete-failed', {
        postId: selectedPost.id,
        error: error.message,
      })
      showFeedback('error', error.message)
    } finally {
      setLoading((current) => ({ ...current, delete: false }))
    }
  }

  function logout() {
    trackAction('logout', {
      userEmail: me?.email || 'unknown',
    })
    localStorage.removeItem(TOKEN_KEY)
    setToken('')
    setMe(null)
    showFeedback('success', 'Logged out')
  }

  useEffect(() => {
    void fetchPosts()
    refreshTelemetryInfo()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    if (!token) {
      setMe(null)
      return
    }

    void fetchMe(token)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token])

  useEffect(() => {
    if (!selectedPostId) {
      setSelectedPost(null)
      return
    }

    void fetchPostDetail(selectedPostId)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedPostId])

  useEffect(() => {
    if (!me) {
      return
    }

    setTelemetryUser(me)
    refreshTelemetryInfo()
  }, [me])

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100">
      <div className="mx-auto flex min-h-screen max-w-7xl flex-col px-4 py-6 sm:px-6 lg:px-8">
        <header className="mb-6 overflow-hidden rounded-3xl border border-white/10 bg-gradient-to-br from-cyan-500 via-sky-700 to-slate-900 shadow-2xl shadow-cyan-900/30">
          <div className="grid gap-6 px-6 py-8 lg:grid-cols-[1.5fr_0.9fr] lg:px-10">
            <div className="space-y-4">
              <span className="inline-flex rounded-full border border-white/20 bg-white/10 px-3 py-1 text-xs font-semibold uppercase tracking-[0.28em] text-cyan-100">
                Blog Workspace
              </span>
              <div className="space-y-3">
                <h1 className="max-w-3xl text-4xl font-black tracking-tight text-white sm:text-5xl">
                  Login, browse posts, create, and now delete posts too
                </h1>
                <p className="max-w-2xl text-sm leading-7 text-cyan-50/85 sm:text-base">
                  Frontend calls the API directly at <span className="font-semibold text-white">localhost:8080</span>
                  {' '}and sends browser telemetry to ClickStack / HyperDX.
                </p>
              </div>
              <div className="flex flex-wrap gap-3 text-sm text-cyan-50/90">
                <div className="rounded-2xl border border-white/15 bg-white/10 px-4 py-3">
                  API Base: {API_BASE_URL}
                </div>
                <div className="rounded-2xl border border-white/15 bg-white/10 px-4 py-3">
                  Mock Login: user0001@example.com / password123
                </div>
                <div className="rounded-2xl border border-white/15 bg-white/10 px-4 py-3">
                  Telemetry: {telemetryInfo.initialized ? 'initialized' : 'starting'}
                </div>
              </div>
            </div>

            <div className="rounded-3xl border border-white/15 bg-slate-950/45 p-5 backdrop-blur">
              <div className="mb-4 flex items-center justify-between">
                <div>
                  <p className="text-xs font-semibold uppercase tracking-[0.3em] text-cyan-200">Session</p>
                  <h2 className="mt-1 text-2xl font-bold text-white">Login Panel</h2>
                </div>
                {me ? (
                  <span className="rounded-full bg-emerald-400/15 px-3 py-1 text-xs font-semibold text-emerald-200">
                    Active
                  </span>
                ) : (
                  <span className="rounded-full bg-amber-400/15 px-3 py-1 text-xs font-semibold text-amber-100">
                    Guest
                  </span>
                )}
              </div>

              {!me ? (
                <form className="space-y-4" onSubmit={handleLogin}>
                  <label className="block">
                    <span className="mb-2 block text-sm font-medium text-slate-200">Email or Username</span>
                    <input
                      className="w-full rounded-2xl border border-white/10 bg-slate-900/80 px-4 py-3 text-sm text-white outline-none transition focus:border-cyan-400"
                      value={loginForm.identity}
                      onChange={(event) =>
                        setLoginForm((current) => ({ ...current, identity: event.target.value }))
                      }
                    />
                  </label>

                  <label className="block">
                    <span className="mb-2 block text-sm font-medium text-slate-200">Password</span>
                    <input
                      type="password"
                      className="w-full rounded-2xl border border-white/10 bg-slate-900/80 px-4 py-3 text-sm text-white outline-none transition focus:border-cyan-400"
                      value={loginForm.password}
                      onChange={(event) =>
                        setLoginForm((current) => ({ ...current, password: event.target.value }))
                      }
                    />
                  </label>

                  <button
                    type="submit"
                    disabled={loading.login}
                    className="w-full rounded-2xl bg-cyan-400 px-4 py-3 text-sm font-bold text-slate-950 transition hover:bg-cyan-300 disabled:cursor-not-allowed disabled:opacity-60"
                  >
                    {loading.login ? 'Logging in...' : 'Login'}
                  </button>
                </form>
              ) : (
                <div className="space-y-4">
                  <div className="rounded-2xl border border-white/10 bg-slate-950/60 p-4">
                    <p className="text-lg font-semibold text-white">{me.full_name}</p>
                    <p className="mt-1 text-sm text-slate-300">{me.email}</p>
                    <p className="mt-3 inline-flex rounded-full bg-cyan-400/10 px-3 py-1 text-xs font-semibold uppercase tracking-[0.25em] text-cyan-200">
                      {me.role}
                    </p>
                  </div>

                  <button
                    type="button"
                    onClick={logout}
                    className="w-full rounded-2xl border border-white/15 px-4 py-3 text-sm font-semibold text-white transition hover:bg-white/10"
                  >
                    Logout
                  </button>
                </div>
              )}

              <div className="mt-4 text-xs text-slate-300">
                {loading.me ? 'Checking session...' : 'Token is stored in localStorage'}
              </div>
            </div>
          </div>
        </header>

        {feedback.message ? (
          <div
            className={`mb-6 rounded-2xl border px-4 py-3 text-sm ${
              feedback.type === 'error'
                ? 'border-rose-400/30 bg-rose-400/10 text-rose-100'
                : 'border-emerald-400/30 bg-emerald-400/10 text-emerald-100'
            }`}
          >
            {feedback.message}
          </div>
        ) : null}

        <main className="grid flex-1 gap-6 lg:grid-cols-[0.95fr_1.15fr_0.95fr]">
          <section className="rounded-3xl border border-white/10 bg-slate-900/70 p-5 shadow-xl shadow-black/20">
            <div className="mb-4 flex items-center justify-between">
              <div>
                <p className="text-xs font-semibold uppercase tracking-[0.28em] text-cyan-300">Latest Posts</p>
                <h2 className="mt-1 text-2xl font-bold text-white">Blog List</h2>
              </div>
              <button
                type="button"
                onClick={() => void fetchPosts()}
                className="rounded-xl border border-white/10 px-3 py-2 text-xs font-semibold text-slate-200 transition hover:bg-white/10"
              >
                Refresh
              </button>
            </div>

            <div className="space-y-3">
              {loading.posts ? (
                <div className="rounded-2xl border border-dashed border-white/10 px-4 py-6 text-sm text-slate-300">
                  Loading posts...
                </div>
              ) : null}

              {!loading.posts && posts.length === 0 ? (
                <div className="rounded-2xl border border-dashed border-white/10 px-4 py-6 text-sm text-slate-300">
                  No posts yet
                </div>
              ) : null}

              {posts.map((post) => (
                <button
                  key={post.id}
                  type="button"
                  onClick={() => setSelectedPostId(post.id)}
                  className={`w-full rounded-2xl border px-4 py-4 text-left transition ${
                    selectedPostId === post.id
                      ? 'border-cyan-400/60 bg-cyan-400/10'
                      : 'border-white/10 bg-slate-950/40 hover:border-white/20 hover:bg-white/5'
                  }`}
                >
                  <div className="flex items-start justify-between gap-3">
                    <div>
                      <p className="text-base font-semibold text-white">{post.title}</p>
                      <p className="mt-1 text-xs uppercase tracking-[0.2em] text-slate-400">{post.status}</p>
                    </div>
                    <span className="rounded-full bg-white/5 px-2 py-1 text-[11px] text-slate-300">
                      #{post.id}
                    </span>
                  </div>
                  <p className="mt-3 max-h-[4.5rem] overflow-hidden text-sm leading-6 text-slate-300">
                    {post.excerpt}
                  </p>
                  <div className="mt-3 text-xs text-cyan-200">
                    {post.author.full_name} ({post.author.username})
                  </div>
                </button>
              ))}
            </div>
          </section>

          <section className="rounded-3xl border border-white/10 bg-slate-900/70 p-5 shadow-xl shadow-black/20">
            <div className="mb-4">
              <p className="text-xs font-semibold uppercase tracking-[0.28em] text-cyan-300">Viewer</p>
              <h2 className="mt-1 text-2xl font-bold text-white">Blog Detail</h2>
            </div>

            {loading.detail ? (
              <div className="rounded-2xl border border-dashed border-white/10 px-4 py-8 text-sm text-slate-300">
                Loading detail...
              </div>
            ) : null}

            {!loading.detail && selectedPost ? (
              <article className="space-y-5">
                <div className="rounded-3xl border border-white/10 bg-gradient-to-br from-slate-800 to-slate-950 p-6">
                  <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
                    <div className="flex flex-wrap items-center gap-3">
                      <span className="rounded-full bg-cyan-400/15 px-3 py-1 text-xs font-semibold uppercase tracking-[0.25em] text-cyan-200">
                        {selectedPost.status}
                      </span>
                      <span className="text-xs text-slate-400">slug: {selectedPost.slug}</span>
                    </div>
                    {canDeletePost ? (
                      <button
                        type="button"
                        onClick={() => void handleDeletePost()}
                        disabled={loading.delete}
                        className="rounded-2xl border border-rose-400/30 bg-rose-500/10 px-4 py-2 text-xs font-bold uppercase tracking-[0.18em] text-rose-100 transition hover:bg-rose-500/20 disabled:cursor-not-allowed disabled:opacity-60"
                      >
                        {loading.delete ? 'Deleting...' : 'Delete Post'}
                      </button>
                    ) : null}
                  </div>
                  <h3 className="text-3xl font-black leading-tight text-white">{selectedPost.title}</h3>
                  <p className="mt-4 text-base leading-7 text-slate-300">{selectedPost.excerpt}</p>
                </div>

                <div className="grid gap-4 rounded-3xl border border-white/10 bg-slate-950/50 p-5 sm:grid-cols-2">
                  <div>
                    <p className="text-xs uppercase tracking-[0.25em] text-slate-500">Author</p>
                    <p className="mt-2 text-lg font-semibold text-white">{selectedPost.author.full_name}</p>
                    <p className="text-sm text-slate-300">{selectedPost.author.email}</p>
                  </div>
                  <div>
                    <p className="text-xs uppercase tracking-[0.25em] text-slate-500">Published</p>
                    <p className="mt-2 text-lg font-semibold text-white">
                      {selectedPost.published_at ? new Date(selectedPost.published_at).toLocaleString() : 'Draft'}
                    </p>
                    <p className="text-sm text-slate-300">Role: {selectedPost.author.role}</p>
                  </div>
                </div>

                <div className="rounded-3xl border border-white/10 bg-slate-950/50 p-5">
                  <p className="mb-3 text-xs font-semibold uppercase tracking-[0.28em] text-cyan-300">Content</p>
                  <div className="whitespace-pre-wrap text-sm leading-7 text-slate-200">{selectedPost.content}</div>
                </div>
              </article>
            ) : null}

            {!loading.detail && !selectedPost ? (
              <div className="rounded-2xl border border-dashed border-white/10 px-4 py-8 text-sm text-slate-300">
                Select a post from the left side to view details
              </div>
            ) : null}
          </section>

          <section className="rounded-3xl border border-white/10 bg-slate-900/70 p-5 shadow-xl shadow-black/20">
            <div className="mb-4">
              <p className="text-xs font-semibold uppercase tracking-[0.28em] text-cyan-300">Creator</p>
              <h2 className="mt-1 text-2xl font-bold text-white">Create Blog</h2>
            </div>

            {me ? (
              <form className="space-y-4" onSubmit={handleCreatePost}>
                <label className="block">
                  <span className="mb-2 block text-sm font-medium text-slate-200">Title</span>
                  <input
                    className="w-full rounded-2xl border border-white/10 bg-slate-950/70 px-4 py-3 text-sm text-white outline-none transition focus:border-cyan-400"
                    value={postForm.title}
                    onChange={(event) => setPostForm((current) => ({ ...current, title: event.target.value }))}
                    placeholder="My first post"
                  />
                </label>

                <label className="block">
                  <span className="mb-2 block text-sm font-medium text-slate-200">Excerpt</span>
                  <textarea
                    rows="3"
                    className="w-full rounded-2xl border border-white/10 bg-slate-950/70 px-4 py-3 text-sm text-white outline-none transition focus:border-cyan-400"
                    value={postForm.excerpt}
                    onChange={(event) => setPostForm((current) => ({ ...current, excerpt: event.target.value }))}
                    placeholder="Short summary"
                  />
                </label>

                <label className="block">
                  <span className="mb-2 block text-sm font-medium text-slate-200">Content</span>
                  <textarea
                    rows="10"
                    className="w-full rounded-2xl border border-white/10 bg-slate-950/70 px-4 py-3 text-sm text-white outline-none transition focus:border-cyan-400"
                    value={postForm.content}
                    onChange={(event) => setPostForm((current) => ({ ...current, content: event.target.value }))}
                    placeholder="Write your blog post here"
                  />
                </label>

                <label className="block">
                  <span className="mb-2 block text-sm font-medium text-slate-200">Status</span>
                  <select
                    className="w-full rounded-2xl border border-white/10 bg-slate-950/70 px-4 py-3 text-sm text-white outline-none transition focus:border-cyan-400"
                    value={postForm.status}
                    onChange={(event) => setPostForm((current) => ({ ...current, status: event.target.value }))}
                  >
                    <option value="published">published</option>
                    <option value="draft">draft</option>
                  </select>
                </label>

                <button
                  type="submit"
                  disabled={loading.create}
                  className="w-full rounded-2xl bg-white px-4 py-3 text-sm font-bold text-slate-950 transition hover:bg-slate-200 disabled:cursor-not-allowed disabled:opacity-60"
                >
                  {loading.create ? 'Creating post...' : 'Create Post'}
                </button>
              </form>
            ) : (
              <div className="rounded-2xl border border-dashed border-white/10 bg-slate-950/40 px-4 py-8 text-sm leading-7 text-slate-300">
                You need to login before creating a post
              </div>
            )}

            <div className="mt-6 rounded-2xl border border-white/10 bg-slate-950/40 p-4 text-sm text-slate-300">
              <p className="font-semibold text-white">Connection</p>
              <p className="mt-2 break-all text-cyan-200">{API_BASE_URL}</p>
              <p className="mt-3 text-xs leading-6 text-slate-400">
                If the backend is not running, start the API on port 8080 first.
              </p>
            </div>

            <div className="mt-4 rounded-2xl border border-amber-400/20 bg-amber-400/5 p-4 text-xs text-amber-50">
              <p className="font-semibold uppercase tracking-[0.25em] text-amber-200">Telemetry Debug</p>
              <p className="mt-3 break-all text-slate-200">Collector: {telemetryInfo.collectorUrl}</p>
              <p className="mt-2 break-all text-slate-200">Session ID: {telemetryInfo.sessionId || 'waiting...'}</p>
              <p className="mt-2 break-all text-slate-200">Session URL: {telemetryInfo.sessionUrl || 'waiting...'}</p>
              <p className="mt-2 text-slate-300">
                Open DevTools Console and look for lines starting with <span className="font-semibold text-white">[telemetry]</span>
              </p>
              <button
                type="button"
                onClick={() => {
                  const info = refreshTelemetryInfo()
                  console.info('[telemetry] manual debug snapshot', info)
                  trackAction('telemetry-debug-check', info)
                }}
                className="mt-3 rounded-xl border border-white/15 px-3 py-2 text-xs font-semibold text-white transition hover:bg-white/10"
              >
                Refresh Telemetry Debug
              </button>
            </div>
          </section>
        </main>
      </div>
    </div>
  )
}

export default App
