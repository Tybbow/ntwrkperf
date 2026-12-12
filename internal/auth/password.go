// Package auth : mots de passe et jetons des utilisateurs.
//
// Un mot de passe n'est jamais stocké ni chiffré de façon réversible : on en garde une empreinte (argon2id, avec un sel
// propre à chaque mot de passe). Avant l'empreinte, le mot de passe passe par un HMAC dont la clé (le « poivre », variable
// PASSWORD_PEPPER du fichier .env) n'est pas en base : une base volée ne suffit pas à tester des mots de passe.
// Vérifier un mot de passe, c'est refaire l'empreinte et comparer en temps constant.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// MinPassword : longueur minimale d'un mot de passe.
const MinPassword = 12

const (
	argonTime    = 2
	argonMemory  = 19 * 1024 // Kio, soit 19 Mio (recommandation OWASP pour argon2id)
	argonThreads = 1
	argonKeyLen  = 32
	saltLen      = 16
)

// ErrNoPepper : PASSWORD_PEPPER est absente ou trop courte.
var ErrNoPepper = errors.New("PASSWORD_PEPPER absente ou trop courte (16 caractères au moins)")

// Hasher fabrique et vérifie les empreintes.
type Hasher struct{ pepper []byte }

// NewHasher refuse un poivre de moins de 16 caractères.
func NewHasher(pepper string) (*Hasher, error) {
	if len(pepper) < 16 {
		return nil, ErrNoPepper
	}
	return &Hasher{pepper: []byte(pepper)}, nil
}

func (h *Hasher) prepare(password string) []byte {
	m := hmac.New(sha256.New, h.pepper)
	m.Write([]byte(password))
	return m.Sum(nil)
}

// Hash renvoie l'empreinte d'un mot de passe, au format « $argon2id$v=19$m=…,t=…,p=…$sel$empreinte ».
func (h *Hasher) Hash(password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sum := argon2.IDKey(h.prepare(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(sum)), nil
}

// Verify dit si le mot de passe correspond à l'empreinte. Une empreinte illisible ne correspond à rien.
func (h *Hasher) Verify(password, encoded string) bool {
	p := strings.Split(encoded, "$")
	if len(p) != 6 || p[1] != "argon2id" {
		return false
	}
	var v, m, t, th int
	if _, err := fmt.Sscanf(p[2], "v=%d", &v); err != nil || v != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(p[3], "m=%d,t=%d,p=%d", &m, &t, &th); err != nil || m < 1024 || m > 256*1024 || t < 1 || t > 10 || th < 1 || th > 8 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(p[4])
	want, err2 := base64.RawStdEncoding.DecodeString(p[5])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey(h.prepare(password), salt, uint32(t), uint32(m), uint8(th), uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// CheckStrength : règles d'un nouveau mot de passe, avec un message pour l'utilisateur ("" si le mot de passe convient).
func CheckStrength(password string) string {
	if len([]rune(password)) < MinPassword {
		return fmt.Sprintf("Le mot de passe doit faire au moins %d caractères.", MinPassword)
	}
	if len(password) > 200 {
		return "Le mot de passe est trop long (200 caractères au plus)."
	}
	return ""
}

// Token fabrique un jeton aléatoire (session, invitation) : le texte à donner à l'utilisateur et son empreinte à
// stocker. La base ne garde que l'empreinte : une base volée ne donne aucune session.
func Token() (plain, digest string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	plain = base64.RawURLEncoding.EncodeToString(b)
	return plain, Digest(plain), nil
}

// Digest : l'empreinte (SHA-256) d'un jeton.
func Digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// RandomText : un texte aléatoire sûr pour une adresse (état et nonce d'une connexion par fournisseur).
func RandomText() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
