package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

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

	refreshToken, err := googlecal.SignIn(ctx, client, openBrowser, stdout)
	if err != nil {
		return err
	}
	if err := googlecal.SaveRefreshToken(store, refreshToken); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Signed in to Google. The Dashboard can read your calendars now.")
	return nil
}

func openBrowser(url string) error {
	return exec.Command("open", url).Start()
}
