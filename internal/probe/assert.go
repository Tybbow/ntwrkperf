package probe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"monitoring/internal/model"
)

// ---------- en-têtes de réponse attendus ----------

type headerCheck struct{ name, value string } // value vide : l'en-tête doit seulement être présent

func parseHeaderChecks(text string) ([]headerCheck, error) {
	var out []headerCheck
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, value, _ := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		if name == "" || strings.ContainsAny(name, " \t") {
			return nil, fmt.Errorf("en-tête attendu invalide : « %s » (écrire « Nom » ou « Nom: valeur »)", line)
		}
		out = append(out, headerCheck{name, strings.TrimSpace(value)})
	}
	return out, nil
}

// ---------- JSONPath (sous-ensemble) ----------
// Une condition : $.chemin [opérateur valeur]. Chemin : .clé, ["clé"], [n]. Opérateurs : == != < <= > >=.
// La valeur est un littéral JSON : "texte", 12, true, null. Sans opérateur, la condition demande que la valeur
// existe et ne soit ni null ni false.

type jsonStep struct {
	key   string
	index int // -1 : clé
}

type jsonCheck struct {
	path  string // le chemin seul, pour les messages : la valeur attendue n'est lue que par l'administration
	steps []jsonStep
	op    string
	want  any
}

var jsonOps = []string{"==", "!=", "<=", ">=", "<", ">"} // les opérateurs de deux caractères d'abord

func parseJSONCheck(line string) (jsonCheck, error) {
	c := jsonCheck{path: strings.TrimSpace(line)}
	bad := func(why string) (jsonCheck, error) {
		return c, fmt.Errorf("condition JSON invalide « %s » : %s", line, why)
	}
	if !strings.HasPrefix(line, "$") {
		return bad("elle doit commencer par $")
	}
	// Le chemin s'arrête au premier opérateur situé hors des crochets et des guillemets.
	end, depth, inStr := len(line), 0, byte(0)
	opAt, op := -1, ""
scan:
	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case inStr != 0:
			if ch == '\\' {
				i++
			} else if ch == inStr {
				inStr = 0
			}
		case ch == '"' || ch == '\'':
			inStr = ch
		case ch == '[':
			depth++
		case ch == ']':
			depth--
		case depth == 0:
			for _, o := range jsonOps {
				if strings.HasPrefix(line[i:], o) {
					opAt, op = i, o
					break scan
				}
			}
		}
	}
	path := strings.TrimSpace(line)
	if opAt >= 0 {
		end = opAt
		path = strings.TrimSpace(line[:end])
		c.path, c.op = path, op
		lit := strings.TrimSpace(line[opAt+len(op):])
		if err := json.Unmarshal([]byte(lit), &c.want); err != nil {
			return bad("la valeur attendue doit être un littéral JSON (\"texte\", 12, true, null)")
		}
	}
	rest := path[1:]
	for rest != "" {
		switch {
		case rest[0] == '.':
			j := 1
			for j < len(rest) && rest[j] != '.' && rest[j] != '[' {
				j++
			}
			if j == 1 {
				return bad("clé vide après un point")
			}
			c.steps = append(c.steps, jsonStep{key: rest[1:j], index: -1})
			rest = rest[j:]
		case rest[0] == '[':
			j := strings.IndexByte(rest, ']')
			if j < 0 {
				return bad("crochet non fermé")
			}
			inner := strings.TrimSpace(rest[1:j])
			if len(inner) >= 2 && (inner[0] == '"' || inner[0] == '\'') && inner[len(inner)-1] == inner[0] {
				c.steps = append(c.steps, jsonStep{key: inner[1 : len(inner)-1], index: -1})
			} else if n, err := strconv.Atoi(inner); err == nil && n >= 0 {
				c.steps = append(c.steps, jsonStep{index: n})
			} else {
				return bad("entre crochets : un numéro ou une clé entre guillemets")
			}
			rest = rest[j+1:]
		default:
			return bad("chemin attendu après $ (.clé, [0] ou [\"clé\"])")
		}
	}
	return c, nil
}

func (c jsonCheck) eval(root any) error {
	cur := root
	for _, st := range c.steps {
		switch v := cur.(type) {
		case map[string]any:
			next, ok := v[st.key]
			if st.index >= 0 || !ok {
				return fmt.Errorf("%s : valeur introuvable", c.path)
			}
			cur = next
		case []any:
			if st.index < 0 || st.index >= len(v) {
				return fmt.Errorf("%s : valeur introuvable", c.path)
			}
			cur = v[st.index]
		default:
			return fmt.Errorf("%s : valeur introuvable", c.path)
		}
	}
	if c.op == "" {
		if cur == nil || cur == false {
			return fmt.Errorf("%s : valeur absente ou fausse", c.path)
		}
		return nil
	}
	ok := false
	switch c.op {
	case "==":
		ok = reflect.DeepEqual(cur, c.want)
	case "!=":
		ok = !reflect.DeepEqual(cur, c.want)
	default:
		a, aok := cur.(float64)
		b, bok := c.want.(float64)
		if aok && bok {
			ok = map[string]bool{"<": a < b, "<=": a <= b, ">": a > b, ">=": a >= b}[c.op]
		} else if as, ok1 := cur.(string); ok1 {
			if bs, ok2 := c.want.(string); ok2 {
				ok = map[string]bool{"<": as < bs, "<=": as <= bs, ">": as > bs, ">=": as >= bs}[c.op]
			}
		}
	}
	if !ok {
		// La valeur reçue n'est pas citée : le message s'affiche sur les pages publiques, la réponse peut être privée.
		return fmt.Errorf("%s : condition non remplie", c.path)
	}
	return nil
}

