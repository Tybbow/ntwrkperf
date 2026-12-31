package model

import "time"

// UsageCounts : ce que consomment le site ou un espace. Une URL compte une seule fois, dans l'espace de son propriétaire.
type UsageCounts struct {
	Domains int    `json:"domains"`
	URLs    int    `json:"urls"`
	Active  int    `json:"active"`
	Paused  int    `json:"paused"`
	Checks  int64  `json:"checks_24h"` // contrôles enregistrés entre since et until
	Fastest *int   `json:"fastest"`    // fréquence la plus courte des URL actives, en secondes
	Every   [4]int `json:"every"`      // URL actives : 1 min ou moins, 5 min, 15 min, plus de 15 min
}

// UsageSubs : les abonnements aux alertes du site de l'adresse d'un compte.
type UsageSubs struct {
	All          bool `json:"all"`
	Domains      int  `json:"domains"`
	Groups       int  `json:"groups"`
	SpaceDomains int  `json:"space_domains"` // domaines d'un espace : les alertes du site ne les couvrent pas
}

// UsageSpace : l'espace personnel d'un compte.
type UsageSpace struct {
	ID      ID  `json:"id"`
	Invited int `json:"invited"` // membres autres que le propriétaire
	// Suspension par l'administration. SuspendedBy : le compte qui l'a décidée, vide avec la clé de l'installation.
	SuspendedAt *time.Time `json:"suspended_at,omitempty"`
	SuspendedBy string     `json:"suspended_by,omitempty"`
	UsageCounts
}

// UsageAccount : un compte, ses droits et ce que consomme son espace. Ni domaine, ni URL, ni mesure.
type UsageAccount struct {
	ID            ID          `json:"id"`
	Email         string      `json:"email"`
	Admin         bool        `json:"admin"`
	Pending       bool        `json:"pending"` // invitation pas encore acceptée
	CreatedAt     time.Time   `json:"created_at"`
	LastLoginAt   *time.Time  `json:"last_login_at"`
	Groups        []string    `json:"groups"`
	Space         *UsageSpace `json:"space"`
	MemberOf      int         `json:"member_of"` // espaces d'autres comptes, comptés chez leur propriétaire
	Subscriptions *UsageSubs  `json:"subscriptions"`
	LastKeyUsedAt *time.Time  `json:"last_key_used_at"`
}

// Usage : la réponse de GET /api/admin/usage.
type Usage struct {
	Since    time.Time      `json:"since"`
	Until    time.Time      `json:"until"`
	MaxURLs  int            `json:"max_urls"` // plafond d'URL d'un espace
	Site     UsageCounts    `json:"site"`
	Accounts []UsageAccount `json:"accounts"`
}
