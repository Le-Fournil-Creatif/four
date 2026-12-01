package main

// Charge de la machine, pour le menu et la ligne d'état de tmux : part du CPU
// occupée depuis la mesure précédente, et part de la RAM prise (hors cache que
// le noyau peut rendre, d'après MemAvailable). Tout vient de /proc.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Host struct {
	CPU, RAM       float64
	HasCPU, HasRAM bool
}

var procDir = "/proc"

func hostLoad() Host {
	var h Host
	h.CPU, h.HasCPU = cpuLoad()
	h.RAM, h.HasRAM = memUsed()
	return h
}

// cpuTimes : temps occupé et temps total de tous les cœurs, en ticks.
func cpuTimes() (busy, total uint64, ok bool) {
	b, err := os.ReadFile(filepath.Join(procDir, "stat"))
	if err != nil {
		return 0, 0, false
	}
	line, _, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return 0, 0, false
	}
	// user nice system idle iowait irq softirq steal : guest est déjà dans user.
	for i, s := range f[1:min(len(f), 9)] {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return 0, 0, false
		}
		total += n
		if i != 3 && i != 4 {
			busy += n
		}
	}
	return busy, total, true
}

type cpuSample struct {
	Busy, Total uint64
	At          time.Time
	Pct         float64
}

func cpuCache() string { return filepath.Join(stateDir(), "cpu.json") }

// cpuLoad compare à la dernière mesure, gardée en cache : chaque ligne d'état
// est un processus à part.
func cpuLoad() (float64, bool) {
	busy, total, ok := cpuTimes()
	if !ok {
		return 0, false
	}
	now := time.Now()
	var prev cpuSample
	if b, err := os.ReadFile(cpuCache()); err == nil {
		_ = json.Unmarshal(b, &prev)
	}
	age := now.Sub(prev.At)
	// Toutes les sessions redessinent leur barre en même temps : une mesure de
	// moins de 2 s sert telle quelle.
	if prev.Total > 0 && age >= 0 && age < 2*time.Second {
		return prev.Pct, true
	}
	// Pas de mesure récente (ou redémarrage) : on en prend une sur 250 ms.
	if prev.Total == 0 || age < 0 || age > time.Minute || total <= prev.Total || busy < prev.Busy {
		prev = cpuSample{Busy: busy, Total: total}
		time.Sleep(250 * time.Millisecond)
		if busy, total, ok = cpuTimes(); !ok || total <= prev.Total || busy < prev.Busy {
			return 0, false
		}
	}
	pct := min(100*float64(busy-prev.Busy)/float64(total-prev.Total), 100)
	saveCPU(cpuSample{Busy: busy, Total: total, At: time.Now(), Pct: pct})
	return pct, true
}

func saveCPU(s cpuSample) {
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	tmp := fmt.Sprintf("%s.%d.tmp", cpuCache(), os.Getpid())
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, cpuCache())
	}
}

func memUsed() (float64, bool) {
	b, err := os.ReadFile(filepath.Join(procDir, "meminfo"))
	if err != nil {
		return 0, false
	}
	var tot, avail uint64
	var hasT, hasA bool
	for _, l := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(l, ":")
		if !ok || (k != "MemTotal" && k != "MemAvailable") {
			continue
		}
		f := strings.Fields(v)
		if len(f) == 0 {
			continue
		}
		n, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			continue
		}
		if k == "MemTotal" {
			tot, hasT = n, true
		} else {
			avail, hasA = n, true
		}
	}
	if !hasT || !hasA || tot == 0 || avail > tot {
		return 0, false
	}
	return 100 * float64(tot-avail) / float64(tot), true
}

// En bas de chaque session : « CPU 12 % · RAM 62 % » (rouge à partir de 85 %).
func hostStatus(h Host) string {
	var parts []string
	if h.HasCPU {
		parts = append(parts, "#[fg="+cD+"]CPU #[fg="+usageColor(h.CPU)+"]"+itoa(int(h.CPU+0.5))+" %")
	}
	if h.HasRAM {
		parts = append(parts, "#[fg="+cD+"]RAM #[fg="+usageColor(h.RAM)+"]"+itoa(int(h.RAM+0.5))+" %")
	}
	if len(parts) == 0 {
		return ""
	}
	return "#[bg=" + cBar2Bg + "] " + strings.Join(parts, "#[fg="+cDD+"] · ") + " #[default]"
}

// En haut du menu.
func hostSegs(h Host) []seg {
	return append(append(usageNum("CPU", h.CPU, h.HasCPU), Sp(2)), usageNum("RAM", h.RAM, h.HasRAM)...)
}
