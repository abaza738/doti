// Static SPA: all data comes from the Go API. No Nuxt server routes.
export default defineNuxtConfig({
  ssr: false,
  compatibilityDate: '2026-12-01',
  devtools: { enabled: false },
  modules: ['@nuxtjs/tailwindcss', '@nuxt/eslint'],
  css: [
    '@fontsource/funnel-sans/400.css',
    '@fontsource/funnel-sans/500.css',
    '@fontsource/funnel-sans/600.css',
    '@fontsource/funnel-display/400.css',
    '@fontsource/funnel-display/500.css',
    '@fontsource/funnel-display/600.css',
    '~/assets/css/main.css',
  ],
  imports: { dirs: ['stores'] },
  typescript: { strict: true },
  runtimeConfig: {
    public: {
      // NUXT_PUBLIC_API_BASE at build time, e.g. https://api.example.com
      apiBase: 'http://localhost:8080',
    },
  },
  app: {
    head: {
      title: 'doti',
      htmlAttrs: { lang: 'en' },
      meta: [
        { name: 'viewport', content: 'width=device-width, initial-scale=1, viewport-fit=cover' },
        { name: 'description', content: 'A personal work tracker for your tasks, your time and what you got done.' },
        { name: 'color-scheme', content: 'light dark' },
      ],
      link: [{ rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' }],
      // Sets the theme before first paint so dark mode does not flash light.
      // Its hash goes into the CSP by scripts/csp.mjs.
      script: [{
        innerHTML: `try{var t=localStorage.getItem('doti-theme')||'system';if(t==='dark'||(t==='system'&&matchMedia('(prefers-color-scheme: dark)').matches))document.documentElement.classList.add('dark')}catch(e){}`,
        tagPriority: 'critical',
      }],
    },
  },
  tailwindcss: { cssPath: false, viewer: false },
  eslint: { config: { stylistic: false } },
})
