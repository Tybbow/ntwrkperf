// Package secrets chiffre les valeurs secrètes (mots de passe, jetons) avant leur écriture en base : AES-256-GCM, avec
// une clé tirée de SECRETS_KEY. Sans la clé, la base seule ne livre aucun secret.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

const MinKeyLength = 16

// ErrNoKey : SECRETS_KEY n'est pas définie ; ni les identifiants ni les canaux d'alerte ne peuvent s'enregistrer ou se lire.
var ErrNoKey = errors.New("SECRETS_KEY n'est pas définie dans le fichier .env : les identifiants et les canaux d'alerte ne peuvent pas être enregistrés")

// Box chiffre et déchiffre. Une Box nulle (clé absente) refuse tout.
type Box struct{ aead cipher.AEAD }

// New dérive la clé AES-256 de la valeur de SECRETS_KEY. Clé vide : (nil, nil) ; trop courte : erreur.
func New(key string) (*Box, error) {
	if key == "" {
		return nil, nil
	}
	if len(key) < MinKeyLength {
		return nil, errors.New("SECRETS_KEY doit faire au moins 16 caractères")
	}
	sum := sha256.Sum256([]byte("ntwrkperf-secrets|" + key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal retourne nonce + texte chiffré.
func (b *Box) Seal(plain []byte) ([]byte, error) {
	if b == nil {
		return nil, ErrNoKey
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, plain, nil), nil
}

// Keep : la règle commune aux secrets enregistrés (serveur SMTP, proxy, connecteurs). Un secret laissé vide n'est repris que pour la
// configuration où il a été saisi : same dit si c'est la même, et chaque réglage définit la sienne (mail.Config.SameAccount,
// proxy.Config.SameAccount, channel.Config.Merge). ok est faux quand il faut le saisir de nouveau : l'appelant refuse alors la
// configuration, avant toute connexion et toute écriture.
func Keep(typed, saved string, same bool) (value string, ok bool) {
	if typed != "" || saved == "" {
		return typed, true
	}
	if !same {
		return "", false
	}
	return saved, true
}

// Open déchiffre ; une valeur modifiée ou chiffrée avec une autre clé est refusée.
func (b *Box) Open(data []byte) ([]byte, error) {
	if b == nil {
		return nil, ErrNoKey
	}
	n := b.aead.NonceSize()
	if len(data) < n {
		return nil, errors.New("valeur chiffrée illisible")
	}
	plain, err := b.aead.Open(nil, data[:n], data[n:], nil)
	if err != nil {
		return nil, errors.New("valeur chiffrée illisible : SECRETS_KEY a-t-elle changé ?")
	}
	return plain, nil
}
