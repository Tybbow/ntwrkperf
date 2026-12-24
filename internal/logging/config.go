// Package logging règle les journaux des services : niveau, fichiers (un seul ou un par service), rotation, espace libre
// minimum, et archive zip pour le support, avec anonymisation facultative. Les services écrivent leurs fichiers eux-mêmes dans un
// dossier partagé (LOG_DIR) ; la rotation est protégée par un verrou de fichier, donc plusieurs processus peuvent écrire dans le
// même fichier. Chaque ligne reste aussi sur la sortie d'erreur du processus (docker logs).
package logging

import (
	"errors"
	"log/slog"
)

// Niveaux : du plus muet au plus bavard, chacun contenant les précédents. « none » n'écrit rien du tout.
const (
	LevelNone  = "none"
	LevelError = "error"
	LevelWarn  = "warn"
	LevelInfo  = "info"
	LevelDebug = "debug"
	LevelTrace = "trace" // chaque étape du traitement, sa durée et les décisions
)

// SlogLevelTrace : le seuil slog de TRACE, sous Debug.
const SlogLevelTrace = slog.LevelDebug - 4

// Fichiers : où vont les lignes.
const (
	FilesSingle = "single" // tout dans ntwrkperf.log
	FilesSplit  = "split"  // un fichier par service : api.log, worker.log, web.log, bdd.log
)

// Services : les noms qui figurent dans les lignes et dans les fichiers séparés.
const (
	ServiceAPI    = "api"
	ServiceWorker = "worker" // le checker
	ServiceWeb    = "web"
	ServiceDB     = "bdd" // les événements de la base de données vus par nos services
)

// Config : les réglages des journaux (Paramètres > Système > Journaux), rangés dans app_settings (clé « logs »).
type Config struct {
	Level       string `json:"level"`
	Files       string `json:"files"`
	MaxSizeMB   int    `json:"max_size_mb"`   // taille d'un fichier avant rotation
	MaxFiles    int    `json:"max_files"`     // fichiers gardés par service (le courant compris)
	MinFreeUnit string `json:"min_free_unit"` // percent ou gb
	MinFree     int    `json:"min_free"`      // espace libre minimum sur le disque des journaux
}

// Default : Info, un seul fichier de 10 Mo, 5 fichiers, 10 % d'espace libre au moins.
func Default() Config {
	return Config{Level: LevelInfo, Files: FilesSingle, MaxSizeMB: 10, MaxFiles: 5, MinFreeUnit: "percent", MinFree: 10}
}

// Validate vérifie une configuration complète.
func (c Config) Validate() error {
	switch c.Level {
	case LevelNone, LevelError, LevelWarn, LevelInfo, LevelDebug, LevelTrace:
	default:
		return errors.New("niveau inconnu (none, error, warn, info, debug ou trace)")
	}
	if c.Files != FilesSingle && c.Files != FilesSplit {
		return errors.New("fichiers : single (un seul) ou split (un par service)")
	}
	if c.MaxSizeMB < 1 || c.MaxSizeMB > 1000 {
		return errors.New("taille d'un fichier : entre 1 et 1000 Mo")
	}
	if c.MaxFiles < 2 || c.MaxFiles > 50 {
		return errors.New("nombre de fichiers : entre 2 et 50")
	}
	switch c.MinFreeUnit {
	case "percent":
		if c.MinFree < 1 || c.MinFree > 90 {
			return errors.New("espace libre minimum : entre 1 et 90 %")
		}
	case "gb":
		if c.MinFree < 1 || c.MinFree > 10000 {
			return errors.New("espace libre minimum : entre 1 et 10 000 Go")
		}
	default:
		return errors.New("unité de l'espace libre : percent ou gb")
	}
	return nil
}

// slogLevel : le niveau slog d'un réglage. « none » est au-dessus de tout : rien ne passe.
func slogLevel(level string) slog.Level {
	switch level {
	case LevelNone:
		return slog.Level(100)
	case LevelError:
		return slog.LevelError
	case LevelWarn:
		return slog.LevelWarn
	case LevelDebug:
		return slog.LevelDebug
	case LevelTrace:
		return SlogLevelTrace
	}
	return slog.LevelInfo
}

// fileName : le fichier qui reçoit les lignes d'un service, sans extension.
func (c Config) fileName(service string) string {
	if c.Files == FilesSplit {
		return service
	}
	return "ntwrkperf"
}
