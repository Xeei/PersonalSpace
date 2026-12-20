# PersonalSpace

A private Dashboard for one person, opened as the browser's start page on a Mac. It shows today's Google Calendar events and, later, GitHub work, and is reachable only from `127.0.0.1`.

## Build and run

```sh
make build                 # bin/personalspace, with the frontend bundled in
bin/personalspace serve    # http://127.0.0.1:8765
```

## Settings

`~/.config/personalspace/config.toml` holds settings, never secrets. Every key is optional:

```toml
port = 8765

[calendar]
ids = ["primary", "team@group.calendar.google.com"]   # the calendars to show
```

## Connect Google Calendar

1. In Google Cloud Console, create a project, enable the **Google Calendar API**, and configure the OAuth consent screen with the `.../auth/calendar.readonly` scope. Set its publishing status to **In production**, so the sign-in doesn't expire after 7 days. The app stays unverified; click past the warning once when signing in.
2. Create an OAuth client of type **Desktop app** and download its JSON.
3. Run `bin/personalspace auth google --client-file <path to the JSON>`. It stores the client ID and secret in Keychain and opens the browser to sign in. Delete the JSON afterwards.

To sign in again later, run `bin/personalspace auth google`. It reuses the client stored in Keychain.
