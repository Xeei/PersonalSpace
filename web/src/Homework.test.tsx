import { act, fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { SLOW_AFTER_MS } from './chatParts';
import type { ChatReply, HomeworkDetails, HomeworkItem } from './api';
import { Dashboard } from './Dashboard';
import { SYNC_CHECK_MS } from './HomeworkWidget';
import { jsonResponse, stubApi } from './test/api';

const details: HomeworkDetails = { title: '', course: '', dueDate: '', dueTime: '', notes: '', priority: '' };

function item(over: Partial<HomeworkItem>): HomeworkItem {
  return { ...details, id: over.title ?? 'x', priority: 'normal', done: false, isOverdue: false, ...over };
}

function envelope(open: HomeworkItem[], done: HomeworkItem[] = []) {
  return {
    state: open.length + done.length ? 'loaded' : 'empty',
    fetchedAt: '2026-12-21T14:12:00+07:00',
    data: { open, done },
  };
}

function reply(over: Partial<ChatReply>): ChatReply {
  return { message: '', draft: details, step: 'ask', suggestions: [], ...over };
}

function renderHomework() {
  render(
    <MemoryRouter initialEntries={['/homework']}>
      <Dashboard />
    </MemoryRouter>,
  );
  return userEvent.setup();
}

const chat = () => screen.getByRole('region', { name: 'Homework chat' });
const messageField = () => screen.getByRole('textbox', { name: 'Your message' });

describe('Homework list', () => {
  test('shows each item with its course, due date, notes and how soon it is due', async () => {
    stubApi({
      '/api/homework': envelope([
        item({ title: 'Essay', isOverdue: true, daysLeft: -1, dueDate: '2026-12-20' }),
        item({ title: 'Lab 3', course: 'Physics', notes: 'graphs', priority: 'high', daysLeft: 1, dueDate: '2026-12-22', dueTime: '17:00' }),
        item({ title: 'Reading' }),
      ]),
    });
    renderHomework();

    const rows = within(await screen.findByRole('list', { name: 'Homework to do' })).getAllByRole('listitem');

    expect(rows[0]).toHaveTextContent('Overdue');
    for (const text of ['Physics', 'Lab 3', 'Tue, 22 Dec 2026, 17:00', 'graphs', 'Tomorrow', 'High priority']) {
      expect(rows[1]).toHaveTextContent(text);
    }
    expect(rows[2]).not.toHaveTextContent('days');
  });

  test('says so when there is nothing to do', async () => {
    stubApi({ '/api/homework': envelope([]) });
    renderHomework();

    expect(await screen.findByText('No homework to do')).toBeInTheDocument();
  });

  test('says so when the homework could not be read', async () => {
    stubApi({ '/api/homework': { state: 'unavailable' } });
    renderHomework();

    expect(await screen.findByText("Homework couldn't be read")).toBeInTheDocument();
  });

  test('ticking an item marks it done', async () => {
    const routes: Record<string, unknown> = { '/api/homework': envelope([item({ title: 'Essay' })]) };
    const patch = vi.fn(() => {
      routes['/api/homework'] = envelope([], [item({ title: 'Essay', done: true })]);
      return new Response(null, { status: 204 });
    });
    routes['PATCH /api/homework/Essay'] = patch;
    stubApi(routes);
    const user = renderHomework();

    await user.click(await screen.findByRole('checkbox', { name: 'Essay is done' }));

    expect(patch).toHaveBeenCalledWith({ done: true });
    expect(await screen.findByText('Done (1)')).toBeInTheDocument();
  });

  test('deletes an item only after asking', async () => {
    const remove = vi.fn(() => new Response(null, { status: 204 }));
    stubApi({ '/api/homework': envelope([item({ title: 'Essay' })]), 'DELETE /api/homework/Essay': remove });
    const confirm = vi.fn(() => false);
    vi.stubGlobal('confirm', confirm);
    const user = renderHomework();
    const button = await screen.findByRole('button', { name: 'Delete Essay' });

    await user.click(button);
    expect(remove).not.toHaveBeenCalled();

    confirm.mockReturnValue(true);
    await user.click(button);
    expect(remove).toHaveBeenCalledOnce();
  });
});

describe('Homework in Google Calendar', () => {
  afterEach(() => vi.useRealTimers());

  const note = () => screen.findByRole('status', { name: 'Google Calendar' });
  const withSync = (calendarSync: string) => {
    const e = envelope([item({ title: 'Essay' })]);
    return { ...e, data: { ...e.data, calendarSync } };
  };

  test('says when homework is in the calendar', async () => {
    stubApi({ '/api/homework': withSync('synced') });
    renderHomework();

    expect(await note()).toHaveTextContent('Homework with a due date is in your Google calendar “Homework”');
  });

  test('names the command when I have to sign in', async () => {
    stubApi({ '/api/homework': withSync('signIn') });
    renderHomework();

    expect(await note()).toHaveTextContent('Run personalspace auth google in Terminal');
  });

  test('says when Google could not be updated', async () => {
    stubApi({ '/api/homework': withSync('failed') });
    renderHomework();

    expect(await note()).toHaveTextContent('Your homework is saved here');
  });

  test('says nothing when the copy is turned off', async () => {
    stubApi({ '/api/homework': envelope([item({ title: 'Essay' })]) });
    renderHomework();
    await screen.findByText('Essay');

    expect(screen.queryByRole('status', { name: 'Google Calendar' })).not.toBeInTheDocument();
  });

  test('looks again until the copy is finished, then stops', async () => {
    vi.useFakeTimers();
    const answers = [withSync('waiting'), withSync('waiting')];
    const list = vi.fn(() => answers.shift() ?? withSync('synced'));
    stubApi({ '/api/homework': list });
    renderHomework();
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(screen.getByRole('status', { name: 'Google Calendar' })).toHaveTextContent('Copying to Google Calendar…');

    await act(() => vi.advanceTimersByTimeAsync(SYNC_CHECK_MS));
    await act(() => vi.advanceTimersByTimeAsync(SYNC_CHECK_MS));
    expect(screen.getByRole('status', { name: 'Google Calendar' })).toHaveTextContent('is in your Google calendar');

    await act(() => vi.advanceTimersByTimeAsync(5 * SYNC_CHECK_MS));
    expect(list).toHaveBeenCalledTimes(3);
  });
});

describe('Homework chat', () => {
  const lab: HomeworkDetails = { ...details, title: 'Lab 3', course: 'Physics', dueDate: '2026-12-25', priority: 'high' };

  test('asks for what is missing, shows the draft, and saves it when I press Save', async () => {
    const replies = [
      reply({ message: 'Which course?', draft: { ...details, title: 'Lab 3' }, suggestions: ['Physics'] }),
      reply({ message: 'Save it?', draft: lab, step: 'confirm', suggestions: ['Yes'] }),
    ];
    const ask = vi.fn((_body: unknown) => replies.shift());
    const routes: Record<string, unknown> = { '/api/homework': envelope([]), 'POST /api/homework/chat': ask };
    const add = vi.fn((_body: unknown) => {
      routes['/api/homework'] = envelope([item(lab)]);
      return jsonResponse(item(lab), 201);
    });
    routes['POST /api/homework'] = add;
    stubApi(routes);
    const user = renderHomework();

    await user.type(messageField(), 'lab 3{Enter}');
    expect(await within(chat()).findByText('Which course?')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save homework' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Physics' }));
    expect(await within(chat()).findByText('Save it?')).toBeInTheDocument();
    expect(ask).toHaveBeenLastCalledWith({
      messages: [
        { role: 'user', content: 'lab 3' },
        { role: 'assistant', content: 'Which course?' },
        { role: 'user', content: 'Physics' },
      ],
      draft: { ...details, title: 'Lab 3' },
      confirming: false,
    });
    expect(chat()).toHaveTextContent('Fri, 25 Dec 2026');
    expect(add).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: 'Save homework' }));
    expect(add).toHaveBeenCalledWith(lab);
    expect(await within(chat()).findByText(/^Saved “Lab 3”/)).toBeInTheDocument();
    expect(await screen.findByRole('list', { name: 'Homework to do' })).toHaveTextContent('Lab 3');
    expect(screen.queryByRole('button', { name: 'Save homework' })).not.toBeInTheDocument();
  });

  test('saves when I agree in the chat', async () => {
    const add = vi.fn(() => jsonResponse(item(lab), 201));
    stubApi({
      '/api/homework': envelope([]),
      'POST /api/homework/chat': reply({ draft: lab, step: 'save' }),
      'POST /api/homework': add,
    });
    const user = renderHomework();

    await user.type(messageField(), 'yes{Enter}');

    expect(await within(chat()).findByText(/^Saved “Lab 3”/)).toBeInTheDocument();
    expect(add).toHaveBeenCalledOnce();
  });

  test('without an API key it names the command and gives my message back', async () => {
    stubApi({
      '/api/homework': envelope([]),
      'POST /api/homework/chat': () =>
        jsonResponse({ problem: { message: 'No DeepSeek API key is stored', command: 'personalspace auth deepseek' } }, 503),
    });
    const user = renderHomework();

    await user.type(messageField(), 'lab 3{Enter}');

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('No DeepSeek API key is stored');
    expect(alert).toHaveTextContent('personalspace auth deepseek');
    expect(messageField()).toHaveValue('lab 3');
  });

  test('keeps the draft when saving fails, so I can try again', async () => {
    stubApi({
      '/api/homework': envelope([]),
      'POST /api/homework/chat': reply({ message: 'Save it?', draft: lab, step: 'confirm' }),
      'POST /api/homework': () => jsonResponse({ problem: { message: "The homework file couldn't be updated" } }, 500),
    });
    const user = renderHomework();
    await user.type(messageField(), 'lab 3{Enter}');

    await user.click(await screen.findByRole('button', { name: 'Save homework' }));

    expect(await screen.findByRole('alert')).toHaveTextContent("couldn't be updated");
    expect(screen.getByRole('button', { name: 'Save homework' })).toBeEnabled();
    expect(chat()).toHaveTextContent('Physics');
  });

  describe('when DeepSeek is slow', () => {
    afterEach(() => {
      vi.useRealTimers();
    });

    test('says so, and Cancel gives my message back', async () => {
      vi.useFakeTimers();
      stubApi({ '/api/homework': envelope([]) }); // the chat never answers
      renderHomework();
      fireEvent.change(messageField(), { target: { value: 'lab 3' } });
      fireEvent.click(screen.getByRole('button', { name: 'Send' }));

      await act(() => vi.advanceTimersByTimeAsync(SLOW_AFTER_MS - 1));
      expect(screen.queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument();
      await act(() => vi.advanceTimersByTimeAsync(1));
      expect(chat()).toHaveTextContent('DeepSeek is slow right now');

      fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
      await act(() => vi.advanceTimersByTimeAsync(0));

      expect(messageField()).toHaveValue('lab 3');
      expect(screen.getByRole('button', { name: 'Send' })).toBeEnabled();
      expect(chat()).not.toHaveTextContent('slow right now');
      expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    });
  });

  test('Start over clears the conversation and the draft', async () => {
    stubApi({
      '/api/homework': envelope([]),
      'POST /api/homework/chat': reply({ message: 'Save it?', draft: lab, step: 'confirm' }),
    });
    const user = renderHomework();
    await user.type(messageField(), 'lab 3{Enter}');
    await screen.findByText('Save it?');

    await user.click(screen.getByRole('button', { name: 'Start over' }));

    expect(screen.queryByText('Save it?')).not.toBeInTheDocument();
    expect(chat()).not.toHaveTextContent('Physics');
  });
});
