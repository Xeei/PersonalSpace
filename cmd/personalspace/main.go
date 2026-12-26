// Command personalspace runs the PersonalSpace Dashboard.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Xeei/PersonalSpace/internal/config"
	"github.com/Xeei/PersonalSpace/internal/deepseek"
	"github.com/Xeei/PersonalSpace/internal/github"
	"github.com/Xeei/PersonalSpace/internal/githubapi"
	"github.com/Xeei/PersonalSpace/internal/googlecal"
	"github.com/Xeei/PersonalSpace/internal/homework"
	"github.com/Xeei/PersonalSpace/internal/homeworksync"
	"github.com/Xeei/PersonalSpace/internal/secrets"
	"github.com/Xeei/PersonalSpace/internal/server"
	"github.com/Xeei/PersonalSpace/internal/webui"
)

const usage = `Usage: personalspace <command> [flags]

Commands:
  serve          Run the Dashboard in the foreground
  auth google    Sign in to Google once so the Dashboard can read your calendars
  auth github    Store a read-only GitHub token for one owner (--owner <name>)
  auth deepseek  Store the DeepSeek API key for the Homework chat
  install        Start the Dashboard now and at every login
  uninstall      Stop the Dashboard and no longer start it at login

Run "personalspace <command> -h" for a command's flags.
`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "personalspace:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return errors.New("no command given")
	}
	switch args[0] {
	case "serve":
		return serve(args[1:], stdout, stderr)
	case "auth":
		switch {
		case len(args) >= 2 && args[1] == "google":
			return authGoogle(args[2:], stdout, stderr)
		case len(args) >= 2 && args[1] == "github":
			return authGitHub(args[2:], stdout, stderr)
		case len(args) >= 2 && args[1] == "deepseek":
			return authDeepSeek(args[2:], stdout, stderr)
		}
		fmt.Fprint(stderr, usage)
		return errors.New(`"auth" needs a service: personalspace auth google, personalspace auth github --owner <name>, or personalspace auth deepseek`)
	case "install":
		return install(args[1:], stdout, stderr)
	case "uninstall":
		return uninstall(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return nil
	default:
		fmt.Fprint(stderr, usage)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func serve(args []string, stdout, stderr io.Writer) error {
	defaultPath, err := config.DefaultPath()
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultPath, "path to the config file")
	if err := flags.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	homeworkPath, err := homework.DefaultPath()
	if err != nil {
		return err
	}
	ln, err := server.Listen(cfg.Port)
	if err != nil {
		return fmt.Errorf("listening on port %d: %w", cfg.Port, err)
	}

	google := &googlecal.Source{Store: secrets.Keychain{}}
	homeworkStore := homework.NewStore(homeworkPath)
	var homeworkSync *homeworksync.Syncer
	if cfg.Homework.GoogleCalendar {
		homeworkSync = homeworksync.New(homeworkStore, &googlecal.Homework{Source: google}, time.Now)
	}

	srv := &http.Server{
		Handler: server.New(server.Options{
			Frontend:     webui.FS(),
			Calendar:     google,
			CalendarIDs:  cfg.Calendar.IDs,
			GitHub:       githubOwners(cfg.GitHub.Owners),
			Homework:     homeworkStore,
			HomeworkSync: homeworkSync,
			Assistant:    &deepseek.Assistant{Store: secrets.Keychain{}},
			ChatModel:    &deepseek.Model{Store: secrets.Keychain{}},
			Now:          time.Now,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if homeworkSync != nil {
		go homeworkSync.Run(ctx)
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	fmt.Fprintf(stdout, "PersonalSpace Dashboard on http://%s\n", ln.Addr())

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// githubOwners builds one GitHub Source per configured owner, each reading that
// owner's token from Keychain.
func githubOwners(names []string) []github.Owner {
	owners := make([]github.Owner, 0, len(names))
	for _, name := range names {
		owners = append(owners, github.Owner{Name: name, Source: &githubapi.Source{Owner: name, Store: secrets.Keychain{}}})
	}
	return owners
}
