// Package i18n : les langues du site et les textes que le serveur écrit pour des humains (mails, alertes, messages
// d'incident). Les textes de l'interface web vivent dans web/i18n/locales ; ici, seulement ce qui part du serveur.
package i18n

import "strings"

// Default : la langue quand rien n'est réglé. Les langues gérées sont les mêmes que web/shared/locales.ts.
const Default = "fr"

var langs = []string{"fr", "en", "de", "es", "pt"}

// Langs : les codes des langues gérées.
func Langs() []string { return append([]string(nil), langs...) }

// Valid : le code est-il une langue gérée ?
func Valid(code string) bool {
	for _, l := range langs {
		if l == code {
			return true
		}
	}
	return false
}

// Normalize : « EN », « en-GB » ou « pt_BR » donnent le code géré (« en », « pt »), sinon "" (langue non gérée).
func Normalize(code string) string {
	c := strings.ToLower(strings.TrimSpace(code))
	if i := strings.IndexAny(c, "-_"); i > 0 {
		c = c[:i]
	}
	if Valid(c) {
		return c
	}
	return ""
}

// Pick : la langue à utiliser pour une personne : la sienne si elle est gérée, sinon celle du site, sinon le français.
func Pick(own, site string) string {
	if l := Normalize(own); l != "" {
		return l
	}
	if l := Normalize(site); l != "" {
		return l
	}
	return Default
}
