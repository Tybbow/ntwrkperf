// Package channel envoie les alertes vers des services de messagerie : un webhook générique (JSON), Slack, Discord,
// Teams, Telegram et ntfy. Un canal est une destination : son adresse et ses jetons sont des secrets (voir db.Channel,
// qui les chiffre), donc aucun message d'erreur ne les recopie.
package channel

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"monitoring/internal/i18n"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"monitoring/internal/proxy"
	"monitoring/internal/secrets"
)

// Kinds : les types de canaux, dans l'ordre où l'interface les propose.
var Kinds = []string{"webhook", "slack", "discord", "teams", "telegram", "ntfy", "jira", "servicenow"}

// Config : les réglages d'un canal. Tout y est secret sauf ChatID : l'adresse d'un webhook Slack ou Discord est un
// mot de passe (qui la connaît peut écrire dans le salon).
type Config struct {
	URL    string `json:"url,omitempty"`     // webhook, slack, discord, teams ; ntfy : adresse du sujet (https://ntfy.sh/mon-sujet)
	Token  string `json:"token,omitempty"`   // telegram : jeton du bot ; ntfy : jeton d'accès (facultatif)
	Secret string `json:"secret,omitempty"`  // webhook : clé de signature HMAC-SHA256 (facultative)
	ChatID string `json:"chat_id,omitempty"` // telegram : identifiant de la conversation ou du canal

	// Tickets (jira, servicenow) : voir tickets.go. L'adresse est URL, le mot de passe ou le jeton Token (jira) ou Secret (servicenow).
	User        string `json:"user,omitempty"`          // jira : e-mail du compte (Cloud) ; servicenow : identifiant
	Project     string `json:"project,omitempty"`       // jira : clé du projet (« OPS »)
	IssueType   string `json:"issue_type,omitempty"`    // jira : type de ticket (« Bug » par défaut)
	Priority    string `json:"priority,omitempty"`      // jira : priorité (facultative) ; servicenow : urgence 1 à 3 (2 par défaut)
	Transition  string `json:"transition,omitempty"`    // jira : identifiant de la transition de fermeture (facultatif)
	Table       string `json:"table,omitempty"`         // servicenow : table (« incident » par défaut)
	Impact      string `json:"impact,omitempty"`        // servicenow : impact 1 à 3 (2 par défaut)
	AssignGroup string `json:"assign_group,omitempty"`  // servicenow : groupe d'affectation (facultatif)
	ResolveCode string `json:"resolve_state,omitempty"` // servicenow : code de l'état « résolu » (6 par défaut)
}

// Alert : une panne, une lenteur, un certificat qui expire ou un retour à la normale, tels que les reçoit un webhook.
type Alert struct {
	// down, resolved (panne finie), slow, slow_resolved (lenteur finie), slow_closed (suivi arrêté sans retour à la normale constaté :
	// voir closed_reason), certificate ou domain (nom de domaine), group_down, group_resolved, group_slow, group_slow_resolved,
	// group_slow_closed (un groupe entier : Name est le groupe, Domain et URL sont vides)
	Event     string `json:"event"`
	Domain    string `json:"domain"`
	MonitorID string `json:"monitor_id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Cause     string `json:"cause,omitempty"`
	// down : la phase où la requête s'est arrêtée et son étape dans le parcours, telles que le moteur de mesure les a relevées
	FailedPhase string     `json:"failed_phase,omitempty"`
	FailedStep  int        `json:"failed_step,omitempty"`
	StartedAt   time.Time  `json:"started_at"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
	// slow_closed, group_slow_closed : scope_changed, le périmètre de la mesure a changé
	ClosedReason string     `json:"closed_reason,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"` // certificate, domain : fin du certificat ou du nom de domaine
	Host         string     `json:"host,omitempty"`       // certificate : les hôtes du domaine qui présentent ce certificat, séparés par « , »
	Level        string     `json:"level,omitempty"`      // certificate, domain : warn (orange) ou crit (rouge) ; certificate : changed (autre autorité, dite dans cause)
	Link         string     `json:"link,omitempty"`
}

// Message : ce qui part vers un canal.
type Message struct {
	Status string // down, slow, certificate, domain, checker_down, network_down, closed (suivi arrêté sans retour à la normale), resolved ou test
	Title  string
	Text   string // texte brut, plusieurs lignes
	Link   string // page à ouvrir (facultatif)
	Mass   bool   // panne générale probable
	Alerts []Alert
	SentAt time.Time
}

