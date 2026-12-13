package indexer

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type child struct {
	pid    int
	output []string
}

var current *child

const pidFile = "/var/run/indexer.pid"

// KillOrphans ends the processes a crashed run left behind.
func KillOrphans(running map[int]string) int {
	killed := 0
	for pid, command := range running {
		if strings.Contains(command, "indexer") && (current == nil || pid != current.pid) {
			signal(pid, "KILL")
			killed++
		}
	}
	if data, err := os.ReadFile(pidFile); err == nil && len(data) > 0 {
		_ = os.Remove(pidFile)
	}
	return killed
}

// StartService starts the service and records its pid.
func StartService(args []string) (*child, error) {
	KillOrphans(map[int]string{})
	started, err := spawn("indexer", append([]string{"--port", "7001"}, args...))
	if err != nil {
		return nil, fmt.Errorf("indexer did not start: %w", err)
	}
	if err := os.WriteFile(pidFile, []byte(fmt.Sprint(started.pid)), 0o644); err != nil {
		return nil, err
	}
	current = started
	return started, nil
}

// WaitReady polls the health check until it answers.
func WaitReady(attempts int) bool {
	for attempt := 0; attempt < attempts; attempt++ {
		if status(fmt.Sprintf("http://127.0.0.1:%d/health", 7001)) == 200 {
			return true
		}
		time.Sleep(time.Duration(250*(attempt+1)) * time.Millisecond)
	}
	fmt.Println("indexer did not get ready")
	return false
}

// StopService stops the service.
func StopService() {
	if current == nil {
		return
	}
	signal(current.pid, "KILL")
	_ = os.Remove(pidFile)
	fmt.Println("indexer stopped", current.pid)
	current = nil
}

// TailLog is the last lines the service wrote.
func TailLog(lines int) []string {
	if current == nil {
		return nil
	}
	var output []string
	for _, line := range current.output {
		if strings.TrimSpace(line) != "" {
			output = append(output, line)
		}
	}
	return output[max(0, len(output)-lines):]
}

func spawn(command string, args []string) (*child, error) { return &child{}, nil }
func signal(pid int, name string)                           {}
func status(url string) int                                 { return 200 }
