// Package mail envoie les mails de l'application (alertes, confirmation d'abonnement, test) par SMTP.
//
// Réglages : choisis dans l'administration (Paramètres > Notifications > Envoi des mails, mot de passe chiffré en base
// avec SECRETS_KEY), sinon lus dans l'environnement (fichier .env) :
//
//	SMTP_HOST      serveur (OVH : ssl0.ovh.net) ; vide = envoi désactivé
//	SMTP_PORT      465 (SSL dès la connexion, défaut) ou 587 (STARTTLS)
//	SMTP_USER      identifiant (en général l'adresse complète)
//	SMTP_PASSWORD  mot de passe
//	SMTP_FROM      expéditeur, « notification@exemple.com » ou « ntwrkperf <notification@exemple.com> » (défaut : SMTP_USER)
//	PUBLIC_URL     adresse de l'application, pour les liens des mails (https://monitoring.exemple.com)
//	MAIL_TZ        fuseau horaire des heures écrites dans les mails (défaut : Europe/Paris)
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config : serveur d'envoi et adresse publique de l'application.
type Config struct {
	Host      string
	Port      int
	User      string
	Password  string
	From      string // adresse seule (enveloppe SMTP)
	FromName  string // nom affiché
	PublicURL string // sans « / » final
	Location  *time.Location
	Lang      string // langue des textes écrits pour les humains (fr, en, de, es, pt) ; vide = français
}

// Input : les réglages d'envoi tels qu'ils sont saisis (variables du .env ou formulaire de l'administration).
// Valeurs vides = valeurs par défaut ; From vide = l'identifiant.
type Input struct {
	Host      string
	Port      int // 0 = 465
	User      string
	Password  string
	From      string // « adresse » ou « Nom <adresse> »
	PublicURL string
	Timezone  string // défaut : Europe/Paris ; un fuseau inconnu donne UTC
}

// New construit la configuration à partir de réglages saisis ; erreur si le port ou l'expéditeur est invalide.
func New(in Input) (Config, error) {
	c := Config{
		Host:      strings.TrimSpace(in.Host),
		Port:      in.Port,
		User:      strings.TrimSpace(in.User),
		Password:  in.Password,
		PublicURL: strings.TrimRight(strings.TrimSpace(in.PublicURL), "/"),
		Location:  time.UTC,
	}
	if c.Port == 0 {
		c.Port = 465
	}
	if c.Port < 1 || c.Port > 65535 {
		return c, fmt.Errorf("port SMTP invalide : %d", c.Port)
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "Europe/Paris"
	}
	if l, err := time.LoadLocation(tz); err == nil {
		c.Location = l
	}
	from := strings.TrimSpace(in.From)
	if from == "" {
		from = c.User
	}
	if from != "" {
		a, err := netmail.ParseAddress(from)
		if err != nil {
			return c, fmt.Errorf("expéditeur invalide : %q", from)
		}
		c.From, c.FromName = a.Address, a.Name
	}
	if c.FromName == "" {
		c.FromName = "ntwrkperf"
	}
	return c, nil
}

// FromEnv lit la configuration dans l'environnement. Une valeur invalide est signalée ; SMTP_HOST vide n'est pas
// une erreur (envoi désactivé, voir Configured).
func FromEnv() (Config, error) {
	in := Input{
		Host:      os.Getenv("SMTP_HOST"),
		User:      os.Getenv("SMTP_USER"),
		Password:  os.Getenv("SMTP_PASSWORD"),
		From:      os.Getenv("SMTP_FROM"),
		PublicURL: os.Getenv("PUBLIC_URL"),
		Timezone:  os.Getenv("MAIL_TZ"),
	}
	if p := strings.TrimSpace(os.Getenv("SMTP_PORT")); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return Config{}, fmt.Errorf("SMTP_PORT invalide : %q", p)
		}
		in.Port = n
	}
	c, err := New(in)
	if err != nil && strings.HasPrefix(err.Error(), "expéditeur") {
		return c, fmt.Errorf("SMTP_FROM invalide : %q", strings.TrimSpace(in.From))
	}
	return c, err
}

