package main

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/logging"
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
	windows     atomic.Pointer[plannedSet] // maintenances planifiées proches (voir maintenance.go)
	guard       *netGuard                  // garde-fou « panne de mon réseau » (voir network.go)
	proxyWarned atomic.Int64               // dernier avertissement « proxy » écrit (secondes Unix)
	certSeen    sync.Map                   // URL -> dernière alerte de certificat enregistrée (évite d'écrire à chaque requête)
	tls         *tlsWatch                  // empreintes des certificats inspectés : un autre certificat relance l'inspection (voir tls.go)
	tel         *collector                 // autosurveillance (voir telemetry.go)
	root        context.Context            // celui de Run : fini, c'est l'arrêt du checker (et pas une modification de l'URL)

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
		jctx := logging.WithOp(ctx, logging.NewOp("job_id", "task", "maintenance"))
		logging.Trace(jctx, logging.ServiceDB, "maintenance.started", "Entretien de la base lancé", "origin", "scheduled")
		s.purge(jctx)
		done()
		logging.Debug(jctx, logging.ServiceDB, "maintenance.finished", "entretien de la base terminé",
			"duration_ms", time.Since(start), "next_in_s", 3600)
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
		slog.Error("réglages du proxy illisibles : les derniers réglages valides restent appliqués", "event", "config.proxy_failed", "err", err)
	}
}

// syncDNS applique le serveur DNS choisi dans Paramètres (sinon celui du .env) ; relu à chaque synchronisation, donc
// un changement prend effet en moins de dix secondes, sans redémarrer.
func (s *Scheduler) syncDNS(ctx context.Context) {
	stored, err := s.store.DNSSetting(ctx)
	if err != nil {
		slog.Error("lecture du serveur DNS enregistré", "event", "config.dns_failed", "err", err)
		return
	}
	addr, err := probe.DNSServerFor(probe.EffectiveDNS(stored, s.DNSEnv))
	if err != nil {
		slog.Error("serveur DNS enregistré invalide", "event", "config.dns_invalid", "err", err)
		return
	}
	if addr != probe.DNSAddr() {
		slog.Info("serveur DNS modifié", "event", "config.dns_changed", "mode", dnsMode(addr))
		probe.SetDNSServer(addr)
	}
}

// dnsMode : « system » ou « custom » : l'adresse d'un serveur DNS n'est pas écrite.
func dnsMode(addr string) string {
	if addr == "" {
		return "system"
	}
	return "custom"
}

