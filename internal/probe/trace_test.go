package probe

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTraceRoundTrip(t *testing.T) {
	in := Trace{
		Proto: "HTTP/2.0", Status: 503, Truncated: false,
		Headers: []Header{{"Content-Type", "text/html; charset=iso-8859-1"}, {"Retry-After", "120"}},
		Body:    []byte("<h1>Maintenance en cours</h1>\n\n<p>Revenez à 18 h\xe9</p>"), // saut de ligne double et octet non UTF-8 dans le corps
	}
	data, raw, err := EncodeTrace(in)
	if err != nil {
		t.Fatal(err)
	}
	if raw <= len(in.Body) {
		t.Errorf("taille avant compression = %d, attendu plus que le corps seul (%d)", raw, len(in.Body))
	}
	out, err := DecodeTrace(data, true)
	if err != nil {
		t.Fatal(err)
	}
	if out.Proto != "HTTP/2.0" || out.StatusCode != 503 || out.ContentType != "text/html; charset=iso-8859-1" || !out.Truncated {
		t.Errorf("en-tête relu de travers : %+v", out)
	}
	if len(out.Headers) != 2 || out.Headers[1].Name != "Retry-After" || out.Headers[1].Value != "120" {
		t.Errorf("en-têtes relus de travers : %+v", out.Headers)
	}
	if !bytes.Equal(out.Body, in.Body) {
		t.Errorf("corps relu de travers : %q", out.Body)
	}
	if _, err := DecodeTrace([]byte("pas du gzip"), false); err == nil {
		t.Error("un bloc qui n'est pas du gzip doit être refusé")
	}
}

// Une page se garde sans que la mémoire suive la taille de la réponse : au-delà de traceCap, le corps est coupé et
// la réponse est signalée tronquée, alors que la taille mesurée reste celle de la réponse entière.
func TestRunTraceKeepsPage(t *testing.T) {
	big := strings.Repeat("x", traceCap+5000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/maintenance":
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "secret-de-session"})
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(503)
			w.Write([]byte("<h1>Maintenance</h1>"))
		case "/big":
			w.Write([]byte(big))
		}
	}))
	defer srv.Close()

	c, page := RunTrace(context.Background(), monitor(srv.URL+"/maintenance"))
	if c.Success || c.StatusCode != 503 {
		t.Fatalf("attendu un échec 503, obtenu %+v", c)
	}
	if page.Status != 503 || string(page.Body) != "<h1>Maintenance</h1>" || page.Truncated || page.Proto == "" {
		t.Errorf("page gardée de travers : %+v", page)
	}
	for _, h := range page.Headers {
		if strings.Contains(h.Value, "secret-de-session") {
			t.Errorf("la valeur du cookie ne doit pas être gardée : %s: %s", h.Name, h.Value)
		}
	}
	var cookie string
	for _, h := range page.Headers {
		if h.Name == "Set-Cookie" {
			cookie = h.Value
		}
	}
	if !strings.HasPrefix(cookie, "session=") {
		t.Errorf("le nom du cookie doit rester : %q", cookie)
	}

	c, page = RunTrace(context.Background(), monitor(srv.URL+"/big"))
	if !c.Success || c.SizeBytes != int64(len(big)) {
		t.Errorf("taille mesurée = %d, attendu %d (la mesure ne dépend pas de ce qui est gardé)", c.SizeBytes, len(big))
	}
	if len(page.Body) != traceCap || !page.Truncated {
		t.Errorf("page de %d octets, tronquée = %v : attendu %d et vrai", len(page.Body), page.Truncated, traceCap)
	}

	// Une vérification du corps lit déjà la page en entier : le résultat gardé est le même.
	m := monitor(srv.URL + "/big")
	m.ExpectedBody = "x"
	if _, page = RunTrace(context.Background(), m); len(page.Body) != traceCap || !page.Truncated {
		t.Errorf("avec vérification du corps : %d octets, tronquée = %v", len(page.Body), page.Truncated)
	}

	// Une lecture plafonnée (max_body_bytes) sous la taille de la page : la page gardée est dite coupée, avec ou sans
	// vérification du corps ; à la taille exacte, elle est entière.
	for _, max := range []int64{4, 20, 21} {
		for _, check := range []bool{false, true} {
			m := monitor(srv.URL + "/maintenance") // 20 octets
			m.MaxBodyBytes = max
			if check {
				m.ExpectedBody = "<h1>"
			}
			_, page := RunTrace(context.Background(), m)
			if want := max < 20; page.Truncated != want || int64(len(page.Body)) != min(max, 20) {
				t.Errorf("plafond %d, vérification %v : %d octets, tronquée = %v", max, check, len(page.Body), page.Truncated)
			}
		}
	}
}

func TestRunTraceNoResponse(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // plus personne n'écoute
	c, page := RunTrace(context.Background(), monitor(url))
	if c.Success || page.Status != 0 || len(page.Body) != 0 {
		t.Errorf("sans réponse, aucune page : %+v %+v", c, page)
	}
}
