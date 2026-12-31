package logging

// Liste positive des champs des journaux. Tout champ passe ici avant d'être écrit (sortie d'erreur, fichiers, aperçu,
// archive) : un nom absent de la liste est retiré (et compté dans fields_dropped), une valeur qui n'a pas la forme attendue
// est masquée. Aucun niveau, TRACE compris, ne contourne ce filtre. Un champ nouveau s'ajoute ici avec sa forme.

import (
	"fmt"
	"log/slog"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type kind int

const (
	kNum     kind = iota + 1 // nombre
	kBool                    // true ou false
	kTime                    // date et heure
	kID                      // identifiant opaque de l'application (10 caractères)
	kIDs                     // identifiants séparés par des virgules
	kOpID                    // run_id, job_id, request_id…
	kToken                   // mot d'une liste fermée (GET, resolved, ntfy…)
	kDotted                  // nom d'événement (dns.completed)
	kRoute                   // chemin normalisé, sans valeur saisie
	kMIME                    // type de contenu sans paramètre
	kVersion                 // 1.3, 2.6.9 (jamais une adresse IP : trois nombres au plus)
	kProto                   // HTTP/1.1, HTTP/2.0
	kGoType                  // type Go d'une erreur
)

// masked : ce qui remplace une valeur refusée.
const masked = "[masqué]"

// Fields : la liste des champs autorisés et leur forme (voir docs/journalisation.md).
var fields = map[string]kind{}

func init() {
	for k, names := range map[kind]string{
		kNum: "seq attempt redirect_index interval_s timeout_ms queue_ms missed duration_ms probe_ms db_write_ms pipeline_ms " +
			"dns_ms connect_ms tls_ms ttfb_ms download_ms total_ms proxy_ms http_status proxy_status answer_count bytes_read bytes " +
			"size_bytes rows count assertions_passed assertions_total consecutive_failures threshold lost port days step_s buckets " +
			"points series page window opened resolved certificates sent failed created closed found missing searched deleted " +
			"monitors domains groups alerts edges next_in_s free_bytes min_bytes fields_dropped lines step redirects max_redirects redirect_ms path_ms " +
			"residual_ms overlap_ms send_ms",
		kBool: "proxy reused truncated maintenance expected_status follow_redirects forced_ip insecure_tls browser_headers " +
			"same_origin required test from_admin auth",
		kTime: "from_utc to_utc scheduled_at last_beat since next_try",
		kID:   "monitor_id domain_id group_id incident_id channel_id account_id subscriber_id check_id dependency_id depends_on_id space_id user_id rule_id id occurrence_id series_id replaces_id",
		kIDs:  "incident_ids monitor_ids domain_ids",
		kOpID: "run_id job_id request_id parent_id load_id delivery_id",
		kToken: "task reason decision kind type result outcome origin method scheme level_from level_to phase family table op " +
			"resolution source files channel_type target_result raw_write rollup incident failed_rule err_code sqlstate range exceeded " +
			"window_kind status symptoms mode measure_scope",
		kDotted:  "event",
		kRoute:   "route",
		kMIME:    "content_type",
		kVersion: "tls_version version",
		kProto:   "protocol",
		kGoType:  "error_type",
	} {
		for _, n := range strings.Fields(names) {
			fields[n] = k
		}
	}
}

// Allowed : ce champ est-il dans la liste ?
func Allowed(key string) bool {
	_, ok := fields[key]
	return ok || key == "service" || key == "err" || key == "error"
}

var shapes = map[kind]*regexp.Regexp{
	kID:      regexp.MustCompile(`^[A-Za-z0-9]{10}$`),
	kIDs:     regexp.MustCompile(`^[A-Za-z0-9]{10}(,[A-Za-z0-9]{10}){0,49}$`),
	kOpID:    regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`),
	kToken:   regexp.MustCompile(`^[A-Za-z0-9_+-]{0,64}$`),
	kDotted:  regexp.MustCompile(`^[a-z0-9_]{1,32}(\.[a-z0-9_]{1,32}){0,3}$`),
	kRoute:   regexp.MustCompile(`^/[A-Za-z0-9_/{}<>.-]{0,159}$`),
	kMIME:    regexp.MustCompile(`^[a-z0-9.+-]{1,40}/[a-z0-9.+-]{1,80}$`),
	kVersion: regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){0,2}$`),
	kProto:   regexp.MustCompile(`^HTTP/\d(\.\d)?$`),
	kGoType:  regexp.MustCompile(`^\*?[A-Za-z0-9_]{1,30}(\.[A-Za-z0-9_]{1,40})?$`),
}

