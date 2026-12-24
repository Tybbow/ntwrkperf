package logging

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Controller : les journaux d'un processus. Il décide du niveau, écrit chaque ligne sur la sortie d'erreur (docker logs) et, quand
// un dossier est donné, dans les fichiers (voir Config).
type Controller struct {
	service string
	dir     string
	cfg     atomic.Pointer[Config]
	level   slog.LevelVar
	stderr  io.Writer
	errMu   sync.Mutex // une ligne à la fois sur la sortie d'erreur
	sink    *sink

	reported atomic.Uint64 // lignes perdues déjà annoncées
	lastLost atomic.Int64  // dernière annonce (UnixNano)
}

// New crée le contrôleur d'un service (ServiceAPI, ServiceWorker). dir : le dossier des fichiers de journaux (LOG_DIR), vide pour
// n'écrire que sur la sortie d'erreur.
func New(service, dir string) *Controller {
	c := &Controller{service: service, dir: dir, stderr: os.Stderr}
	d := Default()
	c.cfg.Store(&d)
	c.level.Set(slogLevel(d.Level))
	if dir != "" {
		c.sink = &sink{dir: dir, cfg: c.Config, files: map[string]*openFile{}}
		// Un avertissement sur la sortie d'erreur seulement : le fichier, lui, ne reçoit plus rien tant que l'espace manque.
		c.sink.onLow = func(low bool, free, need uint64) {
			level, msg, event := slog.LevelInfo, "espace libre des journaux revenu au-dessus du minimum : les fichiers reçoivent de nouveau les lignes", "log.disk_ok"
			if low {
				level, msg, event = slog.LevelWarn, "espace libre des journaux sous le minimum : les fichiers ne reçoivent plus rien", "log.disk_low"
			}
			if level < c.level.Level() {
				return
			}
			line := format(c.service, level, time.Now(), msg, []slog.Attr{slog.String("event", event),
				slog.Uint64("free_bytes", free), slog.Uint64("min_bytes", need)})
			c.writeStderr(line)
		}
	}
	return c
}

// Config : la configuration en vigueur.
func (c *Controller) Config() Config { return *c.cfg.Load() }

// Apply applique une configuration (déjà validée) : le niveau et les fichiers changent tout de suite.
func (c *Controller) Apply(cfg Config) {
	if cfg.Validate() != nil {
		return
	}
	old := c.cfg.Swap(&cfg)
	c.level.Set(slogLevel(cfg.Level))
	if old != nil && (old.Level != cfg.Level || old.Files != cfg.Files) {
		c.Write(c.service, slog.LevelInfo, time.Time{}, "réglage des journaux appliqué", slog.String("event", "log.config"),
			slog.String("level_from", old.Level), slog.String("level_to", cfg.Level), slog.String("files", cfg.Files))
	}
}

// Close ferme les fichiers ouverts.
func (c *Controller) Close() {
	if c.sink != nil {
		c.sink.close()
	}
}

// Handler : le slog.Handler à installer (slog.SetDefault(slog.New(c.Handler()))).
func (c *Controller) Handler() slog.Handler { return &handler{c: c} }

// handler : formate chaque ligne en texte (clé=valeur), masque les secrets, l'envoie à la sortie d'erreur et au fichier du service.
type handler struct {
	c     *Controller
	attrs []slog.Attr
}

func (h *handler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.c.level.Level() }

func (h *handler) WithAttrs(as []slog.Attr) slog.Handler {
	return &handler{c: h.c, attrs: append(slices.Clone(h.attrs), as...)}
}

func (h *handler) WithGroup(string) slog.Handler { return h }

func (h *handler) Handle(_ context.Context, r slog.Record) error {
	svc := h.c.service
	var attrs []slog.Attr
	add := func(a slog.Attr) {
		if a.Key == "service" { // « service » choisit le fichier, il n'est pas répété dans les champs
			svc = a.Value.String()
			return
		}
		attrs = append(attrs, a)
	}
	for _, a := range h.attrs {
		add(a)
	}
	r.Attrs(func(a slog.Attr) bool { add(a); return true })
	h.c.emit(svc, r.Level, r.Time, r.Message, attrs)
	return nil
}

