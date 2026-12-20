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

1. In Google Cloud Console, create a project, enable the **Google Calendar API**, and configure the OAuth consent screen (Google Auth Platform) as **External**, with the `.../auth/calendar.readonly` scope.
2. Publish the app: on the [Audience](https://console.cloud.google.com/auth/audience) page, under **Publishing status**, click **Publish app**. Skip verification. In production the sign-in keeps working; in Testing it expires after 7 days.
3. Create an OAuth client of type **Desktop app** and download its JSON.
4. Run `bin/personalspace auth google --client-file <path to the JSON>`. It stores the client ID and secret in Keychain and opens the browser to sign in. Google warns that it hasn't verified the app: click **Advanced**, then **Go to PersonalSpace (unsafe)**. Delete the JSON afterwards.

To sign in again later, run `bin/personalspace auth google`. It reuses the client stored in Keychain.

**"Access blocked: PersonalSpace has not completed the Google verification process" (Error 403: access_denied)** means the app is still in Testing. Publish it as in step 2, then run `bin/personalspace auth google` again.