// Clean vérifie une configuration complète et retire les champs qui ne servent pas à ce type. Les messages d'erreur sont
// faits pour l'utilisateur. À la modification, on appelle d'abord Merge.
func (c *Config) Clean(kind string) error {
	c.URL, c.Token = strings.TrimSpace(c.URL), strings.TrimSpace(c.Token)
	c.Secret, c.ChatID = strings.TrimSpace(c.Secret), strings.TrimSpace(c.ChatID)
	switch kind {
	case "webhook", "slack", "discord", "teams", "ntfy":
		if err := checkURL(c.URL); err != nil {
			return err
		}
		if kind == "ntfy" {
			if topic(c.URL) == "" {
				return errors.New("l'adresse doit se terminer par le nom du sujet ntfy (https://ntfy.sh/mon-sujet)")
			}
			c.Secret, c.ChatID = "", ""
			return nil
		}
		c.Token, c.ChatID = "", ""
		if kind != "webhook" {
			c.Secret = ""
		}
	case "telegram":
		if c.Token == "" {
			return errors.New("le jeton du bot est obligatoire (donné par @BotFather)")
		}
		if c.ChatID == "" {
			return errors.New("l'identifiant de la conversation est obligatoire")
		}
		c.URL, c.Secret = "", ""
	case "jira", "servicenow":
		return c.cleanTicket(kind)
	default:
		return errors.New("type de canal inconnu")
	}
	c.User, c.Project, c.IssueType, c.Priority, c.Transition, c.Table, c.Impact, c.AssignGroup, c.ResolveCode = "", "", "", "", "", "", "", "", ""
	if len(c.Token) > 300 || len(c.Secret) > 300 || len(c.ChatID) > 100 {
		return errors.New("valeur trop longue")
	}
	return nil
}

func checkURL(raw string) error {
	if raw == "" {
		return errors.New("l'adresse est obligatoire")
	}
	if len(raw) > 2000 {
		return errors.New("adresse trop longue")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("l'adresse doit commencer par http:// ou https://")
	}
	return nil
}

// Merge complète une configuration saisie avec celle qui est enregistrée : un champ laissé vide garde sa valeur (le formulaire ne
// réaffiche rien). Les identifiants font exception (secrets.Keep) : l'utilisateur ne vaut que pour son serveur, le jeton, le mot de
// passe ou la clé que pour le même serveur, le même utilisateur et le même endroit (target). Sinon la configuration est refusée, et
// l'erreur dit quoi saisir.
func (c Config) Merge(kind string, stored Config) (Config, error) {
	for _, f := range [][2]*string{{&c.URL, &stored.URL}, {&c.ChatID, &stored.ChatID}, {&c.Project, &stored.Project}, {&c.IssueType, &stored.IssueType},
		{&c.Priority, &stored.Priority}, {&c.Transition, &stored.Transition}, {&c.Table, &stored.Table}, {&c.Impact, &stored.Impact},
		{&c.AssignGroup, &stored.AssignGroup}, {&c.ResolveCode, &stored.ResolveCode}} {
		if *f[0] = strings.TrimSpace(*f[0]); *f[0] == "" {
			*f[0] = *f[1]
		}
	}
	server, place := c.target(kind)
	savedServer, savedPlace := stored.target(kind)
	same := server == savedServer
	var okUser, okToken, okSecret bool
	c.User, okUser = secrets.Keep(strings.TrimSpace(c.User), stored.User, same)
	same = same && place == savedPlace && c.User == stored.User
	c.Token, okToken = secrets.Keep(strings.TrimSpace(c.Token), stored.Token, same)
	c.Secret, okSecret = secrets.Keep(strings.TrimSpace(c.Secret), stored.Secret, same)
	if !okUser || !okToken || !okSecret {
		return Config{}, errors.New(typeAgain[kind])
	}
	return c, nil
}

