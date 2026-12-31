package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
	"monitoring/internal/proxy"
)

// Proxy de sortie (Paramètres > Surveillance > Proxy). Les réglages sont dans app_settings (clé « proxy », mot de passe chiffré
// avec SECRETS_KEY, jamais renvoyé). Le checker et l'API les relisent toutes les 10 s.

// proxyMode : ce que montrent les mesures faites par le proxy (db.ProxyDetailed, ProxyOne ou ProxyNone). Lu au plus toutes
// les 5 s : chaque réponse de mesures le consulte.
var proxyMode struct {
	mu   sync.Mutex
	at   time.Time
	mode string
}

func (s *Server) proxyDisplay(ctx context.Context) string {
	proxyMode.mu.Lock()
	defer proxyMode.mu.Unlock()
	if proxyMode.mode == "" || time.Since(proxyMode.at) > 5*time.Second {
		proxyMode.mode, proxyMode.at = s.store.ProxyDisplay(ctx), time.Now()
	}
	return proxyMode.mode
}

// forgetProxyMode : le réglage vient de changer, la prochaine réponse le relit.
func forgetProxyMode() {
	proxyMode.mu.Lock()
	proxyMode.mode = ""
	proxyMode.mu.Unlock()
}

// shapeCheck met les temps d'une mesure faite par le proxy selon l'affichage choisi : tels que mesurés (detailed : la
// connexion au proxy et sa réponse), réunis dans « Proxy » (proxy), ou réunis dans « Connexion » (none). Ce qui est stocké ne
// change jamais : on peut changer d'avis après coup.
func shapeCheck(c *model.Check, mode string) {
	if !c.ViaProxy {
		return
	}
	into := model.PhaseProxy
	switch mode {
	case db.ProxyOne:
		c.ProxyMs, c.ConnectMs = c.ProxyMs+c.ConnectMs, 0
	case db.ProxyNone:
		c.ConnectMs, c.ProxyMs = c.ConnectMs+c.ProxyMs, 0
		into = model.PhaseConnect
	default:
		return
	}
	c.MergeProxy(into) // l'état des phases suit leurs durées
}

func shapeChecks(cs []model.Check, mode string) {
	for i := range cs {
		shapeCheck(&cs[i], mode)
	}
}

// shapeAvgs : la même mise en forme pour les moyennes d'une tranche ou d'une période. px : la part de la connexion due aux
// requêtes passées par un proxy ; seule celle-là rejoint la phase Proxy, la connexion des requêtes directes reste où elle est
// (une période peut mêler les deux). px inconnu (cumuls anciens) : ancienne règle, toute la connexion bouge si la tranche a
// un temps de proxy. Le total ne change jamais.
func shapeAvgs(connect, prox **float64, px *float64, mode string) {
	c, p := 0.0, 0.0
	if *connect != nil {
		c = **connect
	}
	if *prox != nil {
		p = **prox
	}
	var moved float64
	switch {
	case px != nil:
		moved = min(*px, c)
	case p > 0:
		moved = c
	}
	if moved <= 0 && p <= 0 {
		return // aucune mesure faite par le proxy
	}
	switch mode {
	case db.ProxyOne:
		v, rest := p+moved, c-moved
		*prox, *connect = &v, &rest
		if px != nil && rest < 1e-9 { // toutes passées par le proxy : aucune connexion directe, et non une connexion de 0 ms
			*connect = nil
		}
	case db.ProxyNone:
		v := c + p
		*connect, *prox = &v, nil
	}
}

// shapeStats : la même mise en forme pour les statistiques d'une période. La moyenne d'une phase y porte sur les seules mesures où elle a
// eu lieu : ce sont les durées cumulées et le nombre de mesures qui changent de phase, jamais les moyennes.
func shapeStats(st *model.Stats, mode string) {
	if mode != db.ProxyOne && mode != db.ProxyNone {
		return
	}
	read := func(p model.Phase, avg *float64) (float64, int) {
		if avg == nil {
			return 0, 0
		}
		n := st.PhaseCount(p, avg)
		return *avg * float64(n), n
	}
	connect, nConnect := read(model.PhaseConnect, st.AvgConnectMs)
	prox, nProxy := read(model.PhaseProxy, st.AvgProxyMs)
	moved, nMoved := 0.0, 0 // les connexions au proxy lui-même
	switch {
	case st.PxConnect != nil:
		moved, nMoved = min(*st.PxConnect*float64(st.LatencyChecks), connect), min(st.PxChecks, nConnect)
	case nProxy > 0: // part inconnue (cumuls anciens) : toute la connexion, comme shapeAvgs
		moved, nMoved = connect, nConnect
	}
	if nMoved == 0 && nProxy == 0 {
		return // aucune mesure faite par le proxy
	}
	if mode == db.ProxyOne {
		old := min(st.UnscopedChecks, nProxy) // elles comptent dans chaque phase (voir model.Stats.PxChecks)
		connect, nConnect, prox, nProxy = connect-moved, nConnect-nMoved, prox+moved, old+max(nProxy-old, nMoved)
	} else { // la réponse du proxy suit toujours une connexion : le nombre de connexions ne change pas
		connect, nConnect, prox, nProxy = connect+prox, max(nConnect, nProxy), 0, 0
	}
	write := func(p model.Phase, avg **float64, ms float64, n int) {
		delete(st.PhaseChecks, p.String())
		if *avg = nil; n > 0 {
			v := ms / float64(n)
			*avg = &v
			if n < st.LatencyChecks {
				if st.PhaseChecks == nil {
					st.PhaseChecks = map[string]int{}
				}
				st.PhaseChecks[p.String()] = n
			}
		}
	}
	write(model.PhaseConnect, &st.AvgConnectMs, connect, nConnect)
	write(model.PhaseProxy, &st.AvgProxyMs, prox, nProxy)
}

