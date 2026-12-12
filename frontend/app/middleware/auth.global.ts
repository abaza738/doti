// Every page needs a signed-in user except /sign-in.
export default defineNuxtRouteMiddleware(async (to) => {
  const me = useMe()
  if (!me.loaded && !me.unreachable) await me.load()
  if (me.unreachable) return to.path === '/' ? navigateTo('/now') : undefined // app.vue waits for the server
  if (to.path === '/sign-in') return me.me ? navigateTo('/now') : undefined
  if (!me.me) return navigateTo('/sign-in')
  if (to.path === '/') return navigateTo('/now')
})
