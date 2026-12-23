package loginitem_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Xeei/PersonalSpace/internal/loginitem"
)

// fakeLaunchd is launchd's gui domain as launchctl shows it: it remembers which
// plists are loaded, and refuses to load a label twice, as the real one does.
type fakeLaunchd struct {
	loaded map[string]string // service → plist path
	calls  [][]string
	// refuseLoads makes the next bootstraps fail, as launchd does while an
	// unloaded agent is still being torn down.
	refuseLoads int
}

func (f *fakeLaunchd) run(args ...string) ([]byte, error) {
	f.calls = append(f.calls, args)
	switch args[0] {
	case "print":
		if _, ok := f.loaded[args[1]]; ok {
			return []byte("state = running"), nil
		}
		return []byte("Could not find service"), errors.New("exit status 113")
	case "bootout":
		if _, ok := f.loaded[args[1]]; !ok {
			return []byte("No such process"), errors.New("exit status 3")
		}
		delete(f.loaded, args[1])
		return nil, nil
	case "bootstrap":
		if f.refuseLoads > 0 {
			f.refuseLoads--
			return []byte("Bootstrap failed: 5: Input/output error"), errors.New("exit status 5")
		}
		service := args[1] + "/" + loginitem.Label
		if _, ok := f.loaded[service]; ok {
			return []byte("Bootstrap failed: 5: Input/output error"), errors.New("exit status 5")
		}
		f.loaded[service] = args[2]
		return nil, nil
	}
	return nil, errors.New("unexpected launchctl " + strings.Join(args, " "))
}

func newAgent(t *testing.T) (loginitem.Agent, *fakeLaunchd) {
	t.Helper()
	home := t.TempDir()
	launchd := &fakeLaunchd{loaded: map[string]string{}}
	return loginitem.Agent{
		Dir:       filepath.Join(home, "Library", "LaunchAgents"),
		LogPath:   filepath.Join(home, "Library", "Logs", "personalspace.log"),
		UID:       501,
		Launchctl: launchd.run,
		Retry:     1,
	}, launchd
}

const service = "gui/501/" + loginitem.Label

func TestInstallWritesTheAgentAndStartsTheDashboard(t *testing.T) {
	agent, launchd := newAgent(t)

	if err := agent.Install("/Users/me/bin/personalspace"); err != nil {
		t.Fatal(err)
	}

	plist, err := os.ReadFile(agent.PlistPath())
	if err != nil {
		t.Fatalf("plist not written: %v", err)
	}
	for _, want := range []string{
		"<string>" + loginitem.Label + "</string>",
		"<string>/Users/me/bin/personalspace</string>\n\t\t<string>serve</string>",
		"<key>RunAtLoad</key>\n\t<true/>",
		"<string>" + agent.LogPath + "</string>",
	} {
		if !strings.Contains(string(plist), want) {
			t.Errorf("plist lacks %q:\n%s", want, plist)
		}
	}
	if launchd.loaded[service] != agent.PlistPath() {
		t.Errorf("loaded = %v, want the agent loaded from its plist", launchd.loaded)
	}
	if _, err := os.Stat(filepath.Dir(agent.LogPath)); err != nil {
		t.Errorf("log folder not made: %v", err)
	}
}

func TestInstallingTwiceKeepsOneAgent(t *testing.T) {
	agent, launchd := newAgent(t)

	if err := agent.Install("/Users/me/bin/personalspace"); err != nil {
		t.Fatal(err)
	}
	if err := agent.Install("/Users/me/new/personalspace"); err != nil {
		t.Fatalf("second install: %v", err)
	}

	if len(launchd.loaded) != 1 {
		t.Errorf("loaded = %v, want one agent", launchd.loaded)
	}
	entries, _ := os.ReadDir(agent.Dir)
	if len(entries) != 1 {
		t.Errorf("LaunchAgents holds %d files, want one", len(entries))
	}
	plist, _ := os.ReadFile(agent.PlistPath())
	if !strings.Contains(string(plist), "/Users/me/new/personalspace") {
		t.Errorf("plist = %s, want the new executable", plist)
	}
}

func TestInstallRetriesWhileLaunchdIsStillUnloadingTheOldAgent(t *testing.T) {
	agent, launchd := newAgent(t)
	if err := agent.Install("/Users/me/bin/personalspace"); err != nil {
		t.Fatal(err)
	}
	launchd.refuseLoads = 2

	if err := agent.Install("/Users/me/bin/personalspace"); err != nil {
		t.Fatalf("install: %v", err)
	}

	if !agent.Loaded() {
		t.Error("agent not loaded after retrying")
	}
}

func TestInstallSaysWhyWhenLaunchdKeepsRefusing(t *testing.T) {
	agent, launchd := newAgent(t)
	launchd.refuseLoads = 99

	err := agent.Install("/Users/me/bin/personalspace")

	if err == nil || !strings.Contains(err.Error(), "Input/output error") {
		t.Errorf("err = %v, want launchctl's answer", err)
	}
}

func TestUninstallStopsTheDashboardAndRemovesTheAgent(t *testing.T) {
	agent, launchd := newAgent(t)
	if err := agent.Install("/Users/me/bin/personalspace"); err != nil {
		t.Fatal(err)
	}

	if err := agent.Uninstall(); err != nil {
		t.Fatal(err)
	}

	if len(launchd.loaded) != 0 {
		t.Errorf("loaded = %v, want nothing", launchd.loaded)
	}
	if _, err := os.Stat(agent.PlistPath()); !os.IsNotExist(err) {
		t.Errorf("plist still there: %v", err)
	}
}

func TestUninstallingTwiceOrWithoutAnAgentIsHarmless(t *testing.T) {
	agent, launchd := newAgent(t)

	if err := agent.Uninstall(); err != nil {
		t.Fatalf("uninstall without an agent: %v", err)
	}
	if err := agent.Install("/Users/me/bin/personalspace"); err != nil {
		t.Fatal(err)
	}
	if err := agent.Uninstall(); err != nil {
		t.Fatal(err)
	}
	if err := agent.Uninstall(); err != nil {
		t.Fatalf("second uninstall: %v", err)
	}

	bootouts := 0
	for _, call := range launchd.calls {
		if call[0] == "bootout" {
			bootouts++
		}
	}
	if bootouts != 1 {
		t.Errorf("bootout called %d times, want once: only for the loaded agent", bootouts)
	}
}

func TestThePlistIsValidAndEscapesThePath(t *testing.T) {
	plist, err := loginitem.Plist("/Users/me/A & B/personalspace", "/Users/me/Library/Logs/personalspace.log")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(plist), "/Users/me/A &amp; B/personalspace") {
		t.Errorf("path not escaped:\n%s", plist)
	}
	// plutil, on every Mac, checks the plist the way launchd reads it.
	if _, err := exec.LookPath("plutil"); err != nil {
		t.Skip("plutil not found")
	}
	path := filepath.Join(t.TempDir(), "agent.plist")
	if err := os.WriteFile(path, plist, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("plutil", "-lint", path).CombinedOutput(); err != nil {
		t.Errorf("plutil -lint: %v: %s", err, out)
	}
}

func TestThePlistNeedsAnAbsoluteExecutablePath(t *testing.T) {
	if _, err := loginitem.Plist("bin/personalspace", "/tmp/log"); err == nil {
		t.Error("err = nil, want a relative path refused")
	}
}
