package history

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"composer/internal/domain"
)

const (
	displayOutputLimit   = 8_000
	displaySubagentLimit = 2_400
)

func TrimForDisplay(session Session) Session {
	for _, events := range session.Transcripts {
		for i := range events {
			tool := events[i].Tool
			limit := displayOutputLimit
			if events[i].Kind == domain.EventSubagentToolDone {
				limit = displaySubagentLimit
			}
			if tool == nil || len(tool.Output) <= limit || keepsFullOutput(tool.Name) {
				continue
			}
			trimmed := *tool
			trimmed.Output = shortenOutput(tool.Output, limit)
			events[i].Tool = &trimmed
		}
	}
	return session
}

func keepsFullOutput(name string) bool {
	lower := strings.ToLower(name)
	if lower == "agent" || lower == "task" {
		return true
	}
	for _, part := range []string{"delegate", "subagent", "show_media", "spawn"} {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}

func shortenOutput(output string, limit int) string {
	head := limit * 3 / 4
	for head > 0 && !utf8.RuneStart(output[head]) {
		head--
	}
	tail := len(output) - limit/6
	for tail < len(output) && !utf8.RuneStart(output[tail]) {
		tail++
	}
	return strings.Clone(output[:head]) + fmt.Sprintf("\n\n… %d KB hidden to keep this chat light …\n\n", (tail-head+1023)/1024) + output[tail:]
}
