package channel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Tickets : deux connecteurs qui, au lieu d'envoyer un message, ouvrent un ticket à l'ouverture d'un incident et le mettent à jour
// à sa résolution : Jira (Cloud et Data Center, API REST v2) et ServiceNow (API Table). Pour tout autre outil de tickets, le
// webhook JSON signé reste la porte d'entrée.
//
// Ce qui est créé est la trace d'un incident : le titre, la cause, le début et un lien vers l'interface. À la résolution, le
// ticket reçoit un commentaire (une note de travail pour ServiceNow), puis, si le connecteur le prévoit, sa fermeture.

// IsTicket : ce type de connecteur ouvre des tickets (un par incident) au lieu d'envoyer un message.
func IsTicket(kind string) bool { return kind == "jira" || kind == "servicenow" }

// TicketData : ce qui est écrit dans un ticket.
type TicketData struct {
	Title string // « Panne : Accueil (example.com) »
	Text  string // la cause, le début, les mesures
	Link  string // la page de l'incident dans l'interface (facultatif)
	// KeepOpen : l'incident est clos sans retour à la normale constaté. Le ticket reçoit le commentaire et reste ouvert : c'est à une
	// personne de conclure.
	KeepOpen bool
}

// Ticket : le ticket créé. Ref sert à le retrouver (clé Jira, sys_id ServiceNow) et URL à l'ouvrir.
type Ticket struct{ Ref, URL string }

// PartialError : le ticket a reçu son commentaire de résolution, mais sa fermeture automatique a échoué (workflow différent,
// champ obligatoire…). Ce n'est pas un échec à retenter : le ticket est à fermer à la main.
type PartialError struct{ Msg string }

func (e *PartialError) Error() string { return e.Msg }

// cleanTicket vérifie la configuration d'un connecteur de tickets et retire les champs qui ne servent pas à ce type.
func (c *Config) cleanTicket(kind string) error {
	for _, f := range []*string{&c.User, &c.Project, &c.IssueType, &c.Priority, &c.Transition, &c.Table, &c.Impact, &c.AssignGroup, &c.ResolveCode} {
		*f = strings.TrimSpace(*f)
		if len(*f) > 200 {
			return errors.New("valeur trop longue")
		}
	}
	if err := checkURL(c.URL); err != nil {
		return err
	}
	c.ChatID = ""
	switch kind {
	case "jira":
		if c.Token == "" {
			return errors.New("le jeton est obligatoire (jeton d'API Atlassian Cloud, ou jeton personnel Data Center)")
		}
		if c.Project == "" {
			return errors.New("la clé du projet est obligatoire (par exemple OPS)")
		}
		if strings.ContainsAny(c.Project, " /\\?#") {
			return errors.New("clé de projet invalide")
		}
		c.Secret, c.Table, c.Impact, c.AssignGroup, c.ResolveCode = "", "", "", "", ""
		if c.Transition != "" && strings.Trim(c.Transition, "0123456789") != "" {
			return errors.New("l'identifiant de transition est un nombre (visible dans le workflow Jira)")
		}
	case "servicenow":
		if c.User == "" || c.Secret == "" {
			return errors.New("l'utilisateur et son mot de passe sont obligatoires")
		}
		c.Token, c.Project, c.IssueType, c.Transition = "", "", "", ""
		if c.Table == "" {
			c.Table = "incident"
		}
		if strings.Trim(c.Table, "abcdefghijklmnopqrstuvwxyz0123456789_") != "" {
			return errors.New("le nom de la table est en minuscules, chiffres et _ (par exemple incident)")
		}
		for _, v := range []*string{&c.Priority, &c.Impact} {
			if *v != "" && *v != "1" && *v != "2" && *v != "3" {
				return errors.New("l'urgence et l'impact valent 1, 2 ou 3")
			}
		}
		if c.ResolveCode != "" && strings.Trim(c.ResolveCode, "0123456789") != "" {
			return errors.New("le code de l'état résolu est un nombre (6 par défaut)")
		}
	}
	if len(c.Token) > 2000 || len(c.Secret) > 300 {
		return errors.New("valeur trop longue")
	}
	return nil
}

