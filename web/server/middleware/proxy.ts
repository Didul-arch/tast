// Forwards /api and /auth to the Go API, so the browser sees one origin (cookies just work, no CORS),
// and /mcp, where AI assistants connect with a personal access token.
// X-Forwarded-For carries the real client IP for the API's per-IP rate limit (TRUST_PROXY=true there).
export default defineEventHandler((event) => {
  const path = event.path
  if (!path.startsWith('/api/') && !path.startsWith('/auth/') && path !== '/mcp') return
  const { apiOrigin } = useRuntimeConfig(event)
  return proxyRequest(event, apiOrigin + path, {
    headers: { 'x-forwarded-for': getRequestIP(event) ?? '' },
    fetchOptions: { redirect: 'manual' }, // pass the API's 302s (Google sign-in) to the browser instead of following them
  })
})
