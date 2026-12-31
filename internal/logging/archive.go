package logging

import (
	"archive/zip"
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Archive écrit dans w un zip des fichiers de journaux de dir (courants et tournés), anonymisés si anon n'est pas nil, avec un
// fichier LISEZMOI.txt qui dit d'où vient l'archive. version : la version de l'application. hidden : les hôtes à retirer dans
// tous les cas (nil : aucun).
func Archive(w io.Writer, dir, version string, hidden *Hidden, anon *Anonymizer) error {
	zw := zip.NewWriter(w)
	files := listFiles(dir)
	for _, f := range files {
		src, err := os.Open(filepath.Join(dir, f.Name))
		if err != nil {
			continue
		}
		hdr := &zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: f.ModTime}
		dst, err := zw.CreateHeader(hdr)
		if err != nil {
			src.Close()
			return err
		}
		if anon == nil && hidden == nil {
			_, err = io.Copy(dst, src)
		} else {
			err = copyLines(dst, src, hidden, anon)
		}
		src.Close()
		if err != nil {
			return err
		}
	}
	readme, err := zw.Create("LISEZMOI.txt")
	if err != nil {
		return err
	}
	mode := "Les domaines, URL, adresses IP, serveurs DNS et adresses mail sont remplacés par des repères (domaine-001, ip-002…) : la même valeur porte le même repère dans tous les fichiers. L'anonymisation est faite au mieux : relisez avant d'envoyer."
	if anon == nil {
		mode = "Ces journaux ne sont pas anonymisés : les fichiers écrits avant la version 2.6.9 peuvent contenir les noms de domaine, les URL et les adresses IP de votre installation."
	}
	fmt.Fprintf(readme, "Journaux de ntwrkperf %s\nArchive créée le %s\nFichiers : %d\n\n%s\n", version, time.Now().Format("02/01/2006 15:04:05 MST"), len(files), mode)
	return zw.Close()
}

func copyLines(dst io.Writer, src io.Reader, hidden *Hidden, anon *Anonymizer) error {
	sc := bufio.NewScanner(src)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	bw := bufio.NewWriter(dst)
	for sc.Scan() {
		if _, err := bw.WriteString(cleanLine(sc.Text(), hidden, anon) + "\n"); err != nil {
			return err
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return bw.Flush()
}

// cleanLine : la ligne sans les hôtes retirés, puis anonymisée si anon n'est pas nil.
func cleanLine(line string, hidden *Hidden, anon *Anonymizer) string {
	line = hidden.Line(line)
	if anon != nil {
		line = anon.Line(line)
	}
	return line
}

// Preview : les n dernières lignes du fichier le plus récent, anonymisées si anon n'est pas nil (pour relire avant de télécharger).
func Preview(dir string, hidden *Hidden, anon *Anonymizer, n int) []string {
	files := listFiles(dir)
	var current []FileInfo
	for _, f := range files {
		if strings.HasSuffix(f.Name, ".log") {
			current = append(current, f)
		}
	}
	if len(current) == 0 {
		return []string{}
	}
	newest := current[len(current)-1]
	b, err := os.ReadFile(filepath.Join(dir, newest.Name))
	if err != nil {
		return []string{}
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	for i, l := range lines {
		lines[i] = cleanLine(l, hidden, anon)
	}
	return lines
}