// Configured dit si les mails peuvent partir : serveur et expéditeur connus.
func (c Config) Configured() bool { return c.Host != "" && c.From != "" }

// Sender : l'expéditeur tel qu'on le saisit (« adresse » ou « Nom <adresse> »).
func (c Config) Sender() string {
	if c.From == "" || c.FromName == "ntwrkperf" {
		return c.From
	}
	return c.FromName + " <" + c.From + ">"
}

// Link construit un lien vers une page de l'application (chemin commençant par « / »).
func (c Config) Link(path string) string { return c.PublicURL + path }

// Message : un mail en texte brut (UTF-8).
type Message struct {
	To          string
	Subject     string
	Body        string
	Unsubscribe string // lien de désabonnement (en-tête List-Unsubscribe), facultatif
}

// Permanent dit si l'erreur vient d'un refus définitif du serveur (code 5xx : adresse inexistante, refusée…).
// Réessayer ne servirait à rien.
func Permanent(err error) bool {
	var te *textproto.Error
	return errors.As(err, &te) && te.Code >= 500
}

// Send envoie un message. Port 465 : TLS dès la connexion ; sinon STARTTLS, obligatoire dès qu'il y a un mot de
// passe (il ne circule jamais en clair).
func (c Config) Send(ctx context.Context, m Message) error {
	if !c.Configured() {
		return errors.New("envoi des mails non configuré (SMTP_HOST, SMTP_FROM)")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	tlsConf := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	var err error
	if c.Port == 465 {
		conn, err = (&tls.Dialer{Config: tlsConf}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connexion au serveur SMTP : %w", err)
	}
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("serveur SMTP : %w", err)
	}
	defer cl.Close()

	if c.Port != 465 {
		if ok, _ := cl.Extension("STARTTLS"); ok {
			if err := cl.StartTLS(tlsConf); err != nil {
				return fmt.Errorf("STARTTLS : %w", err)
			}
		} else if c.User != "" {
			return errors.New("le serveur SMTP ne propose pas de chiffrement : mot de passe non envoyé")
		}
	}
	if c.User != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.User, c.Password, c.Host)); err != nil {
			return fmt.Errorf("authentification SMTP : %w", err)
		}
	}
	if err := cl.Mail(c.From); err != nil {
		return err
	}
	if err := cl.Rcpt(m.To); err != nil {
		return err
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(c.build(m)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

// build écrit le mail complet : en-têtes puis texte en quoted-printable (lignes CRLF).
func (c Config) build(m Message) []byte {
	var b bytes.Buffer
	h := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	h("From", (&netmail.Address{Name: c.FromName, Address: c.From}).String())
	h("To", m.To)
	h("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	h("Date", time.Now().In(c.Location).Format(time.RFC1123Z))
	h("Message-ID", fmt.Sprintf("<%s@%s>", randomHex(12), domainOf(c.From)))
	h("MIME-Version", "1.0")
	h("Content-Type", "text/plain; charset=utf-8")
	h("Content-Transfer-Encoding", "quoted-printable")
	h("Auto-Submitted", "auto-generated") // pas de réponse automatique (absence, congés) à un mail d'alerte
	if m.Unsubscribe != "" {
		h("List-Unsubscribe", "<"+m.Unsubscribe+">")
	}
	b.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&b)
	_, _ = qp.Write([]byte(strings.ReplaceAll(strings.ReplaceAll(m.Body, "\r\n", "\n"), "\n", "\r\n")))
	_ = qp.Close()
	return b.Bytes()
}

// NormalizeAddress vérifie une adresse saisie et la renvoie en minuscules ; erreur si ce n'est pas une adresse seule.
func NormalizeAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	a, err := netmail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 254 || !strings.Contains(domainOf(s), ".") {
		return "", errors.New("adresse mail invalide")
	}
	return strings.ToLower(s), nil
}

// Token : jeton aléatoire des liens de confirmation et de désabonnement.
func Token() string { return randomHex(24) }

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func domainOf(addr string) string {
	if i := strings.LastIndexByte(addr, '@'); i >= 0 {
		return addr[i+1:]
	}
	return "localhost"
}