func shapeBucket(b *model.Bucket, mode string) {
	shapeAvgs(&b.AvgConnect, &b.AvgProxyMs, b.PxConnect, mode)
	if m := b.Maint; m != nil {
		shapeAvgs(&m.AvgConnect, &m.AvgProxyMs, m.PxConnect, mode)
	}
}

func shapeSeries(list []model.Series, mode string) {
	if mode == db.ProxyDetailed {
		return
	}
	for i := range list {
		for j := range list[i].Buckets {
			shapeBucket(&list[i].Buckets[j], mode)
		}
	}
}

// proxySettings : GET /api/settings/proxy. Le mot de passe n'est jamais renvoyé.
func (s *Server) proxySettings(w http.ResponseWriter, r *http.Request) {
	in, found, err := s.store.LoadProxy(r.Context())
	out := map[string]any{"secrets_key": s.store.Secrets != nil, "enabled": false, "display": db.ProxyOne}
	if err != nil {
		slog.Error("réglages du proxy", "event", "config.proxy_failed", "err", err)
		out["error"] = "Les réglages enregistrés sont illisibles (le mot de passe a été chiffré avec une autre SECRETS_KEY ?). Enregistrez-les de nouveau."
	}
	if found {
		out["enabled"], out["url"], out["user"], out["no_proxy"], out["display"] = in.Enabled, in.URL, in.User, in.NoProxy, in.Display
		out["password_set"] = in.Password != ""
	}
	out["active"] = proxy.Current() != nil // le proxy de l'administration s'applique en ce moment
	writeJSON(w, http.StatusOK, out)
}

// putProxy : PUT /api/settings/proxy. Un mot de passe laissé vide reste celui du même compte (voir db.KeepProxyPassword).
func (s *Server) putProxy(w http.ResponseWriter, r *http.Request) {
	in := db.ProxyInput{Display: db.ProxyOne}
	if !decodeBody(w, r, &in) {
		return
	}
	err := s.store.KeepProxyPassword(r.Context(), &in)
	if err == nil {
		err = s.store.SaveProxy(r.Context(), in)
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	if err := s.store.SyncProxy(r.Context()); err != nil {
		slog.Error("application du proxy", "event", "config.proxy_failed", "err", err)
	}
	forgetProxyMode()
	s.proxySettings(w, r)
}

// deleteProxy : DELETE /api/settings/proxy : retour aux variables d'environnement.
func (s *Server) deleteProxy(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ResetProxy(r.Context()); err != nil {
		dbErr(w, err)
		return
	}
	_ = s.store.SyncProxy(r.Context())
	forgetProxyMode()
	s.proxySettings(w, r)
}

// testProxy : POST /api/settings/proxy/test {config?}. Essaie le proxy du formulaire (ou celui qui est enregistré) : se
// connecte, demande un tunnel et lit la réponse. Répond {ok, connect_ms, proxy_ms, status, message}.
func (s *Server) testProxy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Config *db.ProxyInput `json:"config"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	cur, _, err := s.store.LoadProxy(r.Context())
	if err != nil {
		cur = db.ProxyInput{}
	}
	use := cur
	if in.Config != nil {
		use = *in.Config
		if err := s.store.KeepProxyPassword(r.Context(), &use); err != nil { // refusé avant toute connexion
			dbErr(w, err)
			return
		}
	}
	use.Enabled = true
	cfg, err := db.ProxyConfig(use)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := proxy.Check(r.Context(), *cfg)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": res.Status >= 200 && res.Status < 300, "status": res.Status, "connect_ms": res.ConnectMs, "proxy_ms": res.ProxyMs,
		"message": proxy.Explain(res.Status),
	})
}
