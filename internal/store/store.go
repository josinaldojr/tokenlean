// Package store persists metrics, dedup state and raw-output tee files under ~/.tokenlean.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

func Dir() string {
	if d := os.Getenv("TL_HOME"); d != "" {
		return d
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".tokenlean")
}

func Hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:8])
}

// Tokens is a cheap estimate (~4 bytes/token); good enough for relative savings.
func Tokens(s string) int { return (len(s) + 3) / 4 }

type Event struct {
	TS       time.Time `json:"ts"`
	Cmd      string    `json:"cmd"`
	RawTok   int       `json:"raw_tok"`
	OutTok   int       `json:"out_tok"`
	Dedup    bool      `json:"dedup,omitempty"`
	ExitCode int       `json:"exit"`
}

func Record(e Event) {
	_ = os.MkdirAll(Dir(), 0o755)
	f, err := os.OpenFile(filepath.Join(Dir(), "metrics.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(e)
	f.Write(append(b, '\n'))
}

func Events() []Event {
	b, err := os.ReadFile(filepath.Join(Dir(), "metrics.jsonl"))
	if err != nil {
		return nil
	}
	var out []Event
	for _, l := range splitLines(b) {
		var e Event
		if json.Unmarshal(l, &e) == nil {
			out = append(out, e)
		}
	}
	return out
}

func splitLines(b []byte) [][]byte {
	var out [][]byte
	s := 0
	for i, c := range b {
		if c == '\n' {
			if i > s {
				out = append(out, b[s:i])
			}
			s = i + 1
		}
	}
	return out
}

type seen struct {
	Hash string    `json:"hash"`
	At   time.Time `json:"at"`
	Exit int       `json:"exit"`
}

// Seen reports whether the same key produced the same output hash within ttl.
func Seen(key, hash string, ttl time.Duration) (bool, time.Duration, int) {
	m := loadSeen()
	if s, ok := m[key]; ok && s.Hash == hash && time.Since(s.At) < ttl {
		return true, time.Since(s.At), s.Exit
	}
	return false, 0, 0
}

func MarkSeen(key, hash string, exit int) {
	m := loadSeen()
	m[key] = seen{hash, time.Now(), exit}
	for k, v := range m { // prune old entries
		if time.Since(v.At) > 24*time.Hour {
			delete(m, k)
		}
	}
	b, _ := json.Marshal(m)
	_ = os.MkdirAll(Dir(), 0o755)
	_ = os.WriteFile(filepath.Join(Dir(), "seen.json"), b, 0o644)
}

func loadSeen() map[string]seen {
	m := map[string]seen{}
	if b, err := os.ReadFile(filepath.Join(Dir(), "seen.json")); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// Tee saves full raw output and returns its path.
func Tee(name, raw string) string {
	d := filepath.Join(Dir(), "tee")
	_ = os.MkdirAll(d, 0o755)
	p := filepath.Join(d, name+".log")
	_ = os.WriteFile(p, []byte(raw), 0o644)
	return p
}
