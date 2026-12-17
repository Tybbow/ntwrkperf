package main

import (
	"cmp"
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
	"monitoring/internal/probe"
	"monitoring/internal/telemetry"
)

// Scheduler garde une goroutine par monitor actif et la redémarre
// quand la configuration change en base (comparaison sur updated_at).
type Scheduler struct {
	store     *db.Store
	syncEvery time.Duration
	DNSEnv    string // DNS_SERVER du .env : repli quand rien n'est choisi dans Paramètres

	// Réglages d'alerte communs et temps habituel des URL (relus à chaque synchronisation, voir syncAlerts).
	alerts      atomic.Pointer[model.AlertGlobals]
	baselines   atomic.Pointer[baselineSet]
	guard       *netGuard       // garde-fou « panne de mon réseau » (voir network.go)
	proxyWarned atomic.Int64    // dernier avertissement « proxy » écrit (secondes Unix)
	certSeen    sync.Map        // URL -> dernière alerte de certificat enregistrée (évite d'écrire à chaque requête)
	tls         *tlsWatch       // empreintes des certificats inspectés : un autre certificat relance l'inspection (voir tls.go)
	tel         *collector      // autosurveillance (voir telemetry.go)
	root        context.Context // celui de Run : fini, c'est l'arrêt du checker (et pas une modification de l'URL)

	wg      sync.WaitGroup
	running map[model.ID]*job
}

type job struct {
	monitor model.Monitor
	cancel  context.CancelFunc
	done    chan struct{} // fermé quand sa boucle est finie (écritures comprises)
}

func NewScheduler(s *db.Store, syncEvery time.Duration) *Scheduler {
	return &Scheduler{store: s, syncEvery: syncEvery, guard: newNetGuard(), tls: newTLSWatch(), tel: tel, running: map[model.ID]*job{}}
}

// Run relit les URL toutes les syncEvery et fait tourner leurs mesures. L'entretien de la base (cumuls, purges) a sa propre
// boucle (MaintenanceLoop) : un cumul de plusieurs secondes ne retarde pas une pause ou une reprise.
func (s *Scheduler) Run(ctx context.Context) {
	s.root = ctx
	s.sync(ctx)

	syncT := time.NewTicker(s.syncEvery)
	defer syncT.Stop()

	for {
		select {
		case <-ctx.Done():
			for _, j := range s.running {
				j.cancel()
			}
			s.wg.Wait()
			return
		case <-syncT.C:
			s.sync(ctx)
		}
	}
}