func (s *Scheduler) sync(ctx context.Context) {
	started := time.Now()
	defer func() {
		logging.Trace(ctx, "", "sync.completed", "Configuration relue", "monitors", len(s.running), "duration_ms", time.Since(started))
	}()
	s.syncDNS(ctx)
	s.syncProxy(ctx)
	s.syncAlerts(ctx)
	s.syncMaintenance(ctx) // avant les groupes et les mesures : une plage en cours au démarrage est connue d'emblée
	s.evalGroups(ctx)
	monitors, err := s.store.ListEnabledMonitors(ctx)
	if err != nil {
		s.tel.synced(false, 0, 0)
		slog.Error("lecture des monitors", "event", "sync.failed", "err", err)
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
			slog.Info("monitor modifié, redémarrage", "event", "monitor.restarted", "monitor_id", m.ID, "interval_s", m.IntervalSeconds)
			j.cancel()
		} else {
			slog.Info("monitor démarré", "event", "monitor.started", "monitor_id", m.ID, "interval_s", m.IntervalSeconds)
		}
		s.start(ctx, m)
	}
	for id, j := range s.running {
		if !seen[id] {
			slog.Info("monitor arrêté", "event", "monitor.stopped", "monitor_id", id)
			j.cancel()
			delete(s.running, id)
			s.certSeen.Delete(id) // la table cert_alerts garde la trace : rien ne se répète à la reprise
			// Plus de checks : l'incident ouvert ne pourrait jamais se fermer (URL en pause).
			if inc, err := s.store.OpenIncident(ctx, id); err == nil && inc != nil {
				if err := s.store.ResolveIncident(ctx, inc.ID, time.Now()); err != nil {
					slog.Error("fermeture de l'incident", "event", "incident.resolve_failed", "monitor_id", id, "incident_id", inc.ID, "err", err)
				} else {
					slog.Info("incident résolu : l'URL n'est plus surveillée", "event", "incident.resolved", "monitor_id", id,
						"incident_id", inc.ID, "reason", "monitor_stopped")
				}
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
		slog.Error("lecture des réglages d'alerte", "event", "config.alerts_failed", "err", err)
	} else {
		s.alerts.Store(&g)
		s.guard.configure(g.NetworkGuard, g.NetworkTargets)
	}
	b, err := s.store.Baselines(ctx)
	if err != nil {
		slog.Error("lecture du temps habituel des URL", "event", "config.baselines_failed", "err", err)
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
		logging.Error(ctx, "", "cert.alert_failed", "alerte de certificat", "monitor_id", m.ID, "err", err)
		return
	}
	s.certSeen.Store(m.ID, key)
	args := []any{"days", int(days), "kind", level}
	if logging.OpFrom(ctx) == nil {
		args = append(args, "monitor_id", m.ID)
	}
	logging.Warn(ctx, "", "cert.expiring", "certificat bientôt expiré", args...)
}

func (s *Scheduler) start(parent context.Context, m model.Monitor) {
	// L'identifiant est lu une fois, au démarrage du job : le modifier relance les URL concernées (updated_at).
	rctx, rcancel := context.WithTimeout(parent, 5*time.Second)
	s.store.ResolveAuth(rctx, &m)
	rcancel()
	if m.AuthErr != "" {
		slog.Error("identifiant illisible", "event", "config.credential_unreadable", "monitor_id", m.ID, "err", m.AuthErr)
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
		if s.suspended(ctx, m, time.Now(), missed) {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				continue
			}
		}
		s.tel.begin(late, missed)
		if missed > 0 { // aucune requête n'est partie pour ces créneaux : l'événement a son propre identifiant
			logging.NewOp("run_id", "monitor_id", m.ID).Log(ctx, time.Time{}, slog.LevelDebug, "", "check.missed",
				"Créneau manqué : aucune requête envoyée", "missed", missed, "interval_s", m.IntervalSeconds, "reason", "previous_run_too_long")
		}
		rctx := logging.WithOp(ctx, logging.NewOp("run_id", "monitor_id", m.ID))
		logging.Trace(rctx, "", "check.started", "Contrôle planifié démarré", "origin", "scheduled",
			"scheduled_at", time.Now().Add(-late), "interval_s", m.IntervalSeconds, "queue_ms", late)
		s.check(rctx, m)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// warnProxy écrit un avertissement quand une mesure échoue à cause du proxy (injoignable, identifiants refusés), au plus une fois
// toutes les 5 minutes : une panne du proxy touche chaque mesure et noierait les journaux.
func (s *Scheduler) warnProxy(ctx context.Context, m model.Monitor, c model.Check) {
	if c.Success || !strings.Contains(c.Error, "proxy") {
		return
	}
	now := time.Now().Unix()
	if last := s.proxyWarned.Load(); now-last < 300 || !s.proxyWarned.CompareAndSwap(last, now) {
		return
	}
	args := []any{"err", c.Error}
	if logging.OpFrom(ctx) == nil {
		args = append(args, "monitor_id", m.ID)
	}
	logging.Warn(ctx, "", "proxy.measure_failed", "proxy : une mesure a échoué à cause du proxy", args...)
}

// check fait une mesure et range son résultat. Chaque sortie dit à l'autosurveillance ce qu'il est advenu du créneau
// (voir telemetry.SlotCounts) : rien n'est compté deux fois, rien ne se perd sans être compté.
func (s *Scheduler) check(ctx context.Context, m model.Monitor) {
	started := time.Now()
	if logging.OpFrom(ctx) == nil {
		ctx = logging.WithOp(ctx, logging.NewOp("run_id", "monitor_id", m.ID))
	}
	sum := &summary{rawWrite: "not_attempted", result: "discarded"}
	defer func() { finished(ctx, sum, started) }()
	planned := s.plannedAt(m.ID, started) // le contexte du départ reste, même si la plage finit pendant la requête

	pctx, flush := probe.Journal(ctx)
	probeStart := time.Now()
	c, page := probe.RunTrace(pctx, m)
	took := time.Since(probeStart)
	flush()
	if planned != nil {
		c.PlannedID = planned.OccurrenceID
	}
	sum.check, sum.probe = &c, took
	if ctx.Err() != nil { // arrêt en cours : résultat non fiable
		if s.root != nil && s.root.Err() != nil {
			sum.reason = "shutdown"
			s.tel.end(outCancelledShutdown, nil, took, 0)
		} else {
			sum.reason = "reconfigured"
			s.tel.end(outCancelledReconfig, nil, took, 0)
		}
		logging.Trace(ctx, "", "check.discarded", "Résultat écarté : la mesure a été interrompue", "reason", sum.reason)
		return
	}
	// Une mesure en échec alors que le checker n'atteint plus Internet n'est pas une panne du site : on l'ignore.
	if !c.Success && s.guard.Down(ctx) {
		sum.reason = "network_down"
		s.tel.end(outIgnoredNetwork, nil, took, 0)
		logging.Warn(ctx, "", "check.discarded", "réseau du checker interrompu : mesure ignorée", "reason", sum.reason, "err", c.Error)
		return
	}
	sum.result = probe.TargetResult(m, c)
	// Contexte dédié : l'écriture ne doit pas être annulée par un changement de config. Il garde l'identifiant de l'exécution.
	wctx, cancel := context.WithTimeout(logging.WithOp(context.Background(), logging.OpFrom(ctx)), 5*time.Second)
	defer cancel()
	writeStart := time.Now()
	err := s.store.InsertCheck(wctx, &c)
	sum.write = time.Since(writeStart)
	if err != nil {
		sum.rawWrite = db.WriteOutcome(err)
		s.tel.end(outWriteFailed, nil, took, sum.write)
		return
	}
	sum.rawWrite = "confirmed"
	s.tel.end(outPersisted, &c, took, sum.write)
	s.keepPage(wctx, m, c, page)
	s.warnProxy(wctx, m, c)
	s.certAlert(wctx, m, c)
	if s.tls.seen(m, c.CertSHA256) {
		logging.Trace(wctx, "", "tls.recheck_requested", "Certificat différent de la dernière inspection : elle sera refaite")
	}
	if !c.Maintenance {
		sum.exceeded = strings.Join(s.violations(m, c).phases, "+")
	}
	sum.incident = s.trackIncident(wctx, m, c)
}

// keepPage range la page reçue : toujours pour une requête en échec (on veut voir ce que le serveur a répondu), et pour
// une page de maintenance (on veut la voir après coup), et pour une requête réussie seulement si l'URL le demande (trace_all). Pas de page (aucune réponse) :
// rien à ranger, l'erreur de la mesure dit déjà ce qui s'est passé.
func (s *Scheduler) keepPage(ctx context.Context, m model.Monitor, c model.Check, page probe.Trace) {
	if page.Status == 0 {
		logging.Trace(ctx, "", "trace.skipped", "Aucune réponse : pas de page à conserver", "reason", "no_response")
		return
	}
	if c.Success && !c.Maintenance && !m.TraceAll {
		logging.Trace(ctx, "", "trace.skipped", "Conservation de la page non requise", "reason", "policy")
		return
	}
	data, raw, err := probe.EncodeTrace(page)
	if err == nil {
		err = s.store.InsertTrace(ctx, c, raw, page.Truncated, data)
	}
	if err != nil {
		logging.Error(ctx, "", "trace.failed", "écriture de la page en échec", "err", err)
		return
	}
	logging.Trace(ctx, "", "trace.stored", "Page reçue conservée", "size_bytes", raw, "truncated", page.Truncated)
}

// purge : l'entretien de la base. ctx porte le job_id du passage.
func (s *Scheduler) purge(ctx context.Context) {
	// Les partitions des prochains jours : une mesure n'attend pas la création de la sienne.
	done := s.tel.task("partitions", time.Hour)
	done(jobStep(ctx, logging.ServiceDB, "partitions", "création des partitions de mesures", func() (int64, error) {
		return -1, s.store.EnsurePartitions(ctx, 2)
	}))
	if ret, err := s.store.Retention(ctx); err != nil {
		logging.Error(ctx, logging.ServiceDB, "task.failed", "conservation des mesures (rien n'est cumulé ni purgé)", "kind", "retention", "err", err)
		logging.Warn(ctx, logging.ServiceDB, "purge.skipped", "Purge suspendue : réglage de conservation illisible",
			"reason", "retention_unreadable", "next_in_s", 3600)
	} else {
		s.purgeChecks(ctx, ret)
	}
	// Chaque heure aussi : le temps habituel des URL qui alertent sur les lenteurs, et le ménage des alertes de certificat.
	done = s.tel.task("baselines", time.Hour)
	done(jobStep(ctx, "", "baselines", "calcul du temps habituel des URL", func() (int64, error) { return -1, s.store.RefreshBaselines(ctx) }))
	_ = jobStep(ctx, logging.ServiceDB, "cert_alerts", "purge des alertes de certificat", func() (int64, error) { return -1, s.store.PurgeCertAlerts(ctx) })
	_ = jobStep(ctx, logging.ServiceDB, "tls_reports", "purge des inspections TLS", func() (int64, error) { return -1, s.store.PurgeTLS(ctx) })
	_ = jobStep(ctx, logging.ServiceDB, "tickets", "purge des tickets", func() (int64, error) { return -1, s.store.PurgeTickets(ctx) })
	hours, err := s.store.TraceKeepHours(ctx)
	if err != nil {
		logging.Error(ctx, "", "task.failed", "durée des pages gardées", "kind", "traces", "err", err)
		return
	}
	_ = jobStep(ctx, logging.ServiceDB, "traces", "purge des pages", func() (int64, error) {
		n, err := s.store.PurgeTraces(ctx, time.Duration(hours)*time.Hour)
		if err == nil && n > 0 {
			logging.Info(ctx, logging.ServiceDB, "purge.completed", "purge des pages gardées", "kind", "traces", "deleted", n)
		}
		return n, err
	})
}

// purgeChecks cumule puis purge les mesures brutes, puis les cumuls trop vieux.
func (s *Scheduler) purgeChecks(ctx context.Context, ret model.Retention) {
	// Les cumuls d'abord : une mesure brute ne se purge qu'une fois cumulée.
	done := s.tel.task("rollup", time.Hour)
	err := jobStep(ctx, logging.ServiceDB, "rollup", "cumul des mesures (rien n'est purgé)", func() (int64, error) {
		return -1, s.store.RollupChecks(ctx, ret)
	})
	done(err)
	if err != nil {
		logging.Warn(ctx, logging.ServiceDB, "purge.skipped", "Purge suspendue après l'échec du calcul des agrégats",
			"reason", "rollup_failed", "next_in_s", 3600)
		return
	}
	done = s.tel.task("purge", time.Hour)
	err = jobStep(ctx, logging.ServiceDB, "purge", "purge", func() (int64, error) {
		n, err := s.store.PurgeChecks(ctx, time.Duration(ret.RawDays)*24*time.Hour)
		if err == nil && n > 0 {
			logging.Info(ctx, logging.ServiceDB, "purge.completed", "purge des anciens checks", "kind", "checks", "deleted", n)
		}
		return n, err
	})
	done(err)
	if err != nil {
		return
	}
	_ = jobStep(ctx, logging.ServiceDB, "rollup_purge", "purge des cumuls", func() (int64, error) {
		n, err := s.store.PurgeRollups(ctx, ret)
		if err == nil && n > 0 {
			logging.Info(ctx, logging.ServiceDB, "purge.completed", "purge des anciens cumuls", "kind", "rollups", "deleted", n)
		}
		return n, err
	})
}
