package system

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const commandTimeout = 20 * time.Second

func runOutput(ctx context.Context, name string, arguments ...string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	command := exec.CommandContext(runCtx, name, arguments...)
	output, err := command.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			if message := strings.TrimSpace(string(exit.Stderr)); message != "" {
				return "", fmt.Errorf("%w: %s", err, truncateNote(message))
			}
		}
		return "", err
	}
	return string(output), nil
}

func truncateNote(message string) string {
	message = strings.ReplaceAll(message, "\r", " ")
	message = strings.Join(strings.Fields(message), " ")
	if len(message) > 200 {
		return message[:200] + "..."
	}
	return message
}

func parseUint(value string) uint64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	number, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0
	}
	return number
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