// MaintenanceLoop : cumuls, purges, temps habituels et ménage, au démarrage puis chaque heure. Lancée depuis main, à côté de
// Run (le test du planificateur fait tourner Run seul).
func (s *Scheduler) MaintenanceLoop(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		start := time.Now()
		done := s.tel.pass("maintenance", time.Hour) // le détail (cumuls, purge…) est compté tâche par tâche dans purge
		s.purge(ctx)
		done()
		dblog().Debug("entretien de la base terminé", "durée", time.Since(start).Round(time.Millisecond))
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// syncProxy applique le proxy réglé dans l'administration. Sur une erreur de lecture, le dernier réglage valide reste en
// vigueur : un proxy obligatoire n'est pas abandonné parce que la base a eu un hoquet.
func (s *Scheduler) syncProxy(ctx context.Context) {
	if err := s.store.SyncProxy(ctx); err != nil {
		slog.Error("réglages du proxy illisibles : les derniers réglages valides restent appliqués", "err", err)
	}
}

// syncDNS applique le serveur DNS choisi dans Paramètres (sinon celui du .env) ; relu à chaque synchronisation, donc
// un changement prend effet en moins de dix secondes, sans redémarrer.
func (s *Scheduler) syncDNS(ctx context.Context) {
	stored, err := s.store.DNSSetting(ctx)
	if err != nil {
		slog.Error("lecture du serveur DNS enregistré", "err", err)
		return
	}
	addr, err := probe.DNSServerFor(probe.EffectiveDNS(stored, s.DNSEnv))
	if err != nil {
		slog.Error("serveur DNS enregistré invalide", "err", err)
		return
	}
	if addr != probe.DNSAddr() {
		slog.Info("serveur DNS modifié", "dns", cmp.Or(addr, "système"))
		probe.SetDNSServer(addr)
	}
}

func (s *Scheduler) sync(ctx context.Context) {
	s.syncDNS(ctx)
	s.syncProxy(ctx)
	s.syncAlerts(ctx)
	s.evalGroups(ctx)
	monitors, err := s.store.ListEnabledMonitors(ctx)
	if err != nil {
		s.tel.synced(false, 0, 0)
		slog.Error("lecture des monitors", "err", err)
		return
	}
	defer func() {
		var fastest time.Duration
		for _, j := range s.running {
			if iv := j.monitor.Interval(); fastest == 0 || iv < fastest {
				fastest = iv
			}
		}
		s.tel.synced(true, len(s.running), fastest)
	}()
	seen := map[model.ID]bool{}
	for _, m := range monitors {
		seen[m.ID] = true
		if j, ok := s.running[m.ID]; ok {
			if j.monitor.UpdatedAt.Equal(m.UpdatedAt) {
				continue
			}
			slog.Info("monitor modifié, redémarrage", "id", m.ID, "name", m.Name)
			j.cancel()
		} else {
			slog.Info("monitor démarré", "id", m.ID, "name", m.Name, "interval", m.Interval())
		}
		s.start(ctx, m)
	}
	for id, j := range s.running {
		if !seen[id] {
			slog.Info("monitor arrêté", "id", id, "name", j.monitor.Name)
			j.cancel()
			delete(s.running, id)
			s.certSeen.Delete(id) // la table cert_alerts garde la trace : rien ne se répète à la reprise
			// Plus de checks : l'incident ouvert ne pourrait jamais se fermer (URL en pause).
			if inc, err := s.store.OpenIncident(ctx, id); err == nil && inc != nil {
				_ = s.store.ResolveIncident(ctx, inc.ID, time.Now())
			}
		}
	}
}

// baselineSet : le temps habituel de chaque URL.
type baselineSet map[model.ID]model.Baseline

func (b *baselineSet) get(id model.ID) (model.Baseline, bool) {
	if b == nil {
		return model.Baseline{}, false
	}
	v, ok := (*b)[id]
	return v, ok
}

// globals : les réglages d'alerte communs en vigueur.
func (s *Scheduler) globals() model.AlertGlobals {
	if g := s.alerts.Load(); g != nil {
		return *g
	}
	return model.DefaultAlertGlobals()
}

// syncAlerts relit les réglages d'alerte communs et le temps habituel des URL : un changement fait dans
// l'administration s'applique en moins de dix secondes.
func (s *Scheduler) syncAlerts(ctx context.Context) {
	g, err := s.store.AlertGlobals(ctx)
	if err != nil {
		slog.Error("lecture des réglages d'alerte", "err", err)
	} else {
		s.alerts.Store(&g)
		s.guard.configure(g.NetworkGuard, g.NetworkTargets)
	}
	b, err := s.store.Baselines(ctx)
	if err != nil {
		slog.Error("lecture du temps habituel des URL", "err", err)
		return
	}
	set := baselineSet(b)
	s.baselines.Store(&set)
}

// certAlert note l'alerte de certificat quand la fin du certificat passe sous un seuil (orange ou rouge) : une par
// certificat et par niveau, le mail ou le canal la retrouve dans la base.
func (s *Scheduler) certAlert(ctx context.Context, m model.Monitor, c model.Check) {
	g := s.globals()
	if c.TLSExpiry == nil || !m.AlertEnabled || !g.CertAlerts {
		return
	}
	days := time.Until(*c.TLSExpiry).Hours() / 24
	level := ""
	switch {
	case days <= float64(g.CertCritDays):
		level = "crit"
	case days <= float64(g.CertWarnDays):
		level = "warn"
	default:
		return
	}
	key := c.TLSExpiry.UTC().Format(time.RFC3339) + level
	if v, ok := s.certSeen.Load(m.ID); ok && v == key {
		return
	}
	if err := s.store.AddCertAlert(ctx, m.ID, *c.TLSExpiry, level); err != nil {
		slog.Error("alerte de certificat", "monitor", m.Name, "err", err)
		return
	}
	s.certSeen.Store(m.ID, key)
	slog.Warn("certificat bientôt expiré", "monitor", m.Name, "jours", int(days), "niveau", level)
}

func (s *Scheduler) start(parent context.Context, m model.Monitor) {
	// L'identifiant est lu une fois, au démarrage du job : le modifier relance les URL concernées (updated_at).
	rctx, rcancel := context.WithTimeout(parent, 5*time.Second)
	s.store.ResolveAuth(rctx, &m)
	rcancel()
	if m.AuthErr != "" {
		slog.Error("identifiant illisible", "monitor", m.Name, "err", m.AuthErr)
	}
	// L'ancien job de l'URL (modifiée) finit d'abord : une mesure faite avec l'ancienne configuration, déjà en cours
	// d'écriture, ne se mêle pas aux premières mesures de la nouvelle (incidents compris).
	var previous <-chan struct{}
	if old, ok := s.running[m.ID]; ok {
		previous = old.done
	}
	ctx, cancel := context.WithCancel(parent)
	j := &job{monitor: m, cancel: cancel, done: make(chan struct{})}
	s.running[m.ID] = j
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer close(j.done)
		if previous != nil {
			select {
			case <-previous:
			case <-ctx.Done():
				return
			}
		}
		s.loop(ctx, m)
	}()
}