func parseJSONChecks(text string) ([]jsonCheck, error) {
	var out []jsonCheck
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			c, err := parseJSONCheck(line)
			if err != nil {
				return nil, err
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// ---------- validation à l'enregistrement ----------

// ValidateRequest vérifie les réglages de la requête et des vérifications ; l'erreur est lisible par l'utilisateur.
func ValidateRequest(m *model.Monitor) error {
	if err := m.ExpectedStatus.Validate(); err != nil {
		return err
	}
	if m.BodyRegex != "" {
		if _, err := regexp.Compile(m.BodyRegex); err != nil {
			return errors.New("expression régulière invalide : " + err.Error())
		}
	}
	if _, err := parseJSONChecks(m.JSONChecks); err != nil {
		return err
	}
	if _, err := parseHeaderChecks(m.ExpectedHeaders); err != nil {
		return err
	}
	return nil
}

// ---------- évaluation ----------

// needsBody : une vérification porte-t-elle sur le corps de la réponse ?
func needsBody(m model.Monitor) bool {
	return m.MaintenanceWord != "" || m.ExpectedBody != "" || m.BodyNotContains != "" || m.BodyRegex != "" || strings.TrimSpace(m.JSONChecks) != ""
}

// assertions : les vérifications réglées sur l'URL, en plus du code attendu.
func assertions(m model.Monitor) int {
	hc, _ := parseHeaderChecks(m.ExpectedHeaders)
	jc, _ := parseJSONChecks(m.JSONChecks)
	n := len(hc) + len(jc)
	for _, v := range []string{m.ExpectedBody, m.BodyNotContains, m.BodyRegex} {
		if v != "" {
			n++
		}
	}
	return n
}

// checkResponse retourne le premier écart entre la réponse et ce qui est attendu ; "" si tout correspond.
// data : le corps lu (au plus MaxBodyBytes) ; truncated : la réponse était plus longue.
func checkResponse(m model.Monitor, status int, h http.Header, data []byte, truncated bool) string {
	msg, _, _ := evaluate(m, status, h, data, truncated)
	return msg
}

// evaluate : checkResponse, avec en plus la règle qui a échoué (« status », « header », « body », « body_absent », « regex »,
// « json » ; vide si tout correspond) et le nombre de vérifications réussies avant elle (le code attendu non compté).
func evaluate(m model.Monitor, status int, h http.Header, data []byte, truncated bool) (msg, rule string, passed int) {
	if !m.ExpectedStatus.Match(status) {
		if m.ExpectedStatus != "" {
			return fmt.Sprintf("statut %d (attendu %s)", status, m.ExpectedStatus), "status", 0
		}
		return fmt.Sprintf("statut %d", status), "status", 0
	}
	// Les messages ci-dessous sont publics (dernière erreur, incidents, mails d'alerte) : ils ne recopient jamais les
	// valeurs des vérifications, que l'API ne montre qu'à l'administration (body_not_contains, body_regex,
	// expected_headers). Le texte attendu (expected_body), lui, est public.
	hc, _ := parseHeaderChecks(m.ExpectedHeaders) // déjà validé à l'enregistrement
	for _, c := range hc {
		vals := h.Values(c.name)
		if len(vals) == 0 {
			return fmt.Sprintf("en-tête attendu absent : %s", c.name), "header", passed
		}
		if c.value != "" && !strings.Contains(strings.ToLower(strings.Join(vals, ", ")), strings.ToLower(c.value)) {
			return fmt.Sprintf("en-tête %s : valeur différente de celle attendue", c.name), "header", passed
		}
		passed++
	}
	if m.ExpectedBody != "" {
		if !bytes.Contains(data, []byte(m.ExpectedBody)) {
			return fmt.Sprintf("texte attendu introuvable dans la réponse: %q", m.ExpectedBody), "body", passed
		}
		passed++
	}
	if m.BodyNotContains != "" {
		if bytes.Contains(data, []byte(m.BodyNotContains)) {
			return "texte interdit présent dans la réponse", "body_absent", passed
		}
		passed++
	}
	if m.BodyRegex != "" {
		if re, err := regexp.Compile(m.BodyRegex); err == nil && !re.Match(data) {
			return "expression régulière sans correspondance dans la réponse", "regex", passed
		}
		passed++
	}
	if jc, _ := parseJSONChecks(m.JSONChecks); len(jc) > 0 {
		if truncated {
			return "réponse JSON tronquée (max_body_bytes trop petit) : conditions JSON impossibles à vérifier", "json", passed
		}
		var root any
		if err := json.Unmarshal(data, &root); err != nil {
			return "la réponse n'est pas du JSON valide", "json", passed
		}
		for _, c := range jc {
			if err := c.eval(root); err != nil {
				return err.Error(), "json", passed
			}
			passed++
		}
	}
	return "", "", passed
}
