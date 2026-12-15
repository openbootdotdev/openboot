//go:build e2e && !vm

// E2E tests for the full-screen install wizard (TUI Redesign v5), driven on a
// real pseudo-terminal via script(1) (present on every macOS host).
//
// Gap filled: the wizard's model logic is unit-tested in
// internal/ui/tui/wizard, but nothing exercised the compiled binary on a real
// pty — alt-screen entry/exit, the global stdout redirect in wizard.Run, and
// clean teardown only manifest with a TTY attached. Following the lazygit
// integration-test discipline, every step waits for an on-screen marker before
// sending keys — no fixed sleeps.
//
// These tests never confirm a real install: the smoke test quits from the loadout
// screen, and the choreography test walks boot → select → filter → toggle →
// git identity and quits right before the final confirm. Boot probes are
// read-only. The destructive counterpart that lets the install run for real
// lives in install_wizard_vm_test.go (L4, CI only).
package e2e

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openbootdotdev/openboot/testutil"
)

// syncBuffer is a goroutine-safe writer the pty output streams into while the
// test polls it for render markers.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// wizardSession is a live wizard process on a pty.
type wizardSession struct {
	stdin io.WriteCloser
	out   *syncBuffer
	done  chan error
	cmd   *exec.Cmd
}

// startWizardPty launches `<binary> install` under script(1) with a sized pty.
func startWizardPty(t *testing.T, binary string, env []string, args ...string) *wizardSession {
	t.Helper()

	// script(1) allocates a pty; size it first so the wizard has a viewport
	// (bubbletea renders nothing at 0x0).
	ptyArgs := []string{"-q", "/dev/null", "sh", "-c", `stty rows 30 cols 100; exec "$@"`, "sh", binary, "install"}
	cmd := exec.Command("script", append(ptyArgs, args...)...)
	cmd.Env = env

	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	out := &syncBuffer{}
	cmd.Stdout = out
	cmd.Stderr = out

	require.NoError(t, cmd.Start())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	return &wizardSession{stdin: stdin, out: out, done: done, cmd: cmd}
}

// waitFor polls the pty output until marker appears. Markers must lie within a
// single styled span so ANSI codes don't split them.
func (s *wizardSession) waitFor(marker string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if strings.Contains(s.out.String(), marker) {
			return true
		}
		select {
		case <-s.done:
			return strings.Contains(s.out.String(), marker)
		case <-time.After(200 * time.Millisecond):
		}
	}
	return false
}

func (s *wizardSession) send(t *testing.T, keys string) {
	t.Helper()
	_, err := io.WriteString(s.stdin, keys)
	require.NoError(t, err)
}

// sendPaced writes each segment as its own keystroke burst with a small gap in
// between, so mode-switching keys ("/", tab) land as their own key events
// instead of being coalesced with the following text. The gaps pace input;
// state waiting still goes through waitFor markers.
func (s *wizardSession) sendPaced(t *testing.T, segments ...string) {
	t.Helper()
	for _, seg := range segments {
		s.send(t, seg)
		time.Sleep(50 * time.Millisecond)
	}
}

// expectExit waits for the process to end, killing it on timeout.
func (s *wizardSession) expectExit(t *testing.T, timeout time.Duration) {
	t.Helper()
	select {
	case waitErr := <-s.done:
		assert.NoError(t, waitErr, "binary should exit cleanly")
	case <-time.After(timeout):
		_ = s.cmd.Process.Kill()
		t.Fatalf("wizard did not exit within %s; output:\n%s", timeout, s.out.String())
	}
}

// wizardEnv builds the isolated environment for a wizard run: fresh HOME (no
// sync source → wizard branch), git config redirected to a throwaway file so
// the git-identity screen deterministically appears, dead localhost API so the
// catalog falls back to the embedded copy, and a fixed TERM.
func wizardEnv(home string) []string {
	env := isolatedEnv(home, "http://localhost:1")
	return append(env,
		"TERM=xterm-256color",
		"GIT_CONFIG_GLOBAL="+home+"/gitconfig-test",
		"GIT_CONFIG_SYSTEM=/dev/null",
	)
}

