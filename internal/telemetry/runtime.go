package telemetry

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Process : l'identité d'un processus, pour ne jamais mêler les compteurs de deux démarrages.
type Process struct {
	Gen     string    `json:"gen"`     // tiré au hasard au démarrage
	Started time.Time `json:"started"` // UTC
}

// NewProcess : une nouvelle génération.
func NewProcess() Process {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return Process{Gen: hex.EncodeToString(b), Started: time.Now().UTC()}
}

// Resources : ce que le processus consomme. Un champ nil n'est pas mesuré (autre système que Linux, fichier illisible,
// aucune limite de conteneur) : ce n'est pas zéro.
type Resources struct {
	Goroutines   int      `json:"goroutines"`
	HeapBytes    uint64   `json:"heap_bytes"`  // mémoire des objets Go vivants (et pas encore libérés)
	SysBytes     uint64   `json:"sys_bytes"`   // mémoire obtenue du système par le moteur Go
	NumGC        uint32   `json:"num_gc"`      // ramasse-miettes depuis le démarrage
	GCPauseMs    float64  `json:"gc_pause_ms"` // pauses cumulées du ramasse-miettes
	RSSBytes     *uint64  `json:"rss_bytes"`   // mémoire résidente (Linux : /proc/self/status)
	CPUSeconds   *float64 `json:"cpu_seconds"` // temps processeur cumulé, utilisateur + système (Linux : /proc/self/stat)
	MemLimit     *uint64  `json:"mem_limit"`   // limite mémoire du conteneur (cgroup v2 memory.max), nil sans limite connue
	CPULimit     *float64 `json:"cpu_limit"`   // limite processeur du conteneur, en cœurs (cgroup v2 cpu.max)
	NumCPU       int      `json:"num_cpu"`     // processeurs visibles par le moteur Go
	GOMAXPROCS   int      `json:"gomaxprocs"`  // processeurs qu'il s'autorise à utiliser
	UptimeSecond float64  `json:"uptime_seconds"`
}

// ReadResources lit l'état du processus. Coût : quelques microsecondes (runtime.ReadMemStats arrête brièvement le monde) ;
// appelé à la publication (toutes les 15 à 60 s), jamais sur le chemin d'une mesure.
func ReadResources(p Process) Resources {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	r := Resources{
		Goroutines: runtime.NumGoroutine(), HeapBytes: ms.HeapAlloc, SysBytes: ms.Sys, NumGC: ms.NumGC,
		GCPauseMs: float64(ms.PauseTotalNs) / 1e6, NumCPU: runtime.NumCPU(), GOMAXPROCS: runtime.GOMAXPROCS(0),
		UptimeSecond: time.Since(p.Started).Seconds(),
	}
	r.RSSBytes = procRSS()
	r.CPUSeconds = procCPU()
	r.MemLimit, r.CPULimit = cgroupLimits()
	return r
}

func procRSS() *uint64 {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "VmRSS:"); ok {
			fields := strings.Fields(v)
			if len(fields) >= 1 {
				if kb, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
					b := kb * 1024
					return &b
				}
			}
		}
	}
	return nil
}

// procCPU : champs 14 et 15 de /proc/self/stat (utime, stime) en tops d'horloge. 100 tops par seconde sur Linux (USER_HZ,
// fixé par l'interface du noyau, indépendant de la fréquence interne).
func procCPU() *float64 {
	raw, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return nil
	}
	s := string(raw)
	end := strings.LastIndexByte(s, ')') // le nom du programme peut contenir des espaces
	if end < 0 {
		return nil
	}
	f := strings.Fields(s[end+1:])
	if len(f) < 13 {
		return nil
	}
	u, e1 := strconv.ParseFloat(f[11], 64)
	k, e2 := strconv.ParseFloat(f[12], 64)
	if e1 != nil || e2 != nil {
		return nil
	}
	v := (u + k) / 100
	return &v
}

func cgroupLimits() (mem *uint64, cpu *float64) {
	if raw, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		if v, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64); err == nil {
			mem = &v
		}
	}
	if raw, err := os.ReadFile("/sys/fs/cgroup/cpu.max"); err == nil {
		f := strings.Fields(string(raw))
		if len(f) == 2 && f[0] != "max" {
			q, e1 := strconv.ParseFloat(f[0], 64)
			p, e2 := strconv.ParseFloat(f[1], 64)
			if e1 == nil && e2 == nil && p > 0 {
				v := q / p
				cpu = &v
			}
		}
	}
	return mem, cpu
}
