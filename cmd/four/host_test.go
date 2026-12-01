package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHostLoad(t *testing.T) {
	oldHome, oldProc := home, procDir
	defer func() { home, procDir = oldHome, oldProc }()
	home, procDir = t.TempDir(), t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(procDir, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write("meminfo", "MemTotal:        8000000 kB\nMemFree:          100000 kB\nMemAvailable:    2000000 kB\n")
	if p, ok := memUsed(); !ok || p != 75 {
		t.Errorf("RAM : %v %v", p, ok)
	}
	write("meminfo", "MemTotal:        8000000 kB\n")
	if _, ok := memUsed(); ok {
		t.Error("sans MemAvailable, pas de RAM")
	}

	// user nice system idle iowait irq softirq steal guest guest_nice
	write("stat", "cpu  100 0 100 700 100 0 0 0 50 0\ncpu0 1 2 3 4\n")
	if b, tot, ok := cpuTimes(); !ok || b != 200 || tot != 1000 {
		t.Errorf("cpuTimes : %d %d %v", b, tot, ok)
	}
	// Mesure précédente vieille de 5 s : 300 ticks occupés sur 1000.
	saveCPU(cpuSample{Busy: 200, Total: 1000, At: time.Now().Add(-5 * time.Second), Pct: 1})
	write("stat", "cpu  250 0 250 1300 200 0 0 0 0 0\n")
	if p, ok := cpuLoad(); !ok || p != 30 {
		t.Errorf("CPU : %v %v", p, ok)
	}
	// Une mesure de moins de 2 s sert telle quelle.
	write("stat", "cpu  9999 0 0 1 0 0 0 0 0 0\n")
	if p, ok := cpuLoad(); !ok || p != 30 {
		t.Errorf("CPU en cache : %v %v", p, ok)
	}

	s := hostStatus(Host{CPU: 12.4, RAM: 90, HasCPU: true, HasRAM: true})
	if !strings.Contains(s, "CPU #[fg="+cAcc+"]12 %") || !strings.Contains(s, "RAM #[fg="+cErr+"]90 %") {
		t.Errorf("ligne d'état : %q", s)
	}
	if hostStatus(Host{}) != "" {
		t.Error("sans chiffres, rien")
	}
}
