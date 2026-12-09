// tl — token-lean command runner for LLM coding agents.
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/josinaldojr/tokenlean/internal/filter"
	"github.com/josinaldojr/tokenlean/internal/store"
)

const usage = `tl — economize tokens em saídas de comandos

  tl run [--raw] [--fresh] -- <cmd> [args]  executa e devolve saída compacta
  tl outline <arquivo>...                   mapa de símbolos com linhas (sem ler o corpo)
  tl read <arq> [--symbol N] [--lines a-b]  lê só o trecho pedido
  tl audit [--last N|--all|--everything]    mede o uso real nos transcripts do Claude Code
  tl context [--project]                    audita o contexto fixo (skills, CLAUDE.md, MCP)
  tl snapshot                               salva uma foto (audit + context + stats)
  tl compare [--since data|foto]            compara sessões antes x depois da foto
  tl doctor                                 verifica a instalação (PATH, hooks, skill, uso)
  tl bench [--json]                         benchmark determinístico: tokens cru x lean + retenção
  tl stats                                  economia acumulada
  tl hook                                   hook PreToolUse do Claude Code (stdin JSON)

  --raw    sem filtro (passa a saída inteira)
  --fresh  ignora a deduplicação de saída repetida`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	switch os.Args[1] {
	case "run":
		os.Exit(run(os.Args[2:]))
	case "outline":
		os.Exit(cmdOutline(os.Args[2:]))
	case "read":
		os.Exit(cmdRead(os.Args[2:]))
	case "audit":
		os.Exit(cmdAudit(os.Args[2:]))
	case "context":
		os.Exit(cmdContext(os.Args[2:]))
	case "compare":
		os.Exit(cmdCompare(os.Args[2:]))
	case "snapshot":
		os.Exit(cmdSnapshot())
	case "bench":
		os.Exit(cmdBench(os.Args[2:]))
	case "doctor":
		os.Exit(cmdDoctor())
	case "stats":
		stats()
	case "hook":
		hook()
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
}

func run(a []string) int {
	raw, fresh := false, os.Getenv("TL_FRESH") != ""
	for len(a) > 0 && strings.HasPrefix(a[0], "--") && a[0] != "--" {
		switch a[0] {
		case "--raw":
			raw = true
		case "--fresh":
			fresh = true
		}
		a = a[1:]
	}
	if len(a) > 0 && a[0] == "--" {
		a = a[1:]
	}
	if len(a) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	args := a
	if !raw {
		args = filter.Rewrite(a)
	}
	var buf bytes.Buffer
	c := exec.Command(args[0], args[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, &buf, &buf
	err := c.Run()
	exit := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exit = ee.ExitCode()
		} else {
			fmt.Fprintln(os.Stderr, "tl:", err)
			return 127
		}
	}
	rawOut := buf.String()
	cmdline := strings.Join(a, " ")
	ev := store.Event{TS: time.Now(), Cmd: cmdline, RawTok: store.Tokens(rawOut), ExitCode: exit}

	if raw {
		io.WriteString(os.Stdout, rawOut)
		ev.OutTok = ev.RawTok
		store.Record(ev)
		return exit
	}

	cwd, _ := os.Getwd()
	key := store.Hash(cwd + "\x00" + cmdline)
	h := store.Hash(rawOut)
	if !fresh && len(rawOut) > 200 { // dedup message costs ~25 tokens; not worth it for tiny output
		if same, age, ex := store.Seen(key, h, 10*time.Minute); same {
			msg := fmt.Sprintf("[tl] saída idêntica à execução de %ds atrás (exit %d). Use --fresh para forçar.\n", int(age.Seconds()), ex)
			io.WriteString(os.Stdout, msg)
			ev.OutTok, ev.Dedup = store.Tokens(msg), true
			store.Record(ev)
			return exit
		}
	}
	store.MarkSeen(key, h, exit)

	r := filter.Apply(args, rawOut, exit)
	out := r.Text
	if r.Truncated {
		out += fmt.Sprintf("\n[tl] saída completa: %s", store.Tee(h, rawOut))
	}
	if out != "" {
		fmt.Println(out)
	}
	ev.OutTok = store.Tokens(out)
	store.Record(ev)
	return exit
}

func stats() {
	evs := store.Events()
	if len(evs) == 0 {
		fmt.Println("sem dados ainda")
		return
	}
	type agg struct{ n, raw, out int }
	by := map[string]*agg{}
	var tot agg
	for _, e := range evs {
		k := e.Cmd
		if f := strings.Fields(k); len(f) >= 2 {
			k = f[0] + " " + f[1]
		}
		if by[k] == nil {
			by[k] = &agg{}
		}
		by[k].n++
		by[k].raw += e.RawTok
		by[k].out += e.OutTok
		tot.n++
		tot.raw += e.RawTok
		tot.out += e.OutTok
	}
	keys := make([]string, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		si, sj := by[keys[i]].raw-by[keys[i]].out, by[keys[j]].raw-by[keys[j]].out
		return si > sj || (si == sj && keys[i] < keys[j])
	})
	fmt.Printf("%-28s %5s %9s %9s %6s\n", "comando", "runs", "bruto", "enviado", "econ.")
	for _, k := range keys {
		a := by[k]
		fmt.Printf("%-28s %5d %9d %9d %5.0f%%\n", k, a.n, a.raw, a.out, pct(a.raw, a.out))
	}
	fmt.Printf("%-28s %5d %9d %9d %5.0f%%\n(tokens estimados: bytes/4)\n", "TOTAL", tot.n, tot.raw, tot.out, pct(tot.raw, tot.out))
}

func pct(raw, out int) float64 {
	if raw == 0 {
		return 0
	}
	return 100 * float64(raw-out) / float64(raw)
}
