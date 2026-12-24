// Checker : exécute périodiquement les monitors et stocke les résultats.
//
//	checker -db postgres://user:pass@host/db  # mode service (ou variable DATABASE_URL)
//	checker -probe https://example.com        # test ponctuel, sans base
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // les fuseaux des maintenances planifiées, sans dépendre du système

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
	"monitoring/internal/probe"
	"monitoring/internal/rdap"
	"monitoring/internal/secrets"
	"monitoring/internal/version"
)

func main() {
	var (
		dsn       = flag.String("db", envOr("DATABASE_URL", "postgres://monitoring:monitoring@localhost:5432/monitoring?sslmode=disable"), "URL de connexion PostgreSQL")
		probeURL  = flag.String("probe", "", "exécute un check unique sur cette URL et quitte")
		syncEvery = flag.Duration("sync", 10*time.Second, "fréquence de relecture des monitors")
		dnsName   = flag.String("dns", envOr("DNS_SERVER", ""), "serveur DNS : systeme (défaut hors Docker), cloudflare, google ou adresse IP")
	)
	flag.Parse()

	// Journaux : sortie d'erreur et, si LOG_DIR est défini, fichiers (réglés dans l'administration).
	logs := logging.New(logging.ServiceWorker, os.Getenv("LOG_DIR"))
	defer logs.Close()
	slog.SetDefault(slog.New(logs.Handler()))

	addr, err := probe.DNSServerFor(*dnsName)
	if err != nil {
		fatal("configuration : DNS_SERVER invalide", err)
	}
	probe.SetDNSServer(addr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *probeURL != "" {
		runOnce(ctx, *probeURL)
		return
	}

	conn, err := db.Open(*dsn)
	if err != nil {
		fatal("connexion à la base impossible", err)
	}
	defer conn.Close()
	// Le réglage des journaux avant toute autre ligne : un niveau « Aucun » ne laisse rien passer au démarrage.
	if err := db.NewStore(conn).SyncLogs(context.Background(), logs); err != nil {
		slog.Error("réglages des journaux illisibles : les valeurs d'origine s'appliquent", "event", "config.logs_failed", "err", err)
	}

	mailCfg, err := mail.FromEnv()
	if err != nil {
		fatal("configuration : variables SMTP_* invalides", err)
	}
	slog.Info("checker démarré", "event", "service.started", "version", version.Version, "mode", dnsMode(probe.DNSAddr()))
	box, err := secrets.New(os.Getenv("SECRETS_KEY"))
	if err != nil {
		fatal("configuration : SECRETS_KEY invalide", err)
	}
	store := db.NewStore(conn)
	if err := store.UseIDKey(context.Background()); err != nil {
		slog.Error("clé des identifiants", "event", "service.start_failed", "err", err)
		os.Exit(1)
	}
	store.Secrets = box
	if cfg, fromDB, err := store.MailConfig(context.Background(), mailCfg); err != nil {
		slog.Error("réglages d'envoi des mails illisibles : aucun mail ne partira avant leur correction", "event", "config.mail_failed", "err", err)
	} else if cfg.Configured() {
		slog.Info("mails d'alerte activés", "event", "config.mail", "port", cfg.Port, "from_admin", fromDB)
	} else {
		slog.Info("mails d'alerte désactivés (aucun serveur SMTP réglé)", "event", "config.mail", "reason", "mail_not_configured")
	}
	go store.LogLoop(ctx, logs)
	sched := NewScheduler(store, *syncEvery)
	sched.DNSEnv = *dnsName
	icons, notices, channels, beats, expiry, upkeep, tlsDone := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() { sched.MaintenanceLoop(ctx); close(upkeep) }()
	go func() { beatLoop(ctx, store, sched.guard); close(beats) }()
	go func() { expiryLoop(ctx, store, rdap.NewClient()); close(expiry) }()
	go func() { iconLoop(ctx, store); close(icons) }()
	go func() { notifyLoop(ctx, store, mailCfg); close(notices) }()
	go func() { channelLoop(ctx, store, mailCfg); close(channels) }()
	go func() { tlsLoop(ctx, store, sched.tls); close(tlsDone) }()
	sched.Run(ctx)
	<-upkeep
	<-beats
	<-expiry
	<-icons
	<-notices
	<-channels
	<-tlsDone
	slog.Info("checker arrêté", "event", "service.stopped")
}

func runOnce(ctx context.Context, url string) {
	m := model.Monitor{
		Name: url, URL: url, Method: "GET",
		IntervalSeconds: 60, TimeoutSeconds: 10, FollowRedirects: true, BrowserHeaders: true,
	}
	c := probe.Run(ctx, m)
	fmt.Printf("URL        %s\n%s", url, c.Report())
	if !c.Success {
		os.Exit(1)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// fatal : le message dit l'étape du démarrage (le texte de l'erreur, qui peut citer une valeur, n'est pas écrit).
func fatal(msg string, err error) {
	slog.Error(msg, "event", "service.start_failed", "err", err)
	os.Exit(1)
}
