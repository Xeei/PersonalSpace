package googlecal

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"time"

	"golang.org/x/oauth2"
)

// Grant is what a completed sign-in gives.
type Grant struct {
	RefreshToken string
	// Read and Homework are what the owner allowed: reading calendars, and
	// making a calendar for Homework. Google lets them untick either.
	Read, Homework bool
}

// SignIn runs Google's one-time browser sign-in for a desktop app and returns the
// refresh token and what it allows. It catches the redirect on a temporary port on 127.0.0.1,
// and uses PKCE and a state check. openBrowser opens the sign-in page; the URL
// is also printed to out in case the browser doesn't open.
func SignIn(ctx context.Context, c Client, openBrowser func(url string) error, out io.Writer) (Grant, error) {
	state, err := randomString()
	if err != nil {
		return Grant{}, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return Grant{}, fmt.Errorf("opening a local port for the sign-in redirect: %w", err)
	}
	conf := oauthConfig(c, "http://"+ln.Addr().String())
	verifier := oauth2.GenerateVerifier()
	authURL := conf.AuthCodeURL(state,
		oauth2.AccessTypeOffline, // ask for a refresh token
		oauth2.ApprovalForce,     // and get one even if this client was approved before
		oauth2.S256ChallengeOption(verifier))

	type result struct {
		code string
		err  error
	}
	results := make(chan result, 1)
	srv := &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			q := r.URL.Query()
			if q.Get("state") != state {
				// Not Google's redirect for this sign-in (a stray request or a
				// stale tab): refuse it and keep waiting for the real one.
				http.Error(w, "This isn't the current PersonalSpace sign-in.", http.StatusBadRequest)
				return
			}
			var res result
			switch {
			case q.Get("error") != "":
				res.err = fmt.Errorf("Google refused the sign-in: %s", q.Get("error"))
			case q.Get("code") == "":
				res.err = errors.New("the sign-in redirect had no code; try again")
			default:
				res.code = q.Get("code")
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if res.err != nil {
				fmt.Fprintf(w, "<!doctype html><title>PersonalSpace</title><p>Sign-in failed: %s</p>", html.EscapeString(res.err.Error()))
			} else {
				fmt.Fprint(w, "<!doctype html><title>PersonalSpace</title><p>Signed in to Google. You can close this tab.</p>")
			}
			select {
			case results <- res:
			default: // a result is already in; ignore repeats
			}
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	fmt.Fprintf(out, "Opening your browser to sign in to Google. If it doesn't open, visit:\n\n  %s\n\n", authURL)
	if err := openBrowser(authURL); err != nil {
		fmt.Fprintf(out, "Couldn't open the browser (%v); open the link above.\n", err)
	}

	var res result
	select {
	case res = <-results:
	case <-ctx.Done():
		return Grant{}, fmt.Errorf("waiting for the browser sign-in: %w", ctx.Err())
	}
	if res.err != nil {
		return Grant{}, res.err
	}

	tok, err := conf.Exchange(ctx, res.code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Grant{}, fmt.Errorf("exchanging the sign-in code with Google: %w", err)
	}
	if tok.RefreshToken == "" {
		return Grant{}, errors.New("google returned no refresh token; remove PersonalSpace's access at https://myaccount.google.com/permissions and sign in again")
	}
	// Without a list, the owner allowed what was asked.
	granted, ok := tok.Extra("scope").(string)
	unknown := !ok || granted == ""
	return Grant{
		RefreshToken: tok.RefreshToken,
		Read:         unknown || allows(granted, readonlyScope),
		Homework:     unknown || allows(granted, homeworkScope),
	}, nil
}

func randomString() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
