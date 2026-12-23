// Package loginitem starts the Dashboard at login: a launchd user agent that
// runs `personalspace serve`.
package loginitem

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// Label names the launchd agent; it is also the plist's file name.
const Label = "com.github.xeei.personalspace"

// Launchctl runs launchctl with args and reports whether it succeeded, with
// its combined output for errors.
type Launchctl func(args ...string) (output []byte, err error)

// Agent is the Dashboard's launchd user agent for one user.
type Agent struct {
	// Dir is the LaunchAgents folder, ~/Library/LaunchAgents.
	Dir string
	// LogPath receives the Dashboard's output, ~/Library/Logs/personalspace.log.
	LogPath string
	// UID is the user's id: the agent lives in the gui/<uid> domain.
	UID int
	// Launchctl runs launchctl; nil means the real one.
	Launchctl Launchctl
	// Retry is how long to wait between attempts to load the agent; zero means half a second.
	Retry time.Duration
}

// ForCurrentUser is the agent for the logged-in user.
func ForCurrentUser() (Agent, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Agent{}, fmt.Errorf("finding the home folder: %w", err)
	}
	return Agent{
		Dir:     filepath.Join(home, "Library", "LaunchAgents"),
		LogPath: filepath.Join(home, "Library", "Logs", "personalspace.log"),
		UID:     os.Getuid(),
	}, nil
}

// PlistPath is where the agent's plist lives.
func (a Agent) PlistPath() string { return filepath.Join(a.Dir, Label+".plist") }

func (a Agent) domain() string  { return "gui/" + strconv.Itoa(a.UID) }
func (a Agent) service() string { return a.domain() + "/" + Label }

// Install writes the agent to run `<executable> serve` at every login, then
// loads it so the Dashboard runs now. Run again, it replaces the agent rather
// than adding a second one, so a new executable or log path takes effect.
func (a Agent) Install(executable string) error {
	if err := os.MkdirAll(a.Dir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.LogPath), 0o755); err != nil {
		return err
	}
	plist, err := Plist(executable, a.LogPath)
	if err != nil {
		return err
	}
	if err := os.WriteFile(a.PlistPath(), plist, 0o644); err != nil {
		return err
	}
	if err := a.unload(); err != nil {
		return err
	}
	return a.load()
}

// Uninstall stops the Dashboard and removes the agent. Without an agent it
// does nothing.
func (a Agent) Uninstall() error {
	if err := a.unload(); err != nil {
		return err
	}
	if err := os.Remove(a.PlistPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Loaded reports whether launchd has the agent loaded.
func (a Agent) Loaded() bool {
	_, err := a.launchctl("print", a.service())
	return err == nil
}

// unload stops and unloads the agent if launchd has it.
func (a Agent) unload() error {
	if !a.Loaded() {
		return nil
	}
	if out, err := a.launchctl("bootout", a.service()); err != nil {
		return fmt.Errorf("stopping the Dashboard (launchctl bootout): %v: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// load loads the agent, which starts the Dashboard. Just after an unload,
// launchd can still be tearing the old one down and refuse, so it tries a few
// times.
func (a Agent) load() error {
	retry := a.Retry
	if retry == 0 {
		retry = 500 * time.Millisecond
	}
	var out []byte
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			time.Sleep(retry)
		}
		if out, err = a.launchctl("bootstrap", a.domain(), a.PlistPath()); err == nil {
			return nil
		}
	}
	return fmt.Errorf("starting the Dashboard (launchctl bootstrap): %v: %s", err, bytes.TrimSpace(out))
}

func (a Agent) launchctl(args ...string) ([]byte, error) {
	if a.Launchctl != nil {
		return a.Launchctl(args...)
	}
	return exec.Command("/bin/launchctl", args...).CombinedOutput()
}

// Plist is the agent's launchd property list: run `<executable> serve` at
// load (every login), start it again if it stops with an error, and send its
// output to logPath.
func Plist(executable, logPath string) ([]byte, error) {
	if !filepath.IsAbs(executable) {
		return nil, fmt.Errorf("the executable path %q is not absolute", executable)
	}
	var b bytes.Buffer
	b.WriteString(xml.Header)
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n<dict>\n")
	key := func(k string) { fmt.Fprintf(&b, "\t<key>%s</key>\n", k) }
	str := func(indent, s string) {
		b.WriteString(indent + "<string>")
		_ = xml.EscapeText(&b, []byte(s))
		b.WriteString("</string>\n")
	}
	key("Label")
	str("\t", Label)
	key("ProgramArguments")
	b.WriteString("\t<array>\n")
	str("\t\t", executable)
	str("\t\t", "serve")
	b.WriteString("\t</array>\n")
	key("RunAtLoad")
	b.WriteString("\t<true/>\n")
	// Start again after a crash, but not after a clean stop.
	key("KeepAlive")
	b.WriteString("\t<dict>\n\t\t<key>SuccessfulExit</key>\n\t\t<false/>\n\t</dict>\n")
	key("StandardOutPath")
	str("\t", logPath)
	key("StandardErrorPath")
	str("\t", logPath)
	b.WriteString("</dict>\n</plist>\n")
	return b.Bytes(), nil
}
