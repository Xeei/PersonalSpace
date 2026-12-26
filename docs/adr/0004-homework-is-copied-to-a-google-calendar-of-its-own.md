# Homework is copied one way to a Google calendar of its own

The owner wants to see Homework on their phone, but the Dashboard is reachable only from the Mac (ADR 0001). Google Calendar is already on the phone, so the Dashboard copies Homework with a due date there. This is the first thing it changes outside the Mac.

The copy goes one way. Homework on the Mac is what counts, and the calendar is made to match it by comparing everything after each change, at start and every 15 minutes. Two-way copying would need rules for conflicting changes, and an event can't hold everything Homework has, such as its priority.

It uses its own calendar, named Homework, instead of the owner's main one. That allows the `calendar.app.created` permission, with which the Dashboard can only change calendars it made. A mistake in the code or a stolen sign-in can't change or delete the owner's other events. The owner can also hide or delete the whole calendar at once.

## Consequences

- The owner has to sign in to Google again to allow it. Until then everything else works as before, and the Homework page says what to do.
- Changes made to these events on the phone are overwritten. Events the owner adds to that calendar are left alone, because only events that carry a Homework ID are touched.
- Saving Homework never waits for Google. The page says whether the copy is done.
- Course names, titles and notes of Homework with a due date are stored by Google.
- If `homework.json` is lost, the Dashboard no longer knows its calendar and makes a second one. The owner deletes the old one.