// ticketRequest envoie une requête de ticket et retourne le corps de la réponse. Les erreurs sont faites pour l'utilisateur :
// jamais l'adresse, jamais un secret.
func ticketRequest(ctx context.Context, kind string, c Config, method, path string, body any) ([]byte, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.URL, "/")+path, rd)
	if err != nil {
		return nil, errors.New("adresse invalide")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "ntwrkperf")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch {
	case kind == "jira" && c.User != "": // Cloud : e-mail et jeton d'API
		req.SetBasicAuth(c.User, c.Token)
	case kind == "jira": // Data Center : jeton personnel
		req.Header.Set("Authorization", "Bearer "+c.Token)
	default:
		req.SetBasicAuth(c.User, c.Secret)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, cleanErr(err)
	}
	defer resp.Body.Close()
	reply, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return reply, nil
	}
	if why := ticketReason(reply); why != "" && resp.StatusCode != 401 {
		return nil, fmt.Errorf("réponse %d : %s", resp.StatusCode, why)
	}
	return nil, statusErr(kind, resp.StatusCode, reply)
}

// ticketReason : la raison que donne Jira (errorMessages, errors) ou ServiceNow (error.message), pour comprendre un refus
// de configuration (champ inconnu, priorité qui n'existe pas…). Les noms de champs et de valeurs n'ont rien de secret.
func ticketReason(reply []byte) string {
	var j struct {
		ErrorMessages []string          `json:"errorMessages"`
		Errors        map[string]string `json:"errors"`
		Error         struct {
			Message string `json:"message"`
			Detail  string `json:"detail"`
		} `json:"error"`
	}
	if json.Unmarshal(reply, &j) != nil {
		return ""
	}
	var parts []string
	parts = append(parts, j.ErrorMessages...)
	for k, v := range j.Errors {
		parts = append(parts, k+" : "+v)
	}
	if j.Error.Message != "" {
		parts = append(parts, j.Error.Message)
	}
	if j.Error.Detail != "" {
		parts = append(parts, j.Error.Detail)
	}
	return cut(strings.Join(parts, " ; "), 240)
}

// OpenTicket crée le ticket d'un incident.
func OpenTicket(ctx context.Context, kind string, c Config, d TicketData) (Ticket, error) {
	text := d.Text
	if d.Link != "" {
		text += "\n\n" + d.Link
	}
	switch kind {
	case "jira":
		fields := map[string]any{
			"project": map[string]string{"key": c.Project}, "summary": cut(d.Title, 250), "description": text,
			"issuetype": map[string]string{"name": firstOf(c.IssueType, "Bug")},
		}
		if c.Priority != "" {
			fields["priority"] = map[string]string{"name": c.Priority}
		}
		reply, err := ticketRequest(ctx, kind, c, http.MethodPost, "/rest/api/2/issue", map[string]any{"fields": fields})
		if err != nil {
			return Ticket{}, err
		}
		var out struct {
			Key string `json:"key"`
		}
		if json.Unmarshal(reply, &out) != nil || out.Key == "" {
			return Ticket{}, errors.New("Jira n'a pas renvoyé la clé du ticket")
		}
		return Ticket{Ref: out.Key, URL: strings.TrimRight(c.URL, "/") + "/browse/" + out.Key}, nil
	case "servicenow":
		table := firstOf(c.Table, "incident")
		body := map[string]string{
			"short_description": cut(d.Title, 160), "description": text,
			"urgency": firstOf(c.Priority, "2"), "impact": firstOf(c.Impact, "2"),
		}
		if c.AssignGroup != "" {
			body["assignment_group"] = c.AssignGroup
		}
		reply, err := ticketRequest(ctx, kind, c, http.MethodPost, "/api/now/table/"+table, body)
		if err != nil {
			return Ticket{}, err
		}
		var out struct {
			Result struct {
				SysID  string `json:"sys_id"`
				Number string `json:"number"`
			} `json:"result"`
		}
		if json.Unmarshal(reply, &out) != nil || out.Result.SysID == "" {
			return Ticket{}, errors.New("ServiceNow n'a pas renvoyé l'identifiant du ticket")
		}
		link := strings.TrimRight(c.URL, "/") + "/nav_to.do?uri=" + url.QueryEscape(table+".do?sys_id="+out.Result.SysID)
		return Ticket{Ref: out.Result.SysID, URL: link}, nil
	}
	return Ticket{}, errors.New("type de connecteur inconnu")
}