func (s *Scheduler) loop(ctx context.Context, m model.Monitor) {
	// Décalage initial pseudo-aléatoire pour étaler les checks dans le temps.
	jitter := time.Duration(m.ID%10) * 200 * time.Millisecond
	select {
	case <-time.After(jitter):
	case <-ctx.Done():
		return
	}

	// Les créneaux suivent le Ticker (un toutes les m.Interval() à partir d'ici) : l'autosurveillance s'y rattache sans rien
	// changer au planning (voir telemetry.Slots).
	slots := telemetry.NewSlots(time.Now(), m.Interval())
	t := time.NewTicker(m.Interval())
	defer t.Stop()
	for {
		late, missed := slots.Begin(time.Now())
		s.tel.begin(late, missed)
		s.check(ctx, m)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// warnProxy écrit un avertissement quand une mesure échoue à cause du proxy (injoignable, identifiants refusés), au plus une fois
// toutes les 5 minutes : une panne du proxy touche chaque mesure et noierait les journaux.
func (s *Scheduler) warnProxy(m model.Monitor, c model.Check) {
	if c.Success || !strings.Contains(c.Error, "proxy") {
		return
	}
	now := time.Now().Unix()
	if last := s.proxyWarned.Load(); now-last < 300 || !s.proxyWarned.CompareAndSwap(last, now) {
		return
	}
	slog.Warn("proxy : une mesure a échoué à cause du proxy", "monitor", m.Name, "err", c.Error)
}

// check fait une mesure et range son résultat. Chaque sortie dit à l'autosurveillance ce qu'il est advenu du créneau
// (voir telemetry.SlotCounts) : rien n'est compté deux fois, rien ne se perd sans être compté.
func (s *Scheduler) check(ctx context.Context, m model.Monitor) {
	probeStart := time.Now()
	c, page := probe.RunTrace(ctx, m)
	took := time.Since(probeStart)
	if ctx.Err() != nil { // arrêt en cours : résultat non fiable
		if s.root != nil && s.root.Err() != nil {
			s.tel.end(outCancelledShutdown, nil, took, 0)
		} else {
			s.tel.end(outCancelledReconfig, nil, took, 0)
		}
		return
	}
	// Une mesure en échec alors que le checker n'atteint plus Internet n'est pas une panne du site : on l'ignore.
	if !c.Success && s.guard.Down(ctx) {
		s.tel.end(outIgnoredNetwork, nil, took, 0)
		slog.Warn("réseau du checker interrompu : mesure ignorée", "monitor", m.Name, "err", c.Error)
		return
	}
	// Contexte dédié : l'écriture ne doit pas être annulée par un changement de config.
	wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	writeStart := time.Now()
	if err := s.store.InsertCheck(wctx, &c); err != nil {
		s.tel.end(outWriteFailed, nil, took, time.Since(writeStart))
		dblog().Error("écriture du check", "monitor", m.Name, "err", err)
		return
	}
	s.tel.end(outPersisted, &c, took, time.Since(writeStart))
	s.keepPage(wctx, m, c, page)
	s.warnProxy(m, c)
	s.certAlert(wctx, m, c)
	s.tls.seen(m, c.CertSHA256)
	slog.Debug("check", "monitor", m.Name, "ok", c.Success, "status", c.StatusCode,
		"total_ms", round(c.TotalMs), "dl_ms", round(c.DownloadMs), "err", c.Error)
	s.trackIncident(wctx, m, c)
}

// keepPage range la page reçue : toujours pour une requête en échec (on veut voir ce que le serveur a répondu), et pour
// une page de maintenance (on veut la voir après coup), et pour une requête réussie seulement si l'URL le demande (trace_all). Pas de page (aucune réponse) :
// rien à ranger, l'erreur de la mesure dit déjà ce qui s'est passé.
func (s *Scheduler) keepPage(ctx context.Context, m model.Monitor, c model.Check, page probe.Trace) {
	if page.Status == 0 || (c.Success && !c.Maintenance && !m.TraceAll) {
		return
	}
	data, raw, err := probe.EncodeTrace(page)
	if err == nil {
		err = s.store.InsertTrace(ctx, c, raw, page.Truncated, data)
	}
	if err != nil {
		slog.Error("écriture de la page", "monitor", m.Name, "err", err)
	}
}

func (s *Scheduler) purge(ctx context.Context) {
	// Les partitions des prochains jours : une mesure n'attend pas la création de la sienne.
	done := s.tel.task("partitions", time.Hour)
	err := s.store.EnsurePartitions(ctx, 2)
	done(err)
	if err != nil {
		dblog().Error("création des partitions de mesures", "err", err)
	}
	if ret, err := s.store.Retention(ctx); err != nil {
		dblog().Error("conservation des mesures (rien n'est cumulé ni purgé)", "err", err)
	} else {
		s.purgeChecks(ctx, ret)
	}
	// Chaque heure aussi : le temps habituel des URL qui alertent sur les lenteurs, et le ménage des alertes de certificat.
	done = s.tel.task("baselines", time.Hour)
	err = s.store.RefreshBaselines(ctx)
	done(err)
	if err != nil {
		slog.Error("calcul du temps habituel des URL", "err", err)
	}
	if err := s.store.PurgeCertAlerts(ctx); err != nil {
		slog.Error("purge des alertes de certificat", "err", err)
	}
	if err := s.store.PurgeTLS(ctx); err != nil {
		slog.Error("purge des inspections TLS", "err", err)
	}
	if err := s.store.PurgeTickets(ctx); err != nil {
		slog.Error("purge des tickets", "err", err)
	}
	hours, err := s.store.TraceKeepHours(ctx)
	if err != nil {
		slog.Error("durée des pages gardées", "err", err)
		return
	}
	if n, err := s.store.PurgeTraces(ctx, time.Duration(hours)*time.Hour); err != nil {
		slog.Error("purge des pages", "err", err)
	} else if n > 0 {
		dblog().Info("purge des pages gardées", "supprimées", n)
	}
}

// purgeChecks cumule puis purge les mesures brutes, puis les cumuls trop vieux.
func (s *Scheduler) purgeChecks(ctx context.Context, ret model.Retention) {
	// Les cumuls d'abord : une mesure brute ne se purge qu'une fois cumulée.
	done := s.tel.task("rollup", time.Hour)
	err := s.store.RollupChecks(ctx, ret)
	done(err)
	if err != nil {
		dblog().Error("cumul des mesures (rien n'est purgé)", "err", err)
		return
	}
	done = s.tel.task("purge", time.Hour)
	n, err := s.store.PurgeChecks(ctx, time.Duration(ret.RawDays)*24*time.Hour)
	done(err)
	if err != nil {
		dblog().Error("purge", "err", err)
		return
	}
	if n > 0 {
		dblog().Info("purge des anciens checks", "supprimés", n)
	}
	if n, err := s.store.PurgeRollups(ctx, ret); err != nil {
		dblog().Error("purge des cumuls", "err", err)
	} else if n > 0 {
		dblog().Info("purge des anciens cumuls", "supprimés", n)
	}
}

// dblog : les lignes de la base de données (cumuls, purges, partitions), dans leur propre fichier en mode « un fichier par service ».
func dblog() *slog.Logger { return slog.With("service", "bdd") } // relu à chaque appel : le logger par défaut est installé au démarrage

func round(f float64) float64 { return float64(int(f*100)) / 100 }