// typeAgain : ce que demande un refus de Merge.
var typeAgain = map[string]string{
	"webhook":    "La clé de signature enregistrée appartient à une autre adresse. Saisissez celle de cette adresse, ou créez un autre connecteur si elle n'en utilise pas.",
	"ntfy":       "Le jeton enregistré appartient à une autre adresse. Saisissez celui de cette adresse, ou créez un autre connecteur si elle n'en demande pas.",
	"telegram":   "Le jeton enregistré appartient à une autre conversation. Saisissez celui du bot de cette conversation.",
	"jira":       "Le compte et le jeton enregistrés appartiennent à une autre adresse, un autre compte ou un autre projet. Saisissez ceux de cette configuration.",
	"servicenow": "L'utilisateur et le mot de passe enregistrés appartiennent à une autre instance, un autre utilisateur ou une autre table. Saisissez ceux de cette configuration.",
}

// target : ce qui décide à qui les identifiants d'un connecteur sont présentés (server) et où ils servent chez lui (place).
func (c Config) target(kind string) (server, place string) {
	switch kind {
	case "telegram": // toujours le même serveur : seule la conversation change
		return "", c.ChatID
	case "jira":
		return address(c.URL), c.Project
	case "servicenow":
		return address(c.URL), firstOf(c.Table, "incident")
	}
	return address(c.URL), "" // l'adresse entière : son chemin désigne le destinataire (webhook) ou le sujet (ntfy)
}

// address : une adresse sous une forme qui se compare, avec le protocole et l'hôte en minuscules, sans le port de son protocole ni « / »
// final. Le reste compte tel qu'il est écrit.
func address(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Host = strings.TrimSuffix(strings.ToLower(u.Host), map[string]string{"http": ":80", "https": ":443"}[u.Scheme])
	if u.RawQuery == "" && u.Fragment == "" {
		return strings.TrimRight(u.String(), "/")
	}
	return u.String()
}

// Hint : de quoi reconnaître la destination sans rien révéler : le nom du serveur, ou la conversation Telegram.
func (c Config) Hint(kind string) string {
	if kind == "telegram" {
		return "conversation " + c.ChatID
	}
	if u, err := url.Parse(c.URL); err == nil {
		return u.Hostname()
	}
	return ""
}

// topic : le dernier élément du chemin d'une adresse ntfy.
func topic(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	p := strings.Trim(u.Path, "/")
	return p[strings.LastIndex(p, "/")+1:]
}

// telegramAPI : le serveur de l'API des bots (changé par les tests seulement).
var telegramAPI = "https://api.telegram.org"

// client : délai court et aucune redirection suivie. Une destination qui redirige ailleurs est refusée plutôt que
// suivie : le message (et ses jetons) ne part que vers l'adresse enregistrée.
var client = &http.Client{
	Timeout:       10 * time.Second,
	Transport:     outbound(),
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// outbound : le transport par défaut de Go, qui sort par le proxy de l'administration (sinon celui de l'environnement).
func outbound() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = proxy.For
	return t
}