// secretKey : un champ dont le nom évoque un secret n'est jamais écrit, quel que soit le niveau.
func secretKey(k string) bool {
	k = strings.ToLower(k)
	for _, w := range []string{"password", "passwd", "token", "secret", "key", "authorization", "cookie", "jeton", "mot_de_passe", "motdepasse"} {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

// replace : la date en UTC à la microseconde, et le nom du niveau TRACE (slog écrirait « DEBUG-4 »).
func replace(groups []string, a slog.Attr) slog.Attr {
	if len(groups) > 0 {
		return a
	}
	switch a.Key {
	case slog.TimeKey:
		if a.Value.Kind() == slog.KindTime {
			return slog.String(a.Key, a.Value.Time().UTC().Format(timeFormat))
		}
	case slog.LevelKey:
		if l, ok := a.Value.Any().(slog.Level); ok && l == SlogLevelTrace {
			return slog.String(a.Key, "TRACE")
		}
	}
	return a
}

// format écrit la ligne : date, niveau, message, service puis les champs autorisés (voir clean).
func format(service string, level slog.Level, t time.Time, msg string, attrs []slog.Attr) []byte {
	var buf bytes.Buffer
	th := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.Level(-100), ReplaceAttr: replace})
	if t.IsZero() {
		t = time.Now()
	}
	r := slog.NewRecord(t, level, message(msg), 0)
	r.AddAttrs(slog.String("service", service))
	r.AddAttrs(clean(attrs)...)
	_ = th.Handle(context.Background(), r)
	return buf.Bytes()
}

func (c *Controller) writeStderr(line []byte) {
	c.errMu.Lock()
	defer c.errMu.Unlock()
	c.stderr.Write(line)
}

// emit écrit une ligne sur la sortie d'erreur et dans le fichier du service.
func (c *Controller) emit(service string, level slog.Level, t time.Time, msg string, attrs []slog.Attr) {
	switch service {
	case ServiceAPI, ServiceWorker, ServiceWeb, ServiceDB:
	default: // le service choisit le nom du fichier : jamais une valeur libre
		service = c.service
	}
	line := format(service, level, t, msg, attrs)
	c.writeStderr(line)
	if c.sink == nil {
		return
	}
	if c.sink.write(c.Config().fileName(service), line) {
		c.reportLost()
	}
}

// lostEvery : au plus une annonce de lignes perdues par période.
const lostEvery = 30 * time.Second

// reportLost annonce, quand les fichiers reçoivent de nouveau, les lignes qu'ils ont manquées. Elles sont restées sur la
// sortie d'erreur, mais les séquences lues dans les fichiers sont incomplètes.
func (c *Controller) reportLost() {
	lost := c.sink.lost.Load()
	done := c.reported.Load()
	now := time.Now().UnixNano()
	last := c.lastLost.Load()
	if lost <= done || now-last < int64(lostEvery) || !c.lastLost.CompareAndSwap(last, now) {
		return
	}
	c.reported.Store(lost)
	if slog.LevelWarn < c.level.Level() {
		return
	}
	line := format(c.service, slog.LevelWarn, time.Time{}, "lignes absentes des fichiers de journaux : les séquences sont incomplètes",
		[]slog.Attr{slog.String("event", "log.lines_lost"), slog.Uint64("lost", lost-done)})
	c.writeStderr(line)
	c.sink.write(c.Config().fileName(c.service), line)
}

// Write écrit la ligne d'un autre service (les lignes que le serveur web envoie à l'API). Le niveau du réglage s'applique.
func (c *Controller) Write(service string, level slog.Level, t time.Time, msg string, attrs ...slog.Attr) {
	if level >= c.level.Level() {
		c.emit(service, level, t, msg, attrs)
	}
}

