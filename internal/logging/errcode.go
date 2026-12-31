package logging

// Les erreurs deviennent un code stable : leur texte peut citer une URL, une adresse, un nom, une requête SQL ou une chaîne
// de connexion, et n'est donc jamais écrit.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5/pgconn"
)

// errorAttrs : les champs d'une erreur (ou d'un texte d'erreur). Une erreur vide ou nulle n'écrit rien.
func errorAttrs(v slog.Value) []slog.Attr {
	switch x := v.Any().(type) {
	case nil:
		return nil
	case error:
		code, state := ErrCode(x)
		out := []slog.Attr{slog.String("err_code", code)}
		if state != "" {
			out = append(out, slog.String("sqlstate", state))
		}
		if code == "unknown" { // le type aide à retrouver l'origine sans rien citer
			root := x
			for errors.Unwrap(root) != nil {
				root = errors.Unwrap(root)
			}
			out = append(out, slog.String("error_type", fmt.Sprintf("%T", root)))
		}
		return out
	default:
		s := v.String()
		if s == "" {
			return nil
		}
		return []slog.Attr{slog.String("err_code", TextCode(s))}
	}
}

// ErrCode : le code d'une erreur, et le SQLSTATE quand c'est PostgreSQL qui la signale.
func ErrCode(err error) (code, sqlstate string) {
	var (
		pg     *pgconn.PgError
		dns    *net.DNSError
		cert   *tls.CertificateVerificationError
		auth   x509.UnknownAuthorityError
		host   x509.HostnameError
		inval  x509.CertificateInvalidError
		record tls.RecordHeaderError
		ne     net.Error
	)
	switch {
	case err == nil:
		return "", ""
	case errors.As(err, &pg):
		return "db_error", pg.Code
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", ""
	case errors.Is(err, context.Canceled):
		return "canceled", ""
	case errors.Is(err, sql.ErrNoRows):
		return "not_found", ""
	case errors.As(err, &dns):
		switch {
		case dns.IsNotFound:
			return "dns_not_found", ""
		case dns.IsTimeout:
			return "dns_timeout", ""
		}
		return "dns_error", ""
	case errors.As(err, &cert), errors.As(err, &auth), errors.As(err, &host), errors.As(err, &inval):
		return "tls_certificate", ""
	case errors.As(err, &record):
		return "tls_handshake", ""
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection_refused", ""
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return "connection_reset", ""
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return "network_unreachable", ""
	case errors.Is(err, syscall.ENOSPC):
		return "disk_full", ""
	case errors.Is(err, os.ErrPermission):
		return "permission_denied", ""
	case errors.Is(err, os.ErrNotExist):
		return "file_not_found", ""
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "connection_closed", ""
	case errors.As(err, &ne) && ne.Timeout():
		return "timeout", ""
	}
	return TextCode(err.Error()), ""
}

// TextCode : le code d'un texte d'erreur (celui d'une mesure, par exemple), sans rien en garder.
func TextCode(s string) string {
	e := strings.ToLower(s)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(e, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("trop de redirections", "too many redirects", "alors que la limite de"):
		return "too_many_redirects"
	case has("boucle de redirections"):
		return "redirect_loop"
	case has("adresse de redirection invalide", "failed to parse location header"):
		return "redirect_invalid"
	case has("non suivie : le corps de la requête"):
		return "redirect_refused"
	case has("proxy") && has("407", "authentication", "identifiant"):
		return "proxy_auth"
	case has("proxy"):
		return "proxy_error"
	case has("timeout", "deadline exceeded", "timed out"):
		return "timeout"
	case has("no such host"):
		return "dns_not_found"
	case has("lookup "):
		return "dns_error"
	case has("x509", "certificate"):
		return "tls_certificate"
	case has("tls:", "tls handshake", "remote error"):
		return "tls_handshake"
	case has("refused"):
		return "connection_refused"
	case has("reset by peer", "broken pipe"):
		return "connection_reset"
	case has("unreachable", "no route"):
		return "network_unreachable"
	case has("eof", "connection closed"):
		return "connection_closed"
	case has("context canceled", "operation was canceled"):
		return "canceled"
	case has("secrets_key", "identifiant illisible"):
		return "secrets_unavailable"
	case has("adresse interne ou réservée"):
		return "address_forbidden"
	}
	return "unknown"
}