// Send envoie un message. L'erreur est lisible par l'utilisateur et ne contient ni l'adresse ni aucun jeton.
func Send(ctx context.Context, kind string, cfg Config, msg Message) error {
	if IsTicket(kind) { // un connecteur de tickets n'envoie pas de message : on vérifie l'accès (le bouton « Tester »)
		return CheckAccess(ctx, kind, cfg)
	}
	if msg.SentAt.IsZero() {
		msg.SentAt = time.Now().UTC()
	}
	var (
		target  = cfg.URL
		body    []byte
		headers = map[string]string{"Content-Type": "application/json"}
		err     error
	)
	switch kind {
	case "webhook":
		body, err = json.Marshal(map[string]any{
			"source": "ntwrkperf", "status": msg.Status, "title": msg.Title, "text": msg.Text, "link": msg.Link,
			"mass": msg.Mass, "sent_at": msg.SentAt.Format(time.RFC3339), "alerts": nonNil(msg.Alerts),
		})
		if cfg.Secret != "" {
			mac := hmac.New(sha256.New, []byte(cfg.Secret))
			mac.Write(body)
			headers["X-Ntwrkperf-Signature"] = "sha256=" + hex.EncodeToString(mac.Sum(nil))
		}
	case "slack":
		body, err = json.Marshal(map[string]string{"text": "*" + slackEscape(msg.Title) + "*\n" + slackEscape(msg.Text)})
	case "discord":
		// Aucune mention : un nom d'URL ne doit jamais pouvoir réveiller @everyone.
		body, err = json.Marshal(map[string]any{
			"content": cut("**"+msg.Title+"**\n"+msg.Text, 2000), "allowed_mentions": map[string]any{"parse": []string{}},
		})
	case "teams":
		body, err = json.Marshal(map[string]any{"type": "message", "attachments": []any{map[string]any{
			"contentType": "application/vnd.microsoft.card.adaptive",
			"content": map[string]any{
				"$schema": "http://adaptivecards.io/schemas/adaptive-card.json", "type": "AdaptiveCard", "version": "1.4",
				"body": []any{
					map[string]any{"type": "TextBlock", "text": msg.Title, "weight": "Bolder", "size": "Medium", "wrap": true},
					map[string]any{"type": "TextBlock", "text": msg.Text, "wrap": true},
				},
			},
		}}})
	case "telegram":
		target = telegramAPI + "/bot" + cfg.Token + "/sendMessage"
		body, err = json.Marshal(map[string]any{
			"chat_id": cfg.ChatID, "text": cut(msg.Title+"\n\n"+msg.Text, 4096), "disable_web_page_preview": true,
		})
	case "ntfy":
		// Publication en JSON : le titre accentué passe sans codage d'en-tête.
		u, _ := url.Parse(cfg.URL)
		t := topic(cfg.URL)
		u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), t)
		target = u.String()
		prio, tag := 3, "white_check_mark"
		switch msg.Status {
		case "down", "checker_down", "network_down":
			prio, tag = 4, "rotating_light"
		case "slow", "certificate", "domain":
			prio, tag = 3, "warning"
		case "closed":
			tag = "information_source"
		case "test":
			tag = "bell"
		}
		note := map[string]any{"topic": t, "title": msg.Title, "message": msg.Text, "priority": prio, "tags": []string{tag}}
		if msg.Link != "" {
			note["click"] = msg.Link
		}
		body, err = json.Marshal(note)
		if cfg.Token != "" {
			headers["Authorization"] = "Bearer " + cfg.Token
		}
	default:
		return errors.New("type de canal inconnu")
	}
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return errors.New("adresse invalide")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", "ntwrkperf")
	resp, err := client.Do(req)
	if err != nil {
		return cleanErr(err)
	}
	defer resp.Body.Close()
	reply, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return statusErr(kind, resp.StatusCode, reply)
}

// statusErr : le code reçu, sans le corps de la réponse (celui d'un service interne ne regarde pas l'utilisateur), sauf
// pour Telegram dont la raison (« chat not found ») est la seule façon de comprendre un refus.
func statusErr(kind string, code int, reply []byte) error {
	switch {
	case code >= 300 && code < 400:
		return fmt.Errorf("réponse %d : la destination redirige, l'adresse enregistrée n'est pas la bonne", code)
	case code == 401 || code == 403:
		return fmt.Errorf("réponse %d : accès refusé (jeton ou clé incorrects)", code)
	case code == 404:
		return fmt.Errorf("réponse %d : destination introuvable (adresse ou jeton incorrects)", code)
	}
	if kind == "telegram" {
		var t struct {
			Description string `json:"description"`
		}
		if json.Unmarshal(reply, &t) == nil && t.Description != "" {
			return fmt.Errorf("réponse %d : %s", code, cut(t.Description, 200))
		}
	}
	return fmt.Errorf("réponse %d", code)
}

// cleanErr décrit une erreur réseau sans l'adresse visitée : Go la recopie dans ses erreurs, et l'adresse d'un
// webhook ou le jeton d'un bot Telegram sont des secrets.
func cleanErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	var dns *net.DNSError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("délai dépassé : la destination ne répond pas")
	case errors.As(err, &dns):
		return errors.New("nom introuvable (DNS)")
	}
	return errors.New(err.Error())
}

func nonNil(a []Alert) []Alert {
	if a == nil {
		return []Alert{}
	}
	return a
}

// slackEscape : les trois caractères qui ont un sens pour Slack.
func slackEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// cut coupe un texte à n caractères (et non n octets).
func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// TestMessage : le message du bouton « Tester ».
func TestMessage(lang string) Message {
	return Message{
		Status: "test", Title: i18n.T(lang, "test.channel.title"),
		Text: i18n.T(lang, "test.channel.text"),
	}
}