// Level : le niveau en vigueur (pour l'envoyer aux services qui ne lisent pas la base).
func (c *Controller) Level() slog.Level { return c.level.Level() }

// ---------- fichiers ----------

type openFile struct {
	f      *os.File
	path   string
	size   int64
	statAt time.Time // dernière lecture de la taille
}

type sink struct {
	dir      string
	cfg      func() Config
	mu       sync.Mutex
	files    map[string]*openFile
	low      atomic.Bool
	lastDisk time.Time
	onLow    func(low bool, free, need uint64) // l'espace libre passe sous le minimum, ou revient
	lost     atomic.Uint64                     // lignes qui n'ont pas pu entrer dans un fichier
}

func (s *sink) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, of := range s.files {
		of.f.Close()
	}
	s.files = map[string]*openFile{}
}

func (s *sink) open(name string) (*openFile, error) {
	if err := os.MkdirAll(s.dir, 0o750); err != nil {
		return nil, err
	}
	path := filepath.Join(s.dir, name+".log")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &openFile{f: f, path: path, size: st.Size(), statAt: time.Now()}, nil
}

// write ajoute une ligne au fichier. Une erreur d'écriture ne bloque jamais le service : la ligne est déjà sur la sortie
// d'erreur, et la perte est comptée. Retourne vrai si le fichier a reçu la ligne.
func (s *sink) write(name string, line []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.cfg()
	s.checkDisk(cfg)
	if s.low.Load() {
		s.lost.Add(1)
		return false
	}
	of := s.files[name]
	if of == nil {
		var err error
		if of, err = s.open(name); err != nil {
			s.lost.Add(1)
			return false
		}
		s.files[name] = of
	}
	max := int64(cfg.MaxSizeMB) << 20
	// Un autre processus écrit peut-être dans le même fichier, ou l'a fait tourner : la taille et le fichier sont relus à chaque
	// ligne (deux appels système, négligeables : un journal n'écrit pas des milliers de lignes par seconde).
	of = s.refresh(name, of)
	if of.size+int64(len(line)) > max {
		of = s.rotate(name, of, cfg)
	}
	n, err := of.f.Write(line)
	if err != nil {
		s.lost.Add(1)
		return false
	}
	of.size += int64(n)
	return true
}

// refresh relit la taille du fichier, et le rouvre si un autre processus l'a fait tourner.
func (s *sink) refresh(name string, of *openFile) *openFile {
	of.statAt = time.Now()
	mine, err1 := of.f.Stat()
	disk, err2 := os.Stat(of.path)
	if err1 != nil || err2 != nil || !os.SameFile(mine, disk) {
		of.f.Close()
		nf, err := s.open(name)
		if err != nil {
			delete(s.files, name)
			return &openFile{f: of.f, path: of.path, size: 0, statAt: time.Now()} // ligne perdue dans le fichier, sans conséquence
		}
		s.files[name] = nf
		return nf
	}
	of.size = disk.Size()
	return of
}

