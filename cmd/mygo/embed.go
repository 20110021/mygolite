package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// writeOverlay writes a go build -overlay file, or returns "" when there is
// nothing to overlay.
func writeOverlay(path string, replace map[string]string) (string, error) {
	if len(replace) == 0 {
		return "", nil
	}
	data, err := json.Marshal(struct{ Replace map[string]string }{replace})
	if err != nil {
		return "", err
	}
	return path, os.WriteFile(path, data, 0o644)
}

// packageDir returns the directory of the app's main package.
func packageDir(c *Config) (string, error) {
	var out bytes.Buffer
	cmd := goCommand(c.root, nil, "list", "-f", "{{.Dir}}", c.Main)
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("go list %s: %w", c.Main, err)
	}
	return strings.TrimSpace(out.String()), nil
}
