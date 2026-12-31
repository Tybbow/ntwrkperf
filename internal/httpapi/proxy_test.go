package httpapi

import (
	"net"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
	"monitoring/internal/proxy"
	"monitoring/internal/secrets"
)

func ptr(v float64) *float64 { return &v }

// Les trois affichages d'une mesure faite par le proxy : détaillé (tel que mesuré), une phase « Proxy », ou tout dans « Connexion ».
func TestShapeProxyModes(t *testing.T) {
	c := func() model.Check { return model.Check{ConnectMs: 4, ProxyMs: 40, TLSMs: 10, ViaProxy: true} }
	got := c()
	shapeCheck(&got, db.ProxyDetailed)
	if got.ConnectMs != 4 || got.ProxyMs != 40 {
		t.Errorf("détaillé : %+v", got)
	}
	got = c()
	shapeCheck(&got, db.ProxyOne)
	if got.ConnectMs != 0 || got.ProxyMs != 44 {
		t.Errorf("proxy : %+v", got)
	}
	got = c()
	shapeCheck(&got, db.ProxyNone)
	if got.ConnectMs != 44 || got.ProxyMs != 0 {
		t.Errorf("aucun : %+v", got)
	}
	// Une mesure sans proxy n'est jamais touchée.
	direct := model.Check{ConnectMs: 7}
	shapeCheck(&direct, db.ProxyOne)
	shapeCheck(&direct, db.ProxyNone)
	if direct.ConnectMs != 7 || direct.ProxyMs != 0 {
		t.Errorf("sans proxy : %+v", direct)
	}
	// Moyennes d'une tranche : seulement quand elle contient des temps de proxy.
	b := model.Bucket{AvgConnect: ptr(4), AvgProxyMs: ptr(40)}
	shapeBucket(&b, db.ProxyOne)
	if *b.AvgConnect != 0 || *b.AvgProxyMs != 44 {
		t.Errorf("tranche, proxy : %v %v", *b.AvgConnect, *b.AvgProxyMs)
	}
	b = model.Bucket{AvgConnect: ptr(4), AvgProxyMs: ptr(40)}
	shapeBucket(&b, db.ProxyNone)
	if *b.AvgConnect != 44 || b.AvgProxyMs != nil {
		t.Errorf("tranche, aucun : %v %v", *b.AvgConnect, b.AvgProxyMs)
	}
	plain := model.Bucket{AvgConnect: ptr(4)}
	shapeBucket(&plain, db.ProxyNone)
	if *plain.AvgConnect != 4 {
		t.Errorf("tranche sans proxy : %v", *plain.AvgConnect)
	}
	// Audit métrologique (M13) : une mesure directe (connexion 1 ms) et une par le proxy (connexion 1 ms, CONNECT 80 ms).
	// Moyennes : connexion 1, proxy 40, dont 0,5 de connexion due au proxy. « Une seule phase Proxy » n'y déplace que
	// cette part : connexion 0,5, proxy 40,5, comme la moyenne des deux mesures mises en forme une à une.
	mixed := model.Bucket{AvgConnect: ptr(1), AvgProxyMs: ptr(40), PxConnect: ptr(0.5)}
	shapeBucket(&mixed, db.ProxyOne)
	if *mixed.AvgConnect != 0.5 || *mixed.AvgProxyMs != 40.5 {
		t.Errorf("population mêlée, proxy : %v %v", *mixed.AvgConnect, *mixed.AvgProxyMs)
	}
	// Les temps en maintenance, dessinés par la courbe, suivent le même affichage.
	maint := model.Bucket{Maint: &model.MaintCurve{AvgConnect: ptr(4), AvgProxyMs: ptr(40)}}
	shapeBucket(&maint, db.ProxyOne)
	if *maint.Maint.AvgConnect != 0 || *maint.Maint.AvgProxyMs != 44 {
		t.Errorf("maintenance, proxy : %v %v", *maint.Maint.AvgConnect, *maint.Maint.AvgProxyMs)
	}
}