// rotate fait tourner le fichier : base.log devient base.log.1, base.log.1 devient base.log.2… le plus ancien disparaît.
// Un verrou de fichier évite que deux processus le fassent ensemble.
func (s *sink) rotate(name string, of *openFile, cfg Config) *openFile {
	lock, err := os.OpenFile(filepath.Join(s.dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o640)
	if err == nil {
		defer lock.Close()
		if lockFile(lock) == nil {
			defer unlockFile(lock)
		}
	}
	if st, err := os.Stat(of.path); err == nil && st.Size() >= int64(cfg.MaxSizeMB)<<20 { // sinon, un autre processus l'a déjà fait
		base := of.path
		_ = os.Remove(base + "." + strconv.Itoa(cfg.MaxFiles-1))
		for i := cfg.MaxFiles - 1; i >= 2; i-- {
			_ = os.Rename(base+"."+strconv.Itoa(i-1), base+"."+strconv.Itoa(i))
		}
		_ = os.Rename(base, base+".1")
	}
	of.f.Close()
	nf, err := s.open(name)
	if err != nil {
		delete(s.files, name)
		return &openFile{f: of.f, path: of.path, statAt: time.Now()}
	}
	s.files[name] = nf
	return nf
}

// checkDisk vérifie l'espace libre toutes les 30 s. En dessous du minimum, les plus vieux fichiers tournés sont supprimés ; s'il
// en manque encore, les fichiers ne reçoivent plus rien (la sortie d'erreur du processus continue).
func (s *sink) checkDisk(cfg Config) {
	if time.Since(s.lastDisk) < 30*time.Second {
		return
	}
	s.lastDisk = time.Now()
	free, total, err := statDisk(s.dir)
	if err != nil {
		s.low.Store(false)
		return
	}
	need := uint64(cfg.MinFree) << 30
	if cfg.MinFreeUnit == "percent" {
		need = total / 100 * uint64(cfg.MinFree)
	}
	for free < need {
		if !s.removeOldest() {
			break
		}
		free, _, _ = statDisk(s.dir)
	}
	low := free < need
	if was := s.low.Swap(low); was != low && s.onLow != nil {
		s.onLow(low, free, need)
	}
}

// statDisk : diskFree, remplacé dans les tests pour simuler un disque presque plein.
var statDisk = diskFree

// removeOldest supprime le plus ancien fichier tourné (jamais un fichier courant). Faux s'il n'y en a plus.
func (s *sink) removeOldest() bool {
	list := rotated(s.dir)
	if len(list) == 0 {
		return false
	}
	return os.Remove(filepath.Join(s.dir, list[0].Name)) == nil
}

// FileInfo : un fichier de journal.
type FileInfo struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modified"`
}

// listFiles : tous les fichiers de journaux du dossier (courants et tournés), du plus ancien au plus récent.
func listFiles(dir string) []FileInfo {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []FileInfo
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.Contains(n, ".log") || strings.HasPrefix(n, ".") {
			continue
		}
		if info, err := e.Info(); err == nil {
			out = append(out, FileInfo{Name: n, Size: info.Size(), ModTime: info.ModTime()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModTime.Before(out[j].ModTime) })
	return out
}

// rotated : les fichiers tournés (base.log.N), du plus ancien au plus récent.
func rotated(dir string) []FileInfo {
	var out []FileInfo
	for _, f := range listFiles(dir) {
		if !strings.HasSuffix(f.Name, ".log") {
			out = append(out, f)
		}
	}
	return out
}

// Status : l'état des fichiers, pour la page Journaux.
type Status struct {
	Dir        string     `json:"dir"` // vide : aucun dossier de journaux (LOG_DIR), tout reste sur la sortie d'erreur
	Files      []FileInfo `json:"files"`
	TotalBytes int64      `json:"total_bytes"`
	FreeBytes  uint64     `json:"free_bytes"`
	DiskBytes  uint64     `json:"disk_bytes"`
	Low        bool       `json:"low"`  // l'espace libre est sous le minimum : les fichiers ne reçoivent plus rien
	Lost       uint64     `json:"lost"` // lignes absentes des fichiers depuis le démarrage de l'API
}

func (c *Controller) Status() Status {
	st := Status{Dir: c.dir, Files: []FileInfo{}}
	if c.dir == "" {
		return st
	}
	st.Files = listFiles(c.dir)
	if st.Files == nil {
		st.Files = []FileInfo{}
	}
	for _, f := range st.Files {
		st.TotalBytes += f.Size
	}
	st.FreeBytes, st.DiskBytes, _ = diskFree(c.dir)
	if c.sink != nil {
		st.Low, st.Lost = c.sink.low.Load(), c.sink.lost.Load()
	}
	return st
}

// Dir : le dossier des journaux.
func (c *Controller) Dir() string { return c.dir }
