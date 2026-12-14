import type { Theme, User } from '~/utils/types'

/** The signed-in user. load() is called once by the auth middleware. */
export function useSession() {
  const me = useState<User | null>('me', () => null)
  const loaded = useState('me-loaded', () => false)

  async function load() {
    try {
      me.value = await api<User>('/api/me')
    } catch {
      me.value = null
    }
    loaded.value = true
    applyTheme(me.value?.theme ?? 'system')
  }

  async function setTheme(theme: Theme) {
    applyTheme(theme)
    me.value = await api<User>('/api/me', { method: 'PATCH', body: { theme } })
  }

  async function logout() {
    await api('/api/auth/logout', { method: 'POST' })
    me.value = null
    await navigateTo('/signin')
  }

  return { me, loaded, load, setTheme, logout }
}

let media: MediaQueryList | null = null

/** System follows prefers-color-scheme live; Light and Dark pin it. */
export function applyTheme(theme: Theme) {
  if (import.meta.server) return
  media ??= window.matchMedia('(prefers-color-scheme: dark)')
  const set = () => {
    const dark = theme === 'dark' || (theme === 'system' && media!.matches)
    document.documentElement.dataset.theme = dark ? 'dark' : 'light'
    document.querySelector('meta[name="theme-color"]')?.setAttribute('content', dark ? '#0e0e10' : '#f7f7f7')
  }
  media.onchange = theme === 'system' ? set : null
  set()
}