// ResolveTicket annonce la fin d'un incident sur son ticket : un commentaire, puis sa fermeture si le connecteur la prévoit, sauf
// KeepOpen. Une fermeture qui échoue est un *PartialError : le commentaire est passé, il n'y a rien à retenter.
func ResolveTicket(ctx context.Context, kind string, c Config, t Ticket, d TicketData) error {
	switch kind {
	case "jira":
		path := "/rest/api/2/issue/" + url.PathEscape(t.Ref)
		if _, err := ticketRequest(ctx, kind, c, http.MethodPost, path+"/comment", map[string]string{"body": d.Text}); err != nil {
			return err
		}
		if c.Transition != "" && !d.KeepOpen {
			body := map[string]any{"transition": map[string]string{"id": c.Transition}}
			if _, err := ticketRequest(ctx, kind, c, http.MethodPost, path+"/transitions", body); err != nil {
				return &PartialError{Msg: "commentaire ajouté, mais la fermeture du ticket " + t.Ref + " a échoué : " + err.Error()}
			}
		}
		return nil
	case "servicenow":
		path := "/api/now/table/" + firstOf(c.Table, "incident") + "/" + url.PathEscape(t.Ref)
		if d.KeepOpen {
			_, err := ticketRequest(ctx, kind, c, http.MethodPatch, path, map[string]string{"work_notes": d.Text})
			return err
		}
		close := map[string]string{
			"state": firstOf(c.ResolveCode, "6"), "close_code": "Solution provided", "close_notes": d.Text, "work_notes": d.Text,
		}
		if _, err := ticketRequest(ctx, kind, c, http.MethodPatch, path, close); err == nil {
			return nil
		} else if _, nerr := ticketRequest(ctx, kind, c, http.MethodPatch, path, map[string]string{"work_notes": d.Text}); nerr != nil {
			return nerr // même la note de travail est refusée : à retenter
		} else {
			return &PartialError{Msg: "note ajoutée, mais la résolution du ticket a échoué : " + err.Error()}
		}
	}
	return errors.New("type de connecteur inconnu")
}

// CheckAccess vérifie l'accès sans créer de ticket : c'est le bouton « Tester » d'un connecteur de tickets.
func CheckAccess(ctx context.Context, kind string, c Config) error {
	switch kind {
	case "jira":
		if _, err := ticketRequest(ctx, kind, c, http.MethodGet, "/rest/api/2/myself", nil); err != nil {
			return err
		}
		if _, err := ticketRequest(ctx, kind, c, http.MethodGet, "/rest/api/2/project/"+url.PathEscape(c.Project), nil); err != nil {
			return fmt.Errorf("projet %s : %w", c.Project, err)
		}
		return nil
	case "servicenow":
		_, err := ticketRequest(ctx, kind, c, http.MethodGet, "/api/now/table/"+firstOf(c.Table, "incident")+"?sysparm_limit=1&sysparm_fields=sys_id", nil)
		return err
	}
	return errors.New("type de connecteur inconnu")
}

func firstOf(v, def string) string {
	if v != "" {
		return v
	}
	return def
}
