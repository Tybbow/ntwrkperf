package main

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/i18n"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Alertes par mail d'un compte (Mon compte > « Alertes par mail ») : les pannes et lenteurs des URL de ses espaces et des domaines des groupes
// ouverts à ses groupes d'utilisateurs, puis leurs retours à la normale, les alertes de certificat et de nom de domaine, et les alertes
// des groupes de domaines. Chaque type se choisit dans Mon compte. Un mail par compte et par passage, dans la langue du compte.

// notifyAccounts envoie à chaque compte ce qu'il n'a pas encore reçu. Une erreur signifie « réessayer plus tard » (rien n'est perdu :
// ce qui n'est pas noté comme reçu reste à envoyer, dans la limite de 24 h).
func notifyAccounts(ctx context.Context, store *db.Store, cfg mail.Config) error {
	if !cfg.Configured() {
		return nil
	}
	users, err := store.AlertUsers(ctx)
	if err != nil || len(users) == 0 {
		return err
	}
	var lastErr error
	for _, u := range users {
		var batch accountBatch
		if u.URLs {
			notices, err := store.AccountNotices(ctx, u.ID)
			if err != nil {
				return err
			}
			for _, n := range notices {
				switch {
				case n.Muted: // maintenance planifiée : noté comme reçu, ni maintenant ni après
					batch.silent = append(batch.silent, n.IncidentID)
					slog.Info("alerte tue : URL en maintenance planifiée", "event", "window.notification_suppressed", "incident_id", n.IncidentID, "monitor_id", n.MonitorID, "account_id", u.ID)
				case n.OpenPending && n.ResolvedAt != nil: // ouvert et refermé entre deux passages : rien à annoncer
					batch.silent = append(batch.silent, n.IncidentID)
				case n.OpenPending:
					batch.opens, batch.openIDs = append(batch.opens, n), append(batch.openIDs, n.IncidentID)
				case n.ResolvePending:
					batch.resolves, batch.resolveIDs = append(batch.resolves, n), append(batch.resolveIDs, n.IncidentID)
				}
			}
		}
		for _, names := range []bool{false, true} {
			if (!names && !u.Certs) || (names && !u.Names) {
				continue
			}
			list, err := store.AccountCerts(ctx, u.ID, names)
			if err != nil {
				return err
			}
			for _, c := range list {
				batch.certIDs = append(batch.certIDs, c.ID)
			}
			batch.certs = append(batch.certs, list...)
		}
		batch.certs = dedupeCerts(batch.certs)
		if u.Groups {
			gn, err := store.AccountGroupNotices(ctx, u.ID)
			if err != nil {
				return err
			}
			var silent []model.ID
			batch.gopens, batch.gresolves, silent = groupNotices(gn)
			batch.gsilent = silent
			batch.gopenIDs, batch.gresolveIDs = groupIDs(batch.gopens), groupIDs(batch.gresolves)
		}
		if err := recordSilent(ctx, store, u.ID, batch); err != nil {
			return err
		}
		if batch.empty() {
			continue
		}
		_, ids := downDomains(batch.opens)
		last, err := store.RecentChecks(ctx, ids, 1)
		if err != nil {
			return err
		}
		jctx := logging.WithOp(ctx, logging.NewOp("job_id", "task", "mail_accounts"))
		refs := append(append(slices.Clone(batch.openIDs), batch.resolveIDs...), append(slices.Clone(batch.gopenIDs), batch.gresolveIDs...)...)
		delivery := []any{"delivery_id", logging.NewID(), "account_id", u.ID, "channel_type", "mail", "incident_ids", idList(refs),
			"certificates", len(batch.certs)}
		logging.Trace(jctx, "", "notify.delivery_started", "Envoi d'un mail d'alerte à un compte", delivery...)
		start := time.Now()
		if err := cfg.Send(jctx, composeAccountAlert(cfg, u, batch, last)); err != nil {
			logging.Error(jctx, "", "notify.delivery_failed", "mail d'alerte d'un compte non envoyé",
				append(delivery, "err", err, "duration_ms", time.Since(start))...)
			if mail.Permanent(err) { // adresse refusée : inutile de réessayer
				_ = recordSent(ctx, store, u.ID, batch)
			} else {
				lastErr = err
			}
			continue
		}
		if err := recordSent(ctx, store, u.ID, batch); err != nil {
			return err
		}
		logging.Info(jctx, "", "notify.delivery_accepted", "mail d'alerte d'un compte", append(delivery, "outcome", "accepted",
			"opened", len(batch.opens), "resolved", len(batch.resolves), "groups", len(batch.gopens)+len(batch.gresolves),
			"duration_ms", time.Since(start))...)
	}
	return lastErr
}

// accountBatch : ce qu'un compte va recevoir dans un mail.
type accountBatch struct {
	opens, resolves       []db.Notice
	openIDs, resolveIDs   []model.ID
	silent                []model.ID
	certs                 []db.CertNotice
	certIDs               []model.ID
	gopens, gresolves     []db.GroupNotice
	gopenIDs, gresolveIDs []model.ID
	gsilent               []model.ID
}

func (b accountBatch) empty() bool {
	return len(b.opens) == 0 && len(b.resolves) == 0 && len(b.certs) == 0 && len(b.gopens) == 0 && len(b.gresolves) == 0
}

// recordSilent note comme reçus les incidents qui n'ont rien à annoncer.
func recordSilent(ctx context.Context, store *db.Store, uid model.ID, b accountBatch) error {
	if len(b.silent) > 0 {
		if err := store.RecordAccountDeliveries(ctx, uid, b.silent, b.silent); err != nil {
			return err
		}
	}
	if len(b.gsilent) > 0 {
		return store.RecordAccountGroupDeliveries(ctx, uid, b.gsilent, b.gsilent)
	}
	return nil
}

func recordSent(ctx context.Context, store *db.Store, uid model.ID, b accountBatch) error {
	if err := store.RecordAccountDeliveries(ctx, uid, b.openIDs, b.resolveIDs); err != nil {
		return err
	}
	if err := store.RecordAccountCerts(ctx, uid, b.certIDs); err != nil {
		return err
	}
	return store.RecordAccountGroupDeliveries(ctx, uid, b.gopenIDs, b.gresolveIDs)
}

// composeAccountAlert écrit le mail d'un compte : le même texte que celui d'un abonné, avec son propre pied de page, dans sa langue.
func composeAccountAlert(cfg mail.Config, u db.AlertUser, b accountBatch, last map[model.ID][]model.Check) mail.Message {
	cfg.Lang = i18n.Pick(u.Language, cfg.Lang)
	lang := cfg.Lang
	var body strings.Builder
	body.WriteString(alertBody(cfg, b.opens, b.resolves, b.certs, last, false, 0, 0))
	body.WriteString(groupAlertBody(cfg, b.gopens, b.gresolves))
	body.WriteString("-- \n" + i18n.T(lang, "account.footer") + "\n")
	var parts []string
	for _, p := range []string{alertSubject(lang, b.opens, b.resolves, b.certs, false, 0), groupSubject(lang, b.gopens, b.gresolves)} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	msg := mail.Message{To: u.Email, Subject: strings.Join(parts, " - ")}
	if cfg.PublicURL != "" {
		msg.Unsubscribe = cfg.Link("/compte")
		body.WriteString(i18n.T(lang, "manage", msg.Unsubscribe) + "\n")
	}
	msg.Body = body.String()
	return msg
}