// TestE2E_InstallWizard_LaunchRenderQuit: boot screen renders with real probe
// results, q quits from the loadout list, terminal is restored.
func TestE2E_InstallWizard_LaunchRenderQuit(t *testing.T) {
	binary := testutil.BuildTestBinary(t)
	s := startWizardPty(t, binary, wizardEnv(t.TempDir()))

	// Generous deadline: the installed-tools scan runs real `brew list`,
	// which can be slow on a cold CI runner.
	require.True(t, s.waitFor("Choose a starting point", 90*time.Second),
		"boot screen should reach the loadout list; output:\n%s", s.out.String())

	s.send(t, "q")
	s.expectExit(t, 15*time.Second)

	got := s.out.String()
	assert.Contains(t, got, "openboot install", "status bar rendered")
	assert.Contains(t, got, "Minimal", "loadout list rendered")
	assert.Contains(t, got, "Developer", "loadout list rendered")
	// Entered and left the alternate screen — terminal restored.
	assert.Contains(t, got, "\x1b[?1049h", "entered alt-screen")
	assert.Contains(t, got, "\x1b[?1049l", "left alt-screen (terminal restored)")
	// Fresh HOME must not route to the sync flow.
	assert.NotContains(t, got, "Syncing with", "fresh HOME must take the wizard branch")
}

// TestE2E_InstallWizard_FullChoreography drives every keystroke of the real
// install path — hand-pick, filter, toggle, confirm, git identity — and quits
// with ctrl+c right before the final confirm, so nothing is installed. This
// pins the exact key sequence the L4 real-install test replays destructively.
func TestE2E_InstallWizard_FullChoreography(t *testing.T) {
	formula := wizardTestFormula(t)
	t.Logf("driving selection with formula %q", formula)

	binary := testutil.BuildTestBinary(t)
	s := startWizardPty(t, binary, wizardEnv(t.TempDir()))

	require.True(t, s.waitFor("Choose a starting point", 90*time.Second),
		"boot: loadout list; output:\n%s", s.out.String())
	s.send(t, "c") // hand-pick: empty selection

	require.True(t, s.waitFor("type to filter", 10*time.Second),
		"select: filter placeholder; output:\n%s", s.out.String())
	s.sendPaced(t, "/", formula, "\r") // filter, enter toggles the single hit

	require.True(t, s.waitFor("1 pkgs", 10*time.Second),
		"status bar should show 1 package selected; output:\n%s", s.out.String())
	s.send(t, "\r") // proceed → git screen (no identity in isolated config)

	require.True(t, s.waitFor("Set your git identity", 10*time.Second),
		"git capture screen; output:\n%s", s.out.String())
	s.sendPaced(t, "CI Bot", "\t", "ci@example.com")

	require.True(t, s.waitFor("ci@example.com", 10*time.Second),
		"email field rendered; output:\n%s", s.out.String())
	s.send(t, "\r") // → review screen

	require.True(t, s.waitFor("Ready to install", 10*time.Second),
		"confirm screen; output:\n%s", s.out.String())

	// Stop here — the next enter would start a real install (L4's job).
	s.send(t, "\x03")
	s.expectExit(t, 15*time.Second)

	got := s.out.String()
	assert.Contains(t, got, "GIT", "git screen status badge rendered")
	assert.Contains(t, got, "REVIEW", "confirm screen status badge rendered")
	assert.Contains(t, got, "\x1b[?1049l", "terminal restored")
}

