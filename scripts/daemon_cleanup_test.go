// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package scripts_test

import (
	"os"
	"strings"
	"testing"
)

// TestShellInitFixturesNeverTouchUserDaemon asserts the Docker/CI shell
// fixtures do not run `got init` without an explicit daemon bypass or state
// root: a bare `got init` auto-starts and registers into the operator's default
// per-user daemon state directory on the host running the script.
func TestShellInitFixturesNeverTouchUserDaemon(t *testing.T) {
	for _, name := range []string{"e2e-interop.sh", "e2e-nat.sh", "e2e-network.sh"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			assertHostInitBypassesDaemon(t, name, string(data))
		})
	}
}

func assertHostInitBypassesDaemon(t *testing.T, name, content string) {
	t.Helper()
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if !strings.Contains(line, `init --repo "$WORK/origin.git"`) {
			continue
		}
		joined := line + " " + lineAt(lines, i+1)
		if !strings.Contains(joined, "--no-daemon") {
			t.Errorf("%s host init lacks --no-daemon: %s", name, joined)
		}
		return
	}
	t.Fatalf("did not find host origin init in %s", name)
}

func lineAt(lines []string, i int) string {
	if i < 0 || i >= len(lines) {
		return ""
	}
	return lines[i]
}
