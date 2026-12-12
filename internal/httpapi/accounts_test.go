package httpapi

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"monitoring/internal/auth"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
	"monitoring/internal/secrets"
)

// fakeOIDC : un fournisseur d'identité minimal (découverte, clés, échange du code) pour essayer la connexion sans réseau.
type fakeOIDC struct {
	srv   *httptest.Server
	key   *rsa.PrivateKey
	mu    sync.Mutex
	codes map[string]map[string]any // code -> demandes du jeton d'identité
}

func newFakeOIDC(t *testing.T) *fakeOIDC {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeOIDC{key: key, codes: map[string]map[string]any{}}
	mux := http.NewServeMux()
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": f.srv.URL, "authorization_endpoint": f.srv.URL + "/authorize", "token_endpoint": f.srv.URL + "/token",
			"jwks_uri": f.srv.URL + "/jwks", "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		claims, ok := f.codes[r.Form.Get("code")]
		delete(f.codes, r.Form.Get("code"))
		f.mu.Unlock()
		if !ok || r.Form.Get("code_verifier") == "" {
			http.Error(w, `{"error":"invalid_grant"}`, 400)
			return
		}
		sig, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "k1"))
		claims["iss"], claims["exp"], claims["iat"] = f.srv.URL, time.Now().Add(time.Hour).Unix(), time.Now().Unix()
		raw, _ := jwt.Signed(sig).Claims(claims).Serialize()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "x", "token_type": "Bearer", "id_token": raw})
	})
	return f
}

// give : le code que le fournisseur acceptera, avec ces demandes dans le jeton (iss, exp et iat sont ajoutés).
func (f *fakeOIDC) give(code string, claims map[string]any) {
	f.mu.Lock()
	f.codes[code] = claims
	f.mu.Unlock()
}

