// Le compte connecté, ou null.
export default defineEventHandler(async (event) => {
  setResponseHeader(event, 'Cache-Control', 'no-store')
  const s = await currentUser(event)
  return { user: s?.user ?? null }
})
