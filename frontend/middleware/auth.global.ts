// Every page needs a signed-in user except /sign-in.
export default defineNuxtRouteMiddleware(async (to) => {
  const me = useMe()
  if (!me.loaded) await me.load()
  if (to.path === '/sign-in') return me.me ? navigateTo('/log') : undefined
  if (!me.me) return navigateTo('/sign-in')
  if (to.path === '/') return navigateTo('/log')
})
