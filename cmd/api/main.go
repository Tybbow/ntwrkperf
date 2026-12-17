// API : expose les données de monitoring en JSON.
//
//	API_KEY=secret api -addr :8080 -db postgres://user:pass@host/db
package main

import (
	"cmp"
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"monitoring/internal/auth"
	"monitoring/internal/db"
	"monitoring/internal/httpapi"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/probe"
	"monitoring/internal/secrets"
)

func main() {
	var (
		addr = flag.String("addr", envOr("API_ADDR", ":8080"), "adresse d'écoute")
		dsn  = flag.String("db", envOr("DATABASE_URL", "postgres://monitoring:monitoring@localhost:5432/monitoring?sslmode=disable"), "URL de connexion PostgreSQL")
		cors = flag.String("cors-origin", envOr("CORS_ORIGIN", "*"), "origine autorisée par CORS ('' pour désactiver)")
		dns  = flag.String("dns", envOr("DNS_SERVER", ""), "serveur DNS du bouton « Tester » : le même que le checker")
	)
	flag.Parse()

	// Journaux : sortie d'erreur et, si LOG_DIR est défini, fichiers (niveau, rotation… réglés dans l'administration).
	logs := logging.New(logging.ServiceAPI, os.Getenv("LOG_DIR"))
	defer logs.Close()
	slog.SetDefault(slog.New(logs.Handler()))

	// Même serveur DNS que le checker : sinon « Tester » pourrait réussir (DNS de la machine) pour une URL interne
	// que le checker mettrait ensuite en panne (DNS public).
	dnsAddr, err := probe.DNSServerFor(*dns)
	if err != nil {
		slog.Error("configuration", "err", err)
		os.Exit(1)
	}
	probe.SetDNSServer(dnsAddr)

	apiKey := os.Getenv("API_KEY") // uniquement par variable d'environnement (visible sinon dans `ps`)
	if apiKey == "" {
		slog.Error("la variable d'environnement API_KEY est obligatoire")
		os.Exit(1)
	}

	mailCfg, err := mail.FromEnv()
	if err != nil {
		slog.Error("configuration", "err", err)
		os.Exit(1)
	}

	conn, err := db.Open(*dsn)
	if err != nil {
		slog.Error("base de données", "err", err)
		os.Exit(1)
	}
	defer conn.Close()

	box, err := secrets.New(os.Getenv("SECRETS_KEY"))
	if err != nil {
		slog.Error("configuration", "err", err)
		os.Exit(1)
	}
	store := db.NewStore(conn)
	store.Secrets = box
	if err := store.UseIDKey(context.Background()); err != nil {
		slog.Error("clé des identifiants", "err", err)
		os.Exit(1)
	}
	importLegacyMail(context.Background(), store)

	api := httpapi.New(store, apiKey, *cors, mailCfg)
	api.DNSEnv = *dns
	api.Logs = logs
	// Les comptes demandent un poivre pour les empreintes de mots de passe. Sans lui, ils sont désactivés, le reste fonctionne.
	if pepper := os.Getenv("PASSWORD_PEPPER"); pepper != "" {
		h, err := auth.NewHasher(pepper)
		if err != nil {
			slog.Error("configuration", "err", err)
			os.Exit(1)
		}
		api.SetHasher(h)
	} else {
		slog.Info("comptes utilisateurs désactivés : PASSWORD_PEPPER n'est pas définie")
	}
	// Le serveur DNS choisi dans Paramètres l'emporte sur DNS_SERVER.
	if stored, err := store.DNSSetting(context.Background()); err != nil {
		slog.Error("lecture du serveur DNS enregistré", "err", err)
	} else if addr, err := probe.DNSServerFor(probe.EffectiveDNS(stored, *dns)); err != nil {
		slog.Error("serveur DNS enregistré invalide", "err", err)
	} else {
		probe.SetDNSServer(addr)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second, // tout le corps (1 Mio au plus) : un client trop lent n'occupe pas une connexion
		WriteTimeout:      90 * time.Second, // > durée max d'un /api/probe ; un export a sa propre limite
		IdleTimeout:       2 * time.Minute,  // connexion gardée ouverte entre deux requêtes
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go watchLoop(ctx, store, mailCfg, api.PlatformInput)
	go platformLoop(ctx, store, api)
	go proxyLoop(ctx, store)
	go store.LogLoop(ctx, logs)
	// Arrêt : plus de nouvelle connexion, et les requêtes en cours (un export, un test d'URL) ont 10 s pour finir. main
	// attend la fin de Shutdown : ListenAndServe rend la main dès son début, et sortir là couperait ces réponses.
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			slog.Warn("arrêt : des requêtes encore en cours ont été coupées", "err", err)
		}
	}()

	slog.Info("API démarrée", "addr", *addr, "dns", cmp.Or(probe.DNSAddr(), "système"))
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("serveur", "err", err)
		os.Exit(1)
	}
	<-stopped
	slog.Info("API arrêtée")
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// proxyLoop applique le proxy réglé dans l'administration, au démarrage puis toutes les 10 s (comme le checker), pour que le
// test d'une URL, la recherche d'icônes et les connecteurs sortent par le même chemin que les mesures.
func proxyLoop(ctx context.Context, store *db.Store) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		if err := store.SyncProxy(ctx); err != nil && ctx.Err() == nil {
			slog.Error("réglages du proxy illisibles : les derniers réglages valides restent appliqués", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// importLegacyMail copie une seule fois les anciennes variables SMTP_* du .env dans les réglages de l'administration
// (Paramètres > Notifications > Envoi des mails). Elles ne servent plus ensuite.
func importLegacyMail(ctx context.Context, store *db.Store) {
	legacy, ok, err := mail.Legacy()
	if err != nil {
		slog.Error("anciennes variables SMTP_* du .env ignorées", "err", err)
		return
	}
	imported, err := store.ImportLegacyMail(ctx, legacy, ok)
	switch {
	case err != nil:
		slog.Error("anciennes variables SMTP_* du .env non copiées dans l'administration : saisissez le serveur dans "+
			"Paramètres > Notifications > Envoi des mails, ou définissez SECRETS_KEY puis redémarrez", "err", err)
	case imported:
		slog.Info("anciennes variables SMTP_* du .env copiées dans l'administration : vous pouvez retirer ces lignes du .env")
	case ok:
		slog.Info("variables SMTP_* du .env ignorées (les mails se règlent dans l'administration) : vous pouvez les retirer")
	}
}
