package probe

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"monitoring/internal/redact"
)

// Une page gardée tient dans un seul bloc compressé en gzip, écrit comme une réponse HTTP :
//
//	HTTP/2.0 503
//	Content-Type: text/html
//	...
//	(ligne vide)
//	le corps de la page
//
// Les valeurs d'en-tête n'ont jamais de saut de ligne : la première ligne vide sépare l'un de l'autre.

// maxTraceRaw borne ce que la lecture accepte de décompresser (la page, plafonnée à traceCap, et ses en-têtes).
const maxTraceRaw = traceCap + 256<<10

// TraceView : une page gardée, telle que l'interface la lit.
type TraceView struct {
	Proto       string   `json:"proto"`
	StatusCode  int      `json:"status_code"`
	ContentType string   `json:"content_type"`
	Headers     []Header `json:"headers"`
	Truncated   bool     `json:"truncated"` // la page était plus longue que ce qui est gardé
	SizeBytes   int      `json:"size_bytes"`
	Body        []byte   `json:"body"` // en base64 dans le JSON : la page peut ne pas être du texte, ou être en ISO-8859-1
}

// EncodeTrace compresse une page pour la base. Retourne le bloc et la taille avant compression.
func EncodeTrace(t Trace) (data []byte, rawSize int, err error) {
	var raw bytes.Buffer
	fmt.Fprintf(&raw, "%s %d\n", t.Proto, t.Status)
	for _, h := range t.Headers {
		fmt.Fprintf(&raw, "%s: %s\n", h.Name, h.Value)
	}
	raw.WriteByte('\n')
	raw.Write(t.Body)
	rawSize = raw.Len()

	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	if _, err = zw.Write(raw.Bytes()); err == nil {
		err = zw.Close()
	}
	return out.Bytes(), rawSize, err
}

// DecodeTrace relit un bloc écrit par EncodeTrace. Les en-têtes d'une page gardée avant leur masquage sont masqués ici.
func DecodeTrace(data []byte, truncated bool) (TraceView, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return TraceView{}, err
	}
	raw, err := io.ReadAll(io.LimitReader(zr, maxTraceRaw))
	if err != nil {
		return TraceView{}, err
	}
	head, body, found := bytes.Cut(raw, []byte("\n\n"))
	if !found {
		return TraceView{}, errors.New("page conservée illisible")
	}
	lines := strings.Split(string(head), "\n")
	v := TraceView{Headers: []Header{}, Truncated: truncated, SizeBytes: len(raw), Body: body}
	if proto, code, ok := strings.Cut(lines[0], " "); ok {
		v.Proto = proto
		v.StatusCode, _ = strconv.Atoi(code)
	}
	for _, l := range lines[1:] {
		if name, value, ok := strings.Cut(l, ": "); ok {
			v.Headers = append(v.Headers, Header{Name: name, Value: redact.Header(name, value)})
			if strings.EqualFold(name, "Content-Type") {
				v.ContentType = value
			}
		}
	}
	return v, nil
}