func TestAPIAccountsOpen(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	store := db.NewStore(conn)
	box, err := secrets.New("une-clé-de-test-assez-longue-1234")
	if err != nil {
		t.Fatal(err)
	}
	store.Secrets = box
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	clean := func() {
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@test-sso.fr'`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@test-sso.fr'`)
		store.DeleteSetting(t.Context(), "accounts")
	}
	clean()
	t.Cleanup(func() {
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@test-sso.fr'`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@test-sso.fr'`)
		conn.Exec(`DELETE FROM app_settings WHERE key = 'accounts'`)
	})

	smtp := mailtest.Start(t)
	srv := New(store, "k", "", mail.Config{Host: smtp.Host, Port: smtp.Port, From: "n@test-sso.fr", PublicURL: "https://suivi.example", Location: time.UTC})
	h, _ := auth.NewHasher("un-poivre-assez-long-1234")
	srv.SetHasher(h)
	fake := newFakeOIDC(t)
	srv.oidc.issuers = map[string]string{"google": fake.srv.URL, "microsoft": fake.srv.URL}
	call := func(token, method, path string, body any) (int, map[string]any) {
		rd := strings.NewReader("")
		if body != nil {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		}
		req := httptest.NewRequest(method, path, rd)
		req.Header.Set("X-API-Key", "k")
		if token != "" {
			req.Header.Set("X-User-Token", token)
		}
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		var m map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		return w.Code, m
	}
	settings := func(open bool, google, microsoft bool) {
		t.Helper()
		in := map[string]any{"signup_open": open, "local": true, "max_urls": 5, "min_interval": 120, "invites_per_day": 3,
			"google": map[string]any{"enabled": google, "client_id": "cid", "secret": "sec"}, "microsoft": map[string]any{"enabled": microsoft, "client_id": "mid", "secret": "msec"}}
		if c, out := call("", "PUT", "/api/settings/accounts", in); c != 200 {
			t.Fatalf("réglages : %d %v", c, out)
		}
	}

	// Réglages : jamais de secret en retour, plafonds validés, secret vide = ancien gardé.
	settings(false, true, true)
	c, view := call("", "GET", "/api/settings/accounts", nil)
	if c != 200 || view["max_urls"] != float64(5) || view["google"].(map[string]any)["secret_set"] != true || strings.Contains(toJSON(view), `"sec"`) || strings.Contains(toJSON(view), `"msec"`) {
		t.Fatalf("lecture des réglages : %d %v", c, view)
	}
	if c, _ := call("", "PUT", "/api/settings/accounts", map[string]any{"max_urls": 0, "min_interval": 60, "invites_per_day": 5}); c != 400 {
		t.Errorf("plafond invalide : %d", c)
	}
	if c, _ := call("", "PUT", "/api/settings/accounts", map[string]any{"max_urls": 5, "min_interval": 60, "invites_per_day": 5, "google": map[string]any{"enabled": true}}); c != 400 {
		t.Errorf("fournisseur activé sans identifiant : %d", c)
	}
	settings(false, true, true)

	// Inscription par adresse mail : fermée, puis ouverte ; la réponse ne dit pas si l'adresse existe.
	if c, _ := call("", "POST", "/api/auth/register", map[string]any{"email": "neo@test-sso.fr"}); c != 403 {
		t.Errorf("inscription fermée : %d, attendu 403", c)
	}
	settings(true, true, true)
	if c, out := call("", "POST", "/api/auth/register", map[string]any{"email": "neo@test-sso.fr"}); c != 200 || out["ok"] != true {
		t.Fatalf("inscription : %d %v", c, out)
	}
	if n := len(smtp.Messages()); n != 1 || !strings.Contains(smtp.Messages()[0].Body(), "/invitation?token=") {
		t.Fatalf("mail du lien : %d message(s)", n)
	}
	if c, _ := call("", "POST", "/api/auth/register", map[string]any{"email": "pas une adresse"}); c != 400 {
		t.Errorf("adresse invalide : %d", c)
	}
	if _, site := call("", "GET", "/api/site", nil); site["signup"] != true || site["google"] != true || site["microsoft"] != true {
		t.Errorf("site : %v", site)
	}

	// Connexion par Google : départ, retour.
	start := func(provider string) (state, nonce string) {
		c, out := call("", "POST", "/api/auth/oidc/start", map[string]any{"provider": provider, "redirect_uri": "https://suivi.example/api/auth/oidc/" + provider + "/callback", "next": "/mes-urls"})
		if c != 200 {
			t.Fatalf("départ : %d %v", c, out)
		}
		u, _ := url.Parse(out["url"].(string))
		q := u.Query()
		if q.Get("client_id") == "" || q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256" || q.Get("state") != out["state"] {
			t.Fatalf("adresse de départ : %s", out["url"])
		}
		return q.Get("state"), q.Get("nonce")
	}
	back := func(provider, code string, claims map[string]any) (int, map[string]any) {
		state, nonce := start(provider)
		if claims != nil {
			claims["nonce"] = nonce
			if _, ok := claims["aud"]; !ok {
				claims["aud"] = map[string]string{"google": "cid", "microsoft": "mid"}[provider]
			}
			fake.give(code, claims)
		}
		return call("", "POST", "/api/auth/oidc/callback", map[string]any{"state": state, "code": code})
	}
	code, out := back("google", "c1", map[string]any{"sub": "g-1", "email": "sso@test-sso.fr", "email_verified": true})
	if code != 200 || out["created"] != true || out["token"] == nil || out["next"] != "/mes-urls" {
		t.Fatalf("première connexion Google : %d %v", code, out)
	}
	tok := out["token"].(string)
	if c, me := call(tok, "GET", "/api/auth/account", nil); c != 200 || me["email"] != "sso@test-sso.fr" || me["has_password"] != false {
		t.Errorf("compte créé par Google : %d %v", c, me)
	}
	code, out = back("google", "c2", map[string]any{"sub": "g-1", "email": "sso@test-sso.fr", "email_verified": true})
	if code != 200 || out["created"] != false {
		t.Errorf("seconde connexion : %d %v", code, out)
	}
	// Rejouer un état, un mauvais nonce, un faux jeton : refusés.
	state, _ := start("google")
	fake.give("c3", map[string]any{"sub": "g-9", "email": "x@test-sso.fr", "email_verified": true, "nonce": "autre", "aud": "cid"})
	if c, _ := call("", "POST", "/api/auth/oidc/callback", map[string]any{"state": state, "code": "c3"}); c != 400 {
		t.Errorf("mauvais nonce : %d, attendu 400", c)
	}
	if c, _ := call("", "POST", "/api/auth/oidc/callback", map[string]any{"state": state, "code": "c3"}); c != 400 {
		t.Errorf("état rejoué : %d, attendu 400", c)
	}
	if c, _ := back("google", "c4", map[string]any{"sub": "g-9", "email": "x@test-sso.fr", "email_verified": true, "aud": "ailleurs"}); c != 400 {
		t.Errorf("mauvais destinataire : %d, attendu 400", c)
	}
	if c, _ := back("google", "c5", map[string]any{"sub": "g-8", "email": "nonverifie@test-sso.fr", "email_verified": false}); c != 403 {
		t.Errorf("adresse non vérifiée : %d, attendu 403", c)
	}
	// Un compte à mot de passe de même adresse : lié seulement si Google garantit l'adresse.
	plain, dig, _ := auth.Token()
	if _, err := store.CreateUser(ctx, "pw@test-sso.fr", nil, dig); err != nil {
		t.Fatal(err)
	}
	hash, _ := h.Hash("un mot de passe solide")
	pwID, _ := store.AcceptInvite(ctx, auth.Digest(plain), hash)
	if c, _ := back("google", "c6", map[string]any{"sub": "g-7", "email": "pw@test-sso.fr", "email_verified": false}); c != 403 {
		t.Errorf("adresse non vérifiée sur un compte existant : %d, attendu 403", c)
	}
	if c, out := back("google", "c7", map[string]any{"sub": "g-7", "email": "pw@test-sso.fr", "email_verified": true}); c != 200 || out["created"] != false || out["user"].(map[string]any)["id"] != pwID.String() {
		t.Errorf("liaison à un compte existant : %d %v", c, out)
	}
	// Inscription fermée : un nouveau compte est refusé, un compte lié se connecte encore.
	settings(false, true, true)
	if c, out := back("google", "c8", map[string]any{"sub": "g-6", "email": "nouveau@test-sso.fr", "email_verified": true}); c != 403 || out["error"] != "closed" {
		t.Errorf("inscription fermée : %d %v", c, out)
	}
	if c, _ := back("google", "c9", map[string]any{"sub": "g-1", "email": "sso@test-sso.fr", "email_verified": true}); c != 200 {
		t.Errorf("un compte lié se connecte inscription fermée : %d", c)
	}
	settings(true, true, true)
	// Microsoft : seul un compte personnel garantit son adresse.
	if c, _ := back("microsoft", "m1", map[string]any{"sub": "m-1", "email": "ms@test-sso.fr", "tid": "autre-locataire"}); c != 403 {
		t.Errorf("Microsoft hors comptes personnels : %d, attendu 403", c)
	}
	if c, out := back("microsoft", "m2", map[string]any{"sub": "m-2", "email": "ms@test-sso.fr", "tid": microsoftConsumers}); c != 200 || out["created"] != true {
		t.Errorf("Microsoft compte personnel : %d %v", c, out)
	}
	// Fournisseur désactivé : indisponible.
	settings(true, false, false)
	if c, _ := call("", "POST", "/api/auth/oidc/start", map[string]any{"provider": "google", "redirect_uri": "https://suivi.example/cb"}); c != 400 {
		t.Errorf("fournisseur désactivé : %d, attendu 400", c)
	}

	// Mon compte : mot de passe (un compte Google en choisit un), puis suppression.
	if c, _ := call(tok, "POST", "/api/auth/password", map[string]any{"password": "court"}); c != 400 {
		t.Errorf("mot de passe trop court : %d", c)
	}
	if c, _ := call(tok, "POST", "/api/auth/password", map[string]any{"password": "un nouveau mot de passe solide"}); c != 204 {
		t.Fatalf("choisir un mot de passe : %d", c)
	}
	if c, _ := call(tok, "POST", "/api/auth/password", map[string]any{"current": "faux", "password": "un autre mot de passe solide"}); c != 400 {
		t.Errorf("mot de passe actuel faux : %d", c)
	}
	if c, _ := call("", "POST", "/api/auth/login", map[string]any{"email": "sso@test-sso.fr", "password": "un nouveau mot de passe solide"}); c != 200 {
		t.Errorf("connexion avec le nouveau mot de passe : %d", c)
	}
	if c, _ := call(tok, "DELETE", "/api/auth/account", map[string]any{"password": "faux"}); c != 400 {
		t.Errorf("suppression avec un mauvais mot de passe : %d", c)
	}
	if c, _ := call(tok, "DELETE", "/api/auth/account", map[string]any{"password": "un nouveau mot de passe solide"}); c != 204 {
		t.Fatalf("suppression : %d", c)
	}
	if c, _ := call(tok, "GET", "/api/auth/me", nil); c != 401 {
		t.Errorf("session d'un compte supprimé : %d, attendu 401", c)
	}
	if c, _ := call("", "GET", "/api/auth/account", nil); c != 403 {
		t.Errorf("compte d'un visiteur : %d, attendu 403", c)
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
