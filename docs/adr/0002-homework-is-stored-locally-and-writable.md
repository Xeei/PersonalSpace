# Homework is stored on this Mac, and is the only thing the Dashboard changes

Everything else on the Dashboard is read from a Source and is read-only. (ADR 0004 adds a copy of Homework in Google Calendar.) Homework has no Source: the owner writes it down in the Dashboard itself, so the Dashboard has to store it and accept changes. It lives in one JSON file, `~/Library/Application Support/personalspace/homework.json`. We chose a file over a database because one person's homework is a short list, and a file needs no dependency and is easy to read and back up.

The owner adds homework by chatting with DeepSeek, which they already have an API key for, rather than answering a fixed list of questions. The model only ever proposes a draft: an item is saved only after the owner has seen exactly that draft and agreed.

## Consequences

- Listening on `127.0.0.1` (ADR 0001) doesn't stop another website from making the owner's browser send requests here. Now that requests can change something and cost money, the server refuses cross-origin requests and any host name other than `127.0.0.1` or `localhost`.
- Homework chat messages, the current draft and the names of earlier courses are sent to DeepSeek. The rest of the homework, and everything from Calendar and GitHub, is not. (ADR 0003 changes this for the Chat.)
- Without DeepSeek the list still works, but nothing can be added.