// TestE2E_InstallWizard_MouseTogglesPackage proves the select screen's mouse
// support works through a real pty — the one interaction the keyboard
// choreography can't reach. It filters to a single uninstalled formula, then
// sends an SGR left-click escape sequence at that row's cell and asserts the
// status bar reflects the toggle. Nothing else can flip "0 pkgs" → "1 pkgs"
// here, so the assertion genuinely proves the click landed and was handled.
func TestE2E_InstallWizard_MouseTogglesPackage(t *testing.T) {
	formula := wizardTestFormula(t)
	t.Logf("clicking to select formula %q", formula)

	binary := testutil.BuildTestBinary(t)
	s := startWizardPty(t, binary, wizardEnv(t.TempDir()))

	require.True(t, s.waitFor("Choose a starting point", 90*time.Second),
		"boot: loadout list; output:\n%s", s.out.String())
	s.send(t, "c") // hand-pick: empty selection → status shows "0 pkgs"

	require.True(t, s.waitFor("type to filter", 10*time.Second),
		"select: filter placeholder; output:\n%s", s.out.String())
	// Filter (no enter) so the single uninstalled formula is package row 0.
	s.sendPaced(t, "/", formula)
	require.True(t, s.waitFor(formula, 10*time.Second),
		"filtered formula should render as the top row; output:\n%s", s.out.String())

	// SGR left-click on the first package row. Geometry mirrors selectHitTest:
	// screen row 3 (0-based) = title(0) + search(1) + blank(2) + pkg0(3), at a
	// column past the 22-wide sidebar. SGR coords are 1-based (bubbletea
	// subtracts 1), so send col 28, row 4. "M" = press, "m" = release.
	s.send(t, "\x1b[<0;28;4M")
	s.send(t, "\x1b[<0;28;4m")

	require.True(t, s.waitFor("1 pkgs", 10*time.Second),
		"the mouse click should toggle the package on (status → 1 pkgs); output:\n%s", s.out.String())

	s.send(t, "\x03") // ctrl+c — installs nothing
	s.expectExit(t, 15*time.Second)
}

// Drive the config entry point through review and the linear dry-run apply.
func TestE2E_InstallWizard_QuickSetup(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "setup.json")
	require.NoError(t, os.WriteFile(path, []byte(`{
		"packages": [{"name":"openboot-essential-test","essential":true},"openboot-optional-test"],
		"shell": {"oh_my_zsh": true}
	}`), 0600))
	binary := testutil.BuildTestBinary(t)
	// Simulate the state after Quick Setup on the second run without
	// installing anything or relying on the host's Homebrew packages.
	require.NoError(t, os.WriteFile(filepath.Join(home, "brew"), []byte(`#!/bin/sh
case "$1 $2" in
  "list --formula") echo "$INSTALLED_FORMULA" ;;
  "list --cask") exit 0 ;;
  "--version " ) echo "Homebrew 4" ;;
  *) exit 1 ;;
esac
`), 0700))
	for _, tc := range []struct {
		name, pick, installed, want, omit string
	}{
		{"Quick Setup", "\r", "", "openboot-essential-test", "openboot-optional-test"},
		{"Full Setup", "2", "openboot-essential-test", "openboot-optional-test", "openboot-essential-test"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := append(wizardEnv(home), "PATH="+home+":"+os.Getenv("PATH"), "INSTALLED_FORMULA="+tc.installed)
			s := startWizardPty(t, binary, env, "--from", path, "--dry-run")
			require.True(t, s.waitFor("Choose your setup", 90*time.Second), s.out.String())
			s.send(t, tc.pick)
			require.True(t, s.waitFor("Dry-run preview · "+tc.name, 10*time.Second), s.out.String())
			s.send(t, "\r")
			s.expectExit(t, 20*time.Second)

			_, output, restored := strings.Cut(s.out.String(), "\x1b[?1049l")
			require.True(t, restored, "apply must run after leaving the wizard")
			assert.Contains(t, output, "brew install "+tc.want)
			assert.NotContains(t, output, tc.omit)
			assert.Contains(t, output, "Shell")
			assert.Contains(t, output, "Dry run complete")
		})
	}
}
