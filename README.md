# PersonalSpace

A private Dashboard for one person, opened as the browser's start page on a Mac. It shows Google Calendar events, GitHub work and university homework, copies the homework to Google Calendar, and is reachable only from `127.0.0.1`.

## Build and run

```sh
make build                 # bin/personalspace, with the frontend bundled in
bin/personalspace serve    # http://127.0.0.1:8765
```

## Start at login

```sh
bin/personalspace install     # runs the Dashboard now and at every login
bin/personalspace uninstall   # stops it and removes it from login
```

`install` writes a launchd user agent, `~/Library/LaunchAgents/com.github.xeei.personalspace.plist`, that runs `<this program> serve`. It starts the Dashboard again if it crashes, and its output goes to `~/Library/Logs/personalspace.log`. Both commands are safe to run twice. The agent runs the program from where it was when you installed it, so after moving it, run `install` again. While the agent runs, stop it before running `serve` yourself, because both use the same port.

## Settings

`~/.config/personalspace/config.toml` holds settings, never secrets. Every key is optional:

```toml
port = 8765

[calendar]
ids = ["primary", "team@group.calendar.google.com"]   # the calendars to show

[github]
owners = ["your-username", "your-org"]   # your account and each organization to include

[homework]
google_calendar = true   # false stops copying homework to Google Calendar
```

## Connect Google Calendar

1. In Google Cloud Console, create a project, enable the **Google Calendar API**, and configure the OAuth consent screen (Google Auth Platform) as **External**, with the `.../auth/calendar.readonly` and `.../auth/calendar.app.created` scopes. The first reads your calendars. The second lets the Dashboard make a calendar for homework and change only calendars it made.
2. Publish the app: on the [Audience](https://console.cloud.google.com/auth/audience) page, under **Publishing status**, click **Publish app**. Skip verification. In production the sign-in keeps working; in Testing it expires after 7 days.
3. Create an OAuth client of type **Desktop app** and download its JSON.
4. Run `bin/personalspace auth google --client-file <path to the JSON>`. It stores the client ID and secret in Keychain and opens the browser to sign in. Google warns that it hasn't verified the app: click **Advanced**, then **Go to PersonalSpace (unsafe)**. Tick every box on the next page. Delete the JSON afterwards.

To sign in again later, run `bin/personalspace auth google`. It reuses the client stored in Keychain.

**"Access blocked: PersonalSpace has not completed the Google verification process" (Error 403: access_denied)** means the app is still in Testing. Publish it as in step 2, then run `bin/personalspace auth google` again.

## Ask your Dashboard

**Ask**, at the bottom right of every page, opens a chat that answers questions such as "Am I free Monday evening?" or "Can I finish the lab report before Friday?". It can look at your calendar up to 6 months ahead, your homework and your personal GitHub work, and can't change anything. Each answer says what it looked at. The conversation clears when you reload the page.

It uses the same DeepSeek API key as the Homework chat (see below). DeepSeek gets your questions and only what is looked up to answer them: event titles and times, homework, and titles and statuses of pull requests and issues. It never gets links, meeting links or an organization's GitHub work.

`make eval-chat` checks the answers: 20 questions to the real DeepSeek about invented information, for about a cent.

## Homework

The Homework page lists what's still to do, and a chat adds to it: say what you got, answer its questions, check the draft and save. The chat uses DeepSeek and needs an API key from [platform.deepseek.com](https://platform.deepseek.com/api_keys):

```sh
bin/personalspace auth deepseek
```

It asks for the key with hidden input and stores it in Keychain. The running Dashboard uses it straight away. Your chat messages, the draft and the names of your courses are sent to DeepSeek.

Homework is kept in `~/Library/Application Support/personalspace/homework.json`. Back up that file to keep a copy.

### Homework on your phone

Homework with a due date is copied to a Google calendar named **Homework**, which the Dashboard makes the first time. You see it wherever you see Google Calendar. If you signed in to Google before this existed, run `bin/personalspace auth google` again and tick every box. If the calendar doesn't show on your phone, turn on **Homework** in the Google Calendar app's menu.

- Homework with a due time takes the half hour before it, with reminders 1 day and 2 hours before. Without a time it takes the whole day, with a reminder at 18:00 the evening before.
- Ticked homework stays, marked ✓ and without reminders. Deleted homework goes away.
- The copy goes one way. Change homework on the Dashboard: changes you make to its events in Google Calendar are overwritten. Events you add to that calendar yourself are left alone.
- Changes are copied within seconds while the Dashboard runs. If Google can't be reached, the copy is tried again at least every 15 minutes.

To stop, set `google_calendar = false`, restart the Dashboard and delete the calendar in Google Calendar.

## Connect GitHub

Each owner in `[github] owners` needs its own token, because a fine-grained token covers one owner. For each owner, create a token at [Settings → Developer settings → Fine-grained tokens](https://github.com/settings/personal-access-tokens/new) with exactly these settings:

- **Resource owner:** that owner (your account, or the organization).
- **Expiration:** your choice. When the token expires, the GitHub Widget shows Not set up for that owner and names the command to run again.
- **Repository access:** All repositories (or only the ones you want on the Dashboard).
- **Repository permissions**, all **Read-only**:
  - **Pull requests**: review requests and your pull requests
  - **Issues**: issues assigned to you
  - **Commit statuses**: CI results that report as commit statuses
  - **Actions**: GitHub Actions workflow runs on your pull requests
  - **Metadata**: selected automatically
- **Organization permissions** (organization tokens only): **Projects**, **Read-only**, for the Status tag on assigned issues.
- No account permissions.

An organization that requires approval for fine-grained tokens has to approve it before it works. As an organization admin, approve it under the organization's **Settings → Personal access tokens → Pending requests**.

Then store it:

```sh
bin/personalspace auth github --owner <owner>
```

It asks for the token with hidden input, so the token never appears on screen or in shell history, and stores it in Keychain. The running Dashboard picks it up within a minute. To replace a token, run the command again.

Assigned issues show their **Status** from each GitHub Project they're in. Fine-grained tokens can't read projects owned by a user account, so issues tracked only in personal projects show no Status tag. Without the Projects permission, issues show no tag and `serve` logs GitHub's error.

CI status covers commit statuses and GitHub Actions: a failed, timed-out or cancelled run counts as failing, a skipped one doesn't. Fine-grained tokens can't read check runs from other CI apps, so a pull request checked only by such an app shows **No checks**. If GitHub refuses a token (expired or revoked), the Widget says so and names the command to store a new one.
