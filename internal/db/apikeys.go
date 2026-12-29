package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"monitoring/internal/model"
)

// Les clés d'API personnelles d'un compte : elles lisent ce que le compte voit, et ne font rien d'autre (voir httpapi/actor.go).

const (
	APIKeysMax    = 5  // par compte
	APIKeyNameMax = 40 // en caractères
)

// APIKey : une clé, sans la clé elle-même (la base n'en garde que l'empreinte).
type APIKey struct {
	ID         model.ID   `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func (s *Store) APIKeys(ctx context.Context, uid model.ID) ([]APIKey, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, created_at, last_used_at FROM user_api_keys WHERE user_id = $1 ORDER BY id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIKey{}
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.Name, &k.CreatedAt, &k.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// CreateAPIKey enregistre l'empreinte d'une nouvelle clé. Le nom sert à la reconnaître au moment de la révoquer.
func (s *Store) CreateAPIKey(ctx context.Context, uid model.ID, name, digest string) (APIKey, error) {
	k := APIKey{Name: strings.Join(strings.Fields(name), " ")}
	if n := utf8.RuneCountInString(k.Name); n == 0 || n > APIKeyNameMax {
		return k, invalid(fmt.Sprintf("Donnez un nom à la clé (%d caractères au plus).", APIKeyNameMax))
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return k, err
	}
	defer tx.Rollback()
	// Le compte est verrouillé : deux créations simultanées ne dépassent pas le plafond.
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, uid).Scan(new(model.ID)); err != nil {
		return k, err
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM user_api_keys WHERE user_id = $1`, uid).Scan(&count); err != nil {
		return k, err
	}
	if count >= APIKeysMax {
		return k, invalid(fmt.Sprintf("%d clés au plus : révoquez-en une avant d'en créer une autre.", APIKeysMax))
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO user_api_keys (user_id, name, key_digest) VALUES ($1, $2, $3) RETURNING id, created_at`,
		uid, k.Name, digest).Scan(&k.ID, &k.CreatedAt); err != nil {
		return k, err
	}
	return k, tx.Commit()
}

// DeleteAPIKey révoque une clé du compte : sql.ErrNoRows si elle n'est pas à lui.
func (s *Store) DeleteAPIKey(ctx context.Context, uid, id model.ID) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM user_api_keys WHERE id = $1 AND user_id = $2`, id, uid)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		if err == nil {
			err = sql.ErrNoRows
		}
		return err
	}
	return nil
}

// APIKeyUser : le compte d'une clé, sql.ErrNoRows si elle est inconnue ou révoquée. La dernière utilisation est notée à la minute
// près : un script fait de nombreux appels, une écriture par appel ne servirait à rien.
func (s *Store) APIKeyUser(ctx context.Context, digest string) (model.User, error) {
	var id model.ID
	if err := s.DB.QueryRowContext(ctx, `SELECT user_id FROM user_api_keys WHERE key_digest = $1`, digest).Scan(&id); err != nil {
		return model.User{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE user_api_keys SET last_used_at = now()
		WHERE key_digest = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')`, digest); err != nil {
		return model.User{}, err
	}
	return s.GetUser(ctx, id)
}
