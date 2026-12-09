package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/josinaldojr/tokenlean/internal/audit"
	"github.com/josinaldojr/tokenlean/internal/store"
)

type check struct{ level, name, detail string }

type installRecord struct {
	Repo        string `json:"repo"`
	Exe         string `json:"exe"`
	Skill       string `json:"skill"`
	InstalledAt string `json:"installedAt"`
}

// hasTLHook reports whether settings define a PreToolUse hook running `tl hook` for the given matcher.
func hasTLHook(settings map[string]any, matcher string) bool {
	hooks, _ := settings["hooks"].(map[string]any)
	pre, _ := hooks["PreToolUse"].([]any)
	for _, e := range pre {
		em, _ := e.(map[string]any)
		if em["matcher"] != matcher {
			continue
		}
		hs, _ := em["hooks"].([]any)
		for _, h := range hs {
			if hm, _ := h.(map[string]any); hm != nil && hm["command"] == "tl hook" {
				return true
			}
		}
	}
	return false
}

// newestSource returns the most recently modified source file of the repo (code, skill, hook config).
func newestSource(repo string) (string, time.Time) {
	var best string
	var bt time.Time
	_ = filepath.WalkDir(repo, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if n := d.Name(); n == ".git" || n == ".tmp-home" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".go" || ext == ".mod" || filepath.Base(p) == "SKILL.md" {
			if info, err := d.Info(); err == nil && info.ModTime().After(bt) {
				best, bt = p, info.ModTime()
			}
		}
		return nil
	})
	return best, bt
}

