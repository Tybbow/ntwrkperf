// Package mailtest : un faux serveur SMTP pour les tests (sans chiffrement ni authentification), qui garde les
// mails reçus au lieu de les envoyer.
package mailtest

import (
	"io"
	"mime/quotedprintable"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type Msg struct {
	From string
	To   []string
	Data string // mail complet, tel que reçu
}

// Header : valeur brute d'un en-tête du mail.
func (m Msg) Header(name string) string {
	head, _, _ := strings.Cut(m.Data, "\r\n\r\n")
	for _, l := range strings.Split(head, "\r\n") {
		if k, v, ok := strings.Cut(l, ": "); ok && strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

// Body : le texte du mail, décodé.
func (m Msg) Body() string {
	_, body, _ := strings.Cut(m.Data, "\r\n\r\n")
	b, _ := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body)))
	return strings.TrimSuffix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
}

type Server struct {
	Host string
	Port int
	// RejectRcpt : code renvoyé à RCPT TO (0 = accepté), pour simuler un refus.
	RejectRcpt int

	mu       sync.Mutex
	msgs     []Msg
	ln       net.Listener
	reject   int    // voir RejectOnly
	rejected string // voir RejectOnly
}

// RejectOnly refuse cette seule adresse avec ce code à RCPT TO (code 0 : plus aucun refus), les autres sont acceptées.
func (s *Server) RejectOnly(addr string, code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rejected, s.reject = addr, code
}

// Start lance le serveur ; il s'arrête à la fin du test.
func Start(t testing.TB) *Server {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	p, _ := strconv.Atoi(port)
	s := &Server{Host: host, Port: p, ln: ln}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

// Messages : les mails reçus jusqu'ici.
func (s *Server) Messages() []Msg {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Msg(nil), s.msgs...)
}

func (s *Server) serve(c net.Conn) {
	defer c.Close()
	tp := textproto.NewConn(c)
	_ = tp.PrintfLine("220 mailtest ESMTP")
	var cur Msg
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		cmd := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			_ = tp.PrintfLine("250 mailtest")
		case strings.HasPrefix(cmd, "MAIL FROM:"):
			cur = Msg{From: strings.Trim(line[10:], "<> ")}
			_ = tp.PrintfLine("250 OK")
		case strings.HasPrefix(cmd, "RCPT TO:"):
			if s.RejectRcpt != 0 {
				_ = tp.PrintfLine("%d adresse refusée", s.RejectRcpt)
				continue
			}
			s.mu.Lock()
			code, addr := s.reject, s.rejected
			s.mu.Unlock()
			if code != 0 && strings.Trim(line[8:], "<> ") == addr {
				_ = tp.PrintfLine("%d adresse refusée pour l'instant", code)
				continue
			}
			cur.To = append(cur.To, strings.Trim(line[8:], "<> "))
			_ = tp.PrintfLine("250 OK")
		case cmd == "DATA":
			_ = tp.PrintfLine("354 envoyez")
			data, err := tp.ReadDotBytes()
			if err != nil {
				return
			}
			cur.Data = strings.ReplaceAll(string(data), "\n", "\r\n")
			s.mu.Lock()
			s.msgs = append(s.msgs, cur)
			s.mu.Unlock()
			_ = tp.PrintfLine("250 reçu")
		case cmd == "QUIT":
			_ = tp.PrintfLine("221 au revoir")
			return
		default: // RSET, NOOP…
			_ = tp.PrintfLine("250 OK")
		}
	}
}