func TestProxySettingsAPI(t *testing.T) {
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
	box, _ := secrets.New("cle-de-test-pour-le-proxy")
	store.Secrets = box
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	conn.Exec(`DELETE FROM app_settings WHERE key = 'proxy'`)
	t.Cleanup(func() { conn.Exec(`DELETE FROM app_settings WHERE key = 'proxy'`); proxy.Set(nil); forgetProxyMode() })
	forgetProxyMode()

	s := New(store, "k", "", mail.Config{})
	call := func(method, path, body string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	if code, raw := call("GET", "/api/settings/proxy", ""); code != 200 || !strings.Contains(raw, `"enabled":false`) || !strings.Contains(raw, `"display":"proxy"`) {
		t.Fatalf("réglages d'origine : %d %s", code, raw)
	}
	// Validation : adresse, affichage, identifiants dans l'adresse.
	for _, bad := range []string{
		`{"enabled":true,"url":"","display":"none"}`,
		`{"enabled":true,"url":"proxy.example:3128","display":"none"}`,
		`{"enabled":true,"url":"http://u:p@proxy.example:3128","display":"none"}`,
		`{"enabled":true,"url":"http://proxy.example:3128","display":"autre"}`,
	} {
		if code, _ := call("PUT", "/api/settings/proxy", bad); code != 400 {
			t.Errorf("%s : %d, attendu 400", bad, code)
		}
	}
	// Enregistrement : le mot de passe n'est jamais renvoyé, il est chiffré en base, et le proxy s'applique tout de suite.
	code, raw := call("PUT", "/api/settings/proxy", `{"enabled":true,"url":"http://proxy.example:3128","user":"ana","password":"S3cret!","no_proxy":"interne.example","display":"detailed"}`)
	if code != 200 || strings.Contains(raw, "S3cret") || !strings.Contains(raw, `"password_set":true`) || !strings.Contains(raw, `"active":true`) {
		t.Fatalf("enregistrement : %d %s", code, raw)
	}
	var stored string
	conn.QueryRow(`SELECT value FROM app_settings WHERE key = 'proxy'`).Scan(&stored)
	if strings.Contains(stored, "S3cret") || !strings.Contains(stored, "password_sealed") {
		t.Fatalf("mot de passe en clair en base : %s", stored)
	}
	if c := proxy.Current(); c == nil || c.User != "ana" || c.Password != "S3cret!" || c.URL.Host != "proxy.example:3128" {
		t.Fatalf("proxy appliqué : %+v", c)
	}
	if _, raw = call("GET", "/api/site", ""); !strings.Contains(raw, `"proxy_display":"detailed"`) {
		t.Fatalf("/api/site : %s", raw)
	}
	// Un mot de passe laissé vide reste celui qui est enregistré.
	if code, _ = call("PUT", "/api/settings/proxy", `{"enabled":true,"url":"http://proxy.example:3128","user":"ana","password":"","display":"none"}`); code != 200 {
		t.Fatalf("modification : %d", code)
	}
	if c := proxy.Current(); c == nil || c.Password != "S3cret!" {
		t.Fatalf("le mot de passe doit être conservé : %+v", c)
	}
	// L'essai : un faux proxy qui répond 200.
	srvAddr := startFakeProxy(t, "200 Connection established")
	if code, raw = call("POST", "/api/settings/proxy/test", `{"config":{"url":"http://`+srvAddr+`","display":"none"}}`); code != 200 || !strings.Contains(raw, `"ok":true`) {
		t.Fatalf("essai : %d %s", code, raw)
	}
	bad := startFakeProxy(t, "407 Proxy Authentication Required")
	if _, raw = call("POST", "/api/settings/proxy/test", `{"config":{"url":"http://`+bad+`","user":"x","password":"y","display":"none"}}`); !strings.Contains(raw, `"ok":false`) || !strings.Contains(raw, "refuse les identifiants") {
		t.Fatalf("essai refusé : %s", raw)
	}
	// Retour aux variables d'environnement.
	if code, raw = call("DELETE", "/api/settings/proxy", ""); code != 200 || !strings.Contains(raw, `"active":false`) {
		t.Fatalf("réinitialisation : %d %s", code, raw)
	}
	if proxy.Current() != nil {
		t.Error("le proxy de l'administration doit être retiré")
	}
}

// startFakeProxy : un serveur TCP qui répond toujours `status` à la demande CONNECT.
func startFakeProxy(t *testing.T, status string) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				c.SetDeadline(time.Now().Add(3 * time.Second))
				buf := make([]byte, 1024)
				c.Read(buf)
				c.Write([]byte("HTTP/1.1 " + status + "\r\nContent-Length: 0\r\n\r\n"))
			}()
		}
	}()
	return ln.Addr().String()
}

// Export : une colonne garde sa place d'une version à l'autre (les nouvelles s'ajoutent à la fin), la mesure suit l'affichage choisi.
func TestExportProxyColumns(t *testing.T) {
	row := exportRow(model.Check{ConnectMs: 0, ProxyMs: 44, ViaProxy: true, IP: "10.0.0.1"})
	if len(row) != len(exportHeader) || exportHeader[13] != "proxy_ms" || exportHeader[14] != "via_proxy" || row[13] != "44" || row[14] != "true" {
		t.Fatalf("export : %v / %v", exportHeader, row)
	}
	if exportSummaryHeader[15] != "proxy_ms" || len(exportSummaryRow(model.Bucket{AvgProxyMs: ptr(3)})) != len(exportSummaryHeader) {
		t.Fatal("résumés exportés")
	}
}
