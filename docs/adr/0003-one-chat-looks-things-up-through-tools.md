# One Chat answers about the whole Dashboard, by asking for tools

The owner wants one AI chat that understands everything on the Dashboard. DeepSeek can't reach the owner's information, and sending all of it with every question would share far more than most questions need. So the model gets a list of tools, asks for the ones a question needs, and the Dashboard runs them and sends back the results. This replaces the consequence in ADR 0002 that nothing from Calendar and GitHub goes to DeepSeek.

We chose this over a vector database because the information is short and has exact dates and statuses: search by similar meaning could miss an item that is due. Searching many long files would be a reason to add one, as one more tool.

## Consequences

- Event titles and times, homework, and titles and statuses of GitHub work go to DeepSeek when a question needs them. Links, meeting links, declined events, secrets and an organization's GitHub work never do. Code enforces that, not the prompt.
- The Chat can look at the calendar 6 months ahead, further than the Calendar Widget, so it asks Google itself instead of using the Widget's cache.
- Other people write event and issue titles, which could try to instruct the model. The tools only read, so the worst result is a wrong answer.
- Whether answers are right depends on the prompt and the model, which ordinary tests can't tell. `make eval-chat` asks the real DeepSeek 20 questions about invented information, and at least 18 must be right.
