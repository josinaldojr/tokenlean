package audit

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
)

// CountGuardHits counts Read tool results that were the tl read-guard denial message.
// Only results of Read calls count, so text merely mentioning the message (e.g. a Bash output) is ignored.
func CountGuardHits(rd io.Reader) int {
	sc := bufio.NewScanner(rd)
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	reads := map[string]bool{} // tool_use id -> is Read
	hits := 0
	for sc.Scan() {
		var e entry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		var bs []block
		if json.Unmarshal(e.Message.Content, &bs) != nil {
			continue
		}
		for _, b := range bs {
			switch {
			case e.Type == "assistant" && b.Type == "tool_use" && b.Name == "Read":
				reads[b.ID] = true
			case e.Type == "user" && b.Type == "tool_result" && reads[b.ToolUseID]:
				if strings.Contains(flatten(b.Content), "leitura inteira bloqueada") {
					hits++
				}
			}
		}
	}
	return hits
}
