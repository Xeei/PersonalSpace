package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/Xeei/PersonalSpace/internal/config"
	"github.com/Xeei/PersonalSpace/internal/deepseek"
	"github.com/Xeei/PersonalSpace/internal/githubapi"
	"github.com/Xeei/PersonalSpace/internal/googlecal"
	"github.com/Xeei/PersonalSpace/internal/secrets"
)

// authGoogle stores the OAuth client (from --client-file, or the one stored
// earlier), runs the browser sign-in and stores the refresh token. Every secret
// goes to Keychain, never to a file.
func authGoogle(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("auth google", flag.ContinueOnError)
	flags.SetOutput(stderr)
	clientFile := flags.String("client-file", "", "the desktop-app OAuth client JSON downloaded from Google Cloud Console (needed once)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}

	store := secrets.Keychain{}
	var client googlecal.Client
	if *clientFile != "" {
		data, err := os.ReadFile(*clientFile)
		if err != nil {
			return fmt.Errorf("reading the client file: %w", err)
		}
		client, err = googlecal.ParseClientFile(data)
		if err != nil {
			return fmt.Errorf("%s: %w", *clientFile, err)
		}
		if err := googlecal.SaveClient(store, client); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Stored the OAuth client in Keychain. You can delete %s.\n", *clientFile)
	} else {
		var err error
		client, err = googlecal.LoadClient(store)
		if errors.Is(err, googlecal.ErrNoClient) {
			return errors.New("no Google OAuth client is stored yet. Run once with the client JSON from Google Cloud Console:\n\n  personalspace auth google --client-file <path>")
		}
		if err != nil {
			return err
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	grant, err := googlecal.SignIn(ctx, client, openBrowser, stdout)
	if err != nil {
		return err
	}
	if !grant.Read {
		return errors.New("reading your calendars was left unticked, so nothing was changed; sign in again and tick every box")
	}
	if err := googlecal.SaveRefreshToken(store, grant.RefreshToken); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Signed in to Google. The Dashboard can read your calendars now.")
	if grant.Homework {
		fmt.Fprintln(stdout, "It can also copy your homework to a calendar of its own, named Homework.")
	} else {
		fmt.Fprintln(stdout, "Homework won't be copied to Google Calendar: that box was left unticked.")
	}
	return nil
}

func openBrowser(url string) error {
	return exec.Command("open", url).Start()
}

// authGitHub stores one owner's GitHub token in Keychain. The token is read
// with hidden input, never from a flag, so it stays out of shell history.
func authGitHub(args []string, stdout, stderr io.Writer) error {
	defaultPath, err := config.DefaultPath()
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("auth github", flag.ContinueOnError)
	flags.SetOutput(stderr)
	owner := flags.String("owner", "", "the GitHub account or organization the token is for")
	configPath := flags.String("config", defaultPath, "path to the config file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q: the token is asked for, never given as an argument", flags.Arg(0))
	}
	name := strings.TrimSpace(*owner)
	if name == "" {
		return errors.New("--owner is required: personalspace auth github --owner <name>")
	}

	fmt.Fprintf(stderr, "Fine-grained, read-only GitHub token for %s (input hidden): ", name)
	token, err := readSecret(os.Stdin)
	fmt.Fprintln(stderr)
	if err != nil {
		return fmt.Errorf("reading the token: %w", err)
	}
	if token == "" {
		return errors.New("no token given")
	}
	if err := githubapi.SaveToken(secrets.Keychain{}, name, token); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Stored the GitHub token for %s in Keychain.\n", name)

	cfg, err := config.Load(*configPath)
	if err == nil && !slices.Contains(cfg.GitHub.Owners, name) {
		fmt.Fprintf(stdout, "%s isn't in the config file yet. Add it to the owners under [github] in %s.\n", name, *configPath)
	}
	return nil
}

// authDeepSeek stores the DeepSeek API key in Keychain. Like a GitHub token, it
// is read with hidden input, never from an argument.
func authDeepSeek(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("auth deepseek", flag.ContinueOnError)
	flags.SetOutput(stderr)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return errors.New("unexpected argument: the API key is asked for, never given as an argument")
	}
	fmt.Fprint(stderr, "DeepSeek API key (input hidden): ")
	key, err := readSecret(os.Stdin)
	fmt.Fprintln(stderr)
	if err != nil {
		return fmt.Errorf("reading the API key: %w", err)
	}
	if key == "" {
		return errors.New("no API key given")
	}
	if err := deepseek.SaveKey(secrets.Keychain{}, key); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Stored the DeepSeek API key in Keychain. The Homework chat can use it now.")
	return nil
}

// readSecret reads one line without echoing it when in is a terminal; piped
// input is read as is.
func readSecret(in *os.File) (string, error) {
	if term.IsTerminal(int(in.Fd())) {
		b, err := term.ReadPassword(int(in.Fd()))
		return strings.TrimSpace(string(b)), err
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}
