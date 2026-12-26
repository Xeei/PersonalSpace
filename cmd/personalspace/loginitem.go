package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Xeei/PersonalSpace/internal/config"
	"github.com/Xeei/PersonalSpace/internal/loginitem"
)

// install makes the Dashboard start at every login, and now, with a launchd
// user agent that runs this executable's serve.
func install(args []string, stdout, stderr io.Writer) error {
	if err := noFlags("install", args, stderr); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding this program's path: %w", err)
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return fmt.Errorf("finding this program's path: %w", err)
	}
	if strings.HasPrefix(exe, filepath.Clean(os.TempDir())+string(filepath.Separator)) || strings.Contains(exe, string(filepath.Separator)+"go-build") {
		return errors.New("this program runs from a temporary folder (go run?); build it with make build and run bin/personalspace install")
	}
	// serve reads the config file at every start: check it now rather than
	// at the next login.
	path, err := config.DefaultPath()
	if err != nil {
		return err
	}
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}

	agent, err := loginitem.ForCurrentUser()
	if err != nil {
		return err
	}
	if err := agent.Install(exe); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "The Dashboard runs now and at every login: http://127.0.0.1:%d\n", cfg.Port)
	fmt.Fprintf(stdout, "It runs %s serve. Logs: %s\n", exe, agent.LogPath)
	fmt.Fprintln(stdout, "After moving or rebuilding the program elsewhere, run install again. To undo: personalspace uninstall")
	return nil
}

// uninstall stops the Dashboard and removes its launchd user agent.
func uninstall(args []string, stdout, stderr io.Writer) error {
	if err := noFlags("uninstall", args, stderr); err != nil {
		return err
	}
	agent, err := loginitem.ForCurrentUser()
	if err != nil {
		return err
	}
	_, statErr := os.Stat(agent.PlistPath())
	installed := statErr == nil || agent.Loaded()
	if err := agent.Uninstall(); err != nil {
		return err
	}
	if !installed {
		fmt.Fprintln(stdout, "The Dashboard wasn't set to start at login; nothing to do.")
		return nil
	}
	fmt.Fprintln(stdout, "Stopped the Dashboard; it no longer starts at login.")
	return nil
}

// noFlags parses a command that takes no flags or arguments, so -h works.
func noFlags(name string, args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	return nil
}
