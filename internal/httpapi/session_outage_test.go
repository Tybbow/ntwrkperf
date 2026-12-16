package httpapi

import (
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
)

// Base injoignable pendant la lecture d'une session : erreur du serveur, pas 401. Le serveur web n'efface le cookie que sur
// un 401 : une panne ne déconnecte personne.
func TestSessionOutageIsNotExpiry(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(db.NewStore(conn), "k", "", mail.Config{Location: time.UTC})
	call := func() int {
		req := httptest.NewRequest("GET", "/api/auth/me", nil)
		req.Header.Set("X-API-Key", "k")
		req.Header.Set(userTokenHeader, "un-jeton-de-session-quelconque-0123456789")
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		return w.Code
	}
	if code := call(); code != 401 {
		t.Fatalf("session inconnue : %d, attendu 401", code)
	}
	conn.Close() // la base ne répond plus
	if code := call(); code == 401 || code < 500 {
		t.Fatalf("base injoignable : %d, attendu une erreur du serveur", code)
	}
}
