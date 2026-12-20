package tsnetcore

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const maxLogLines = 500

var (
	logMu    sync.Mutex
	logLines []string
)

func logf(format string, args ...any) {
	line := time.Now().Format("15:04:05.000 ") + strings.TrimSpace(fmt.Sprintf(format, args...))
	logMu.Lock()
	defer logMu.Unlock()
	logLines = append(logLines, line)
	if len(logLines) > maxLogLines {
		logLines = logLines[len(logLines)-maxLogLines:]
	}
}

// Log adds a line to the node's log, so the app's own events show up next to it.
func Log(line string) { logf("%s", line) }

// Logs returns the last 500 lines from the node and the proxy, newest last.
func Logs() string {
	logMu.Lock()
	defer logMu.Unlock()
	return strings.Join(logLines, "\n")
}
