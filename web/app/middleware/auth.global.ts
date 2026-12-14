// Every page needs a signed-in user unless it sets definePageMeta({ public: true }).
export default defineNuxtRouteMiddleware(async (to) => {
  const { me, loaded, load } = useSession()
  if (!loaded.value) await load()
  if (to.meta.public) return
  if (!me.value) return navigateTo({ path: '/signin', query: { next: to.fullPath } })
})
