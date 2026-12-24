// Branche les journaux du serveur web : démarrage, requêtes (niveaux débogage et trace), erreurs.
export default defineNitroPlugin((nitro) => {
  const c = useRuntimeConfig()
  if (!c.apiBase || !c.apiKey) return
  startWebLogs(String(c.apiBase), String(c.apiKey))
  webLog('info', 'serveur web démarré', { event: 'service.started' })

  // L'adresse secrète de l'administration n'est jamais écrite : /<secret>/parametres devient /<admin>/parametres.
  const secret = String(c.adminPath ?? '').trim().replace(/^\/+|\/+$/g, '')
  const route = (p: string | undefined) => webRoute(p, secret)
  nitro.hooks.hook('request', (event) => {
    const path = event.path ?? ''
    // Les images et les fichiers du site ne méritent pas une ligne chacun.
    if (/^\/(_nuxt|captures|fonts)\//.test(path)) return
    const id = crypto.randomUUID().replace(/-/g, '').slice(0, 16)
    event.context.requestId = id
    const begin = Date.now()
    const name = route(path)
    webLog('trace', 'requête reçue', { event: 'request.started', request_id: id, method: event.method, route: name })
    let done = false
    const finish = () => {
      if (done) return
      done = true
      const res = event.node.res
      webLog('debug', 'requête', {
        event: 'request.finished', request_id: id, method: event.method, route: name,
        http_status: res.statusCode, duration_ms: Date.now() - begin,
        outcome: res.writableFinished === false ? 'client_gone' : undefined,
      })
    }
    event.context.logDone = finish
    event.node.res.once?.('close', finish) // toute fin : réponse, erreur, navigateur parti
  })
  nitro.hooks.hook('afterResponse', (event) => { (event.context.logDone as (() => void) | undefined)?.() })
  nitro.hooks.hook('error', (error, ctx) => {
    const status = (error as { statusCode?: number }).statusCode ?? 500
    if (status < 500) return // un 404 ou une requête refusée n'est pas une erreur du serveur
    webLog('error', 'erreur du serveur web', {
      event: 'request.failed', request_id: ctx.event?.context.requestId as string | undefined,
      route: route(ctx.event?.path), http_status: status, error_type: (error as Error).name,
    })
  })
})
