package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/josinaldojr/tokenlean/internal/filter"
	"github.com/josinaldojr/tokenlean/internal/outline"
	"github.com/josinaldojr/tokenlean/internal/store"
)

var wrap = map[string]bool{"git": true, "go": true, "npm": true, "pnpm": true, "yarn": true, "pytest": true, "cargo": true, "dotnet": true, "jest": true, "vitest": true, "tsc": true, "eslint": true, "docker": true, "npx": true}

type hookInput struct {
	ToolName  string `json:"tool_name"`
	SessionID string `json:"session_id"`
	ToolInput struct {
		Command  string          `json:"command"`
		FilePath string          `json:"file_path"`
		Offset   json.RawMessage `json:"offset"`
		Limit    json.RawMessage `json:"limit"`
	} `json:"tool_input"`
}

// hook is the PreToolUse entry point: Bash commands are routed through `tl run`,
// and whole-file Reads of large files are answered with an outline instead.
func hook() {
	var in hookInput
	if json.NewDecoder(os.Stdin).Decode(&in) != nil {
		return
	}
	switch in.ToolName {
	case "Bash":
		hookBash(in)
	case "Read":
		hookRead(in)
	}
}

func hookBash(in hookInput) {
	cmd := strings.TrimSpace(in.ToolInput.Command)
	f := strings.Fields(cmd)
	if len(f) == 0 || !wrap[f[0]] || !filter.IsSimple(cmd) {
		return
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PreToolUse",
		"updatedInput":  map[string]any{"command": "tl run -- " + cmd},
	}})
}

func readMaxLines() int {
	if n, err := strconv.Atoi(os.Getenv("TL_READ_MAX_LINES")); err == nil && n > 0 {
		return n
	}
	return 250
}

// hookRead denies a whole-file Read of a large, outline-able file once, handing the agent the
// outline right in the denial. Repeating the same Read within 10 minutes is allowed (escape hatch),
// as is any Read with offset/limit, so editing flows that need a prior Read never deadlock.
func hookRead(in hookInput) {
	if os.Getenv("TL_NO_READ_GUARD") != "" {
		return
	}
	p := in.ToolInput.FilePath
	if p == "" || len(in.ToolInput.Offset) > 0 || len(in.ToolInput.Limit) > 0 {
		return
	}
	src, lines, err := load(p)
	if err != nil || len(lines) <= readMaxLines() {
		return
	}
	syms, ok := outline.Parse(p, src)
	if !ok {
		return
	}
	outline.TrimEnds(syms, lines)

	key := store.Hash("readguard\x00" + in.SessionID + "\x00" + filepath.Clean(p))
	if again, _, _ := store.Seen(key, "1", 10*time.Minute); again {
		// Second attempt: the agent insists. Allow it, and record the real cost so `tl stats` stays honest.
		store.Record(store.Event{TS: time.Now(), Cmd: "read-guard", RawTok: 0, OutTok: store.Tokens(string(src))})
		return
	}
	store.MarkSeen(key, "1", 0)

	o := outline.Render(p, syms, len(lines))
	reason := fmt.Sprintf(`[tl] %s tem %d linhas; leitura inteira bloqueada para poupar contexto. Mapa do arquivo:

%s

Leia só o necessário: `+"`tl read %q --symbol <nome>`"+` ou `+"`tl read %q --lines a-b`"+` (via Bash), ou Read com offset/limit (necessário antes de Edit). Se realmente precisa do arquivo inteiro, repita o mesmo Read: será permitido.`, p, len(lines), o, p, p)
	store.Record(store.Event{TS: time.Now(), Cmd: "read-guard", RawTok: store.Tokens(string(src)), OutTok: store.Tokens(reason)})
	json.NewEncoder(os.Stdout).Encode(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName":            "PreToolUse",
		"permissionDecision":       "deny",
		"permissionDecisionReason": reason,
	}})
}