// clean applique la liste aux champs d'une ligne. « err » et « error » ne sont jamais écrits tels quels : un texte d'erreur
// peut citer une URL, une adresse, un nom ou une requête. Ils deviennent err_code (et sqlstate, error_type).
func clean(attrs []slog.Attr) []slog.Attr {
	out := make([]slog.Attr, 0, len(attrs)+2)
	dropped := 0
	for _, a := range attrs {
		v := a.Value.Resolve()
		if a.Key == "err" || a.Key == "error" {
			out = append(out, errorAttrs(v)...)
			continue
		}
		if secretKey(a.Key) {
			out = append(out, slog.String(a.Key, masked))
			continue
		}
		k, ok := fields[a.Key]
		if !ok {
			dropped++
			continue
		}
		if c, keep := value(k, v); keep {
			out = append(out, slog.Attr{Key: a.Key, Value: c})
		}
	}
	if dropped > 0 {
		out = append(out, slog.Int("fields_dropped", dropped))
	}
	return out
}

// value vérifie la forme d'une valeur. keep est faux pour une valeur absente (texte vide, date nulle).
func value(k kind, v slog.Value) (out slog.Value, keep bool) {
	bad := slog.StringValue(masked)
	switch v.Kind() {
	case slog.KindInt64, slog.KindUint64, slog.KindFloat64:
		if k != kNum {
			return bad, true
		}
		return v, true
	case slog.KindDuration: // une durée s'écrit en millisecondes, dans un champ dont le nom le dit
		if k != kNum {
			return bad, true
		}
		return slog.Float64Value(Millis(v.Duration())), true
	case slog.KindBool:
		if k != kBool {
			return bad, true
		}
		return v, true
	case slog.KindTime:
		if k != kTime || v.Time().IsZero() {
			return bad, k != kTime
		}
		return slog.StringValue(v.Time().UTC().Format(timeFormat)), true
	}
	var s string
	switch x := v.Any().(type) {
	case string:
		s = x
	case fmt.Stringer:
		s = x.String()
	default:
		if v.Kind() == slog.KindString {
			s = v.String()
		} else {
			return bad, true
		}
	}
	if s == "" {
		return slog.Value{}, false
	}
	switch k {
	case kNum:
		if _, err := strconv.ParseFloat(s, 64); err != nil {
			return bad, true
		}
	case kBool:
		if s != "true" && s != "false" {
			return bad, true
		}
	case kTime:
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return bad, true
		}
		return slog.StringValue(t.UTC().Format(timeFormat)), true
	default:
		if !shapes[k].MatchString(s) || sensitive(s) {
			return bad, true
		}
	}
	return slog.StringValue(s), true
}

// Millis : une durée en millisecondes, à la microseconde.
func Millis(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

const timeFormat = "2006-01-02T15:04:05.000000Z"

// sensitive : la valeur ressemble-t-elle à une URL, une adresse mail, une adresse IP ou un nom d'hôte ?
func sensitive(s string) bool { return scrub(s) != s }

// scrub masque ce qui n'a rien à faire dans un journal, dans un texte libre (le message d'une ligne) : URL, adresses mail,
// adresses IP, noms d'hôtes. C'est un second filet : les messages sont écrits dans le code, sans valeur saisie.
func scrub(s string) string {
	if strings.ContainsAny(s, "./:@") {
		s = reURL.ReplaceAllString(s, masked)
		s = reEmail.ReplaceAllString(s, masked)
		s = reGeneric.ReplaceAllString(s, masked)
		s = reIPv4.ReplaceAllStringFunc(s, func(m string) string {
			if net.ParseIP(m) == nil {
				return m
			}
			return masked
		})
		s = reIPv6.ReplaceAllStringFunc(s, func(m string) string {
			if net.ParseIP(strings.Trim(m, ".")) == nil || strings.Count(m, ":") < 2 {
				return m
			}
			return masked
		})
	}
	return s
}

// maxMessage : la longueur d'un message de ligne.
const maxMessage = 200

// message prépare le message d'une ligne : une seule ligne, sans donnée reconnaissable, de longueur bornée.
func message(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
	s = scrub(s)
	if utf8.RuneCountInString(s) > maxMessage {
		s = string([]rune(s)[:maxMessage]) + "…"
	}
	return s
}
