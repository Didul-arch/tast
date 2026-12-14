// Single-page app: every screen is behind sign-in, so there is nothing to server-render.
// The Nitro server serves the app and forwards /api and /auth to the Go API (see server/middleware/proxy.ts).
export default defineNuxtConfig({
  compatibilityDate: '2026-12-01',
  ssr: false,
  devtools: { enabled: false },
  css: ['@fontsource-variable/inter', '~/assets/css/main.css'],
  runtimeConfig: {
    apiOrigin: 'http://localhost:8081', // override with NUXT_API_ORIGIN
    public: {
      appEnv: 'dev', // NUXT_PUBLIC_APP_ENV; the email sign-in field shows only in dev, like the API route behind it
    },
  },
  app: {
    head: {
      title: 'Tracker',
      htmlAttrs: { lang: 'en' },
      meta: [
        { name: 'viewport', content: 'width=device-width, initial-scale=1, viewport-fit=cover' },
        { name: 'theme-color', content: '#f7f7f7' },
      ],
      link: [{ rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' }],
    },
  },
})