func cmdDoctor() int {
	var cs []check
	add := func(level, name, detail string) { cs = append(cs, check{level, name, detail}) }
	home, _ := os.UserHomeDir()

	// installation record written by install.ps1
	var rec installRecord
	haveRec := false
	if b, err := os.ReadFile(filepath.Join(store.Dir(), "install.json")); err == nil {
		b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
		haveRec = json.Unmarshal(b, &rec) == nil && rec.Repo != ""
	}
	installedAt, _ := time.Parse(time.RFC3339Nano, rec.InstalledAt)

	// 1. binary on PATH is this binary
	self, _ := os.Executable()
	pathExe, err := exec.LookPath("tl")
	switch {
	case err != nil:
		add("fail", "tl no PATH", "não encontrado. Rode .\\install.ps1 e confirme que ~\\.local\\bin está no PATH.")
	default:
		a, e1 := os.Stat(pathExe)
		b, e2 := os.Stat(self)
		if e1 == nil && e2 == nil && os.SameFile(a, b) {
			add("ok", "tl no PATH", pathExe)
		} else {
			add("warn", "tl no PATH", fmt.Sprintf("o tl do PATH (%s) não é este binário (%s)", pathExe, self))
		}
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		rev, mod := "", ""
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if len(s.Value) >= 7 {
					rev = s.Value[:7]
				}
			case "vcs.modified":
				if s.Value == "true" {
					mod = " (com alterações não commitadas)"
				}
			}
		}
		if rev == "" {
			rev = "sem info de git"
		}
		add("info", "build", fmt.Sprintf("%s · %s%s", bi.GoVersion, rev, mod))
	}

	// 2. binary/skill up to date with the repo
	if !haveRec {
		add("warn", "instalação", "sem ~\\.tokenlean\\install.json: rode .\\install.ps1 uma vez para o doctor detectar versões desatualizadas.")
	} else {
		if f, t := newestSource(rec.Repo); f != "" {
			if info, err := os.Stat(pathExeOr(pathExe, self)); err == nil && t.After(info.ModTime().Add(2*time.Second)) {
				add("warn", "versão instalada", fmt.Sprintf("%s é mais novo que o binário instalado: rode .\\install.ps1", filepath.Base(f)))
			} else {
				add("ok", "versão instalada", "binário é mais novo que o código-fonte do repositório")
			}
		} else {
			add("warn", "versão instalada", "repositório "+rec.Repo+" não encontrado")
		}
	}

	// 3. hooks registered
	settingsPath := filepath.Join(home, ".claude", "settings.json")
	var settings map[string]any
	if b, err := os.ReadFile(settingsPath); err != nil {
		add("fail", "hooks", "settings.json não encontrado em "+settingsPath)
	} else if json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &settings) != nil {
		add("fail", "hooks", "settings.json inválido")
	} else {
		var missing []string
		for _, m := range []string{"Bash", "Read"} {
			if !hasTLHook(settings, m) {
				missing = append(missing, m)
			}
		}
		switch {
		case len(missing) > 0:
			add("fail", "hooks", "faltando no settings.json: "+strings.Join(missing, ", ")+" (rode .\\install.ps1)")
		case settings["disableAllHooks"] == true:
			add("fail", "hooks", "registrados, mas disableAllHooks=true desliga todos")
		default:
			add("ok", "hooks", "PreToolUse Bash e Read -> tl hook")
		}
	}

	// 4. the hook command actually works as Claude Code would run it
	if err == nil {
		cmd := exec.Command(pathExe, "hook")
		cmd.Stdin = strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"git status"}}`)
		out, runErr := cmd.Output()
		if runErr == nil && strings.Contains(string(out), "tl run -- git status") {
			add("ok", "hook responde", "Bash 'git status' é reescrito para tl run")
		} else {
			add("fail", "hook responde", "`tl hook` não devolveu a reescrita esperada")
		}
	}

	// 5. skill installed and current
	skillPath := filepath.Join(home, ".claude", "skills", "tokenlean", "SKILL.md")
	if got, err := os.ReadFile(skillPath); err != nil {
		add("fail", "skill", "não instalada em "+skillPath)
	} else if haveRec {
		if want, err := os.ReadFile(filepath.Join(rec.Repo, "skill", "tokenlean", "SKILL.md")); err == nil && !bytes.Equal(got, want) {
			add("warn", "skill", "difere da versão do repositório: rode .\\install.ps1")
		} else {
			add("ok", "skill", skillPath)
		}
	} else {
		add("ok", "skill", skillPath)
	}

	// 6. metrics being recorded
	evs := store.Events()
	if len(evs) == 0 {
		add("warn", "uso registrado", "nenhuma execução em metrics.jsonl: o tl ainda não foi acionado (hooks só valem em sessões abertas depois da instalação).")
	} else {
		last := evs[len(evs)-1].TS
		day, guards := 0, 0
		for _, e := range evs {
			if time.Since(e.TS) < 24*time.Hour {
				day++
			}
			if e.Cmd == "read-guard" {
				guards++
			}
		}
		add("ok", "uso registrado", fmt.Sprintf("%d execuções (%d nas últimas 24h, %d bloqueios de Read); última em %s", len(evs), day, guards, last.Local().Format("2006-01-02 15:04")))
	}

	// 7. evidence from real sessions: did the Read guard fire in a Claude Code transcript?
	since := installedAt
	if since.IsZero() {
		since = time.Now().Add(-7 * 24 * time.Hour)
	}
	files, _ := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", "*.jsonl"))
	sessions, hits := 0, 0
	for _, f := range files {
		if audit.StartTime(f).Before(since) {
			continue
		}
		sessions++
		if fh, err := os.Open(f); err == nil {
			hits += audit.CountGuardHits(fh)
			fh.Close()
		}
	}
	switch {
	case sessions == 0:
		add("warn", "evidência em sessões", "nenhuma sessão iniciada depois da instalação: abra uma sessão nova e peça para ler um arquivo grande.")
	case hits == 0:
		add("info", "evidência em sessões", fmt.Sprintf("%d sessões desde a instalação, nenhum bloqueio de Read ainda (normal se nenhum arquivo grande foi lido inteiro).", sessions))
	default:
		add("ok", "evidência em sessões", fmt.Sprintf("o bloqueio de Read disparou %d vez(es) em %d sessões reais: o hook está ativo no Claude Code", hits, sessions))
	}

	// report
	icon := map[string]string{"ok": "OK   ", "warn": "AVISO", "fail": "FALHA", "info": "info "}
	nfail, nwarn := 0, 0
	for _, c := range cs {
		fmt.Printf("%s  %-22s %s\n", icon[c.level], c.name, c.detail)
		switch c.level {
		case "fail":
			nfail++
		case "warn":
			nwarn++
		}
	}
	fmt.Printf("\n%d falha(s), %d aviso(s)\n", nfail, nwarn)
	if nfail > 0 {
		return 1
	}
	return 0
}

func pathExeOr(p, fallback string) string {
	if p != "" {
		return p
	}
	return fallback
}
