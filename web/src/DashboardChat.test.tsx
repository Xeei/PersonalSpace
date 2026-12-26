import { act, fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { SLOW_AFTER_MS } from './chatParts';
import { Dashboard } from './Dashboard';
import { jsonResponse, stubApi } from './test/api';

function renderDashboard(path = '/') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <Dashboard />
    </MemoryRouter>,
  );
  return userEvent.setup();
}

const panel = () => screen.getByRole('region', { name: 'Chat' });
const field = () => screen.getByRole('textbox', { name: 'Your question' });

describe('Chat', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  test.each(['/', '/calendar', '/github', '/homework'])('opens on %s, ready to type, and Escape closes it', async (path) => {
    stubApi();
    const user = renderDashboard(path);
    expect(screen.queryByRole('region', { name: 'Chat' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Ask' }));
    expect(field()).toHaveFocus();

    await user.keyboard('{Escape}');
    expect(screen.queryByRole('region', { name: 'Chat' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Ask' })).toHaveFocus();
  });

  test('shows the answer and what it looked at, and sends the conversation with the next question', async () => {
    const answers = [
      { message: 'Football at 13:00.', lookedAt: ['Calendar'] },
      { message: 'Yes.', lookedAt: [] },
    ];
    const ask = vi.fn((_body: unknown) => answers.shift());
    stubApi({ 'POST /api/chat': ask });
    const user = renderDashboard();
    await user.click(screen.getByRole('button', { name: 'Ask' }));

    await user.type(field(), 'tomorrow?{Enter}');
    expect(await within(panel()).findByText('Football at 13:00.')).toBeInTheDocument();
    expect(within(panel()).getByText('Looked at Calendar')).toBeInTheDocument();

    await user.type(field(), 'sure?{Enter}');
    expect(await within(panel()).findByText('Yes.')).toBeInTheDocument();
    expect(ask).toHaveBeenLastCalledWith({
      messages: [
        { role: 'user', content: 'tomorrow?' },
        { role: 'assistant', content: 'Football at 13:00.' },
        { role: 'user', content: 'sure?' },
      ],
    });
    expect(within(panel()).getAllByText(/^Looked at/)).toHaveLength(1);
  });

  test('keeps the conversation while I move between pages, until I clear it', async () => {
    stubApi({ 'POST /api/chat': { message: 'Football at 13:00.', lookedAt: ['Calendar'] } });
    const user = renderDashboard();
    await user.click(screen.getByRole('button', { name: 'Ask' }));
    await user.click(within(panel()).getByRole('button', { name: "What's on tomorrow?" }));
    await within(panel()).findByText('Football at 13:00.');

    await user.click(screen.getByRole('link', { name: 'Homework' }));
    expect(screen.getByRole('main', { name: 'Homework' })).toBeInTheDocument();
    expect(within(panel()).getByText('Football at 13:00.')).toBeInTheDocument();

    await user.click(within(panel()).getByRole('button', { name: 'Clear' }));
    expect(within(panel()).queryByText('Football at 13:00.')).not.toBeInTheDocument();
  });

  test('without an API key it names the command and gives my question back', async () => {
    stubApi({
      'POST /api/chat': () =>
        jsonResponse({ problem: { message: 'No DeepSeek API key is stored', command: 'personalspace auth deepseek' } }, 503),
    });
    const user = renderDashboard();
    await user.click(screen.getByRole('button', { name: 'Ask' }));

    await user.type(field(), 'tomorrow?{Enter}');

    expect(await within(panel()).findByRole('alert')).toHaveTextContent('personalspace auth deepseek');
    expect(field()).toHaveValue('tomorrow?');
  });

  test('says when DeepSeek is slow, and Cancel gives my question back', async () => {
    vi.useFakeTimers();
    stubApi(); // the chat never answers
    renderDashboard();
    fireEvent.click(screen.getByRole('button', { name: 'Ask' }));
    fireEvent.change(field(), { target: { value: 'tomorrow?' } });
    fireEvent.click(within(panel()).getByRole('button', { name: 'Send' }));
    await act(() => vi.advanceTimersByTimeAsync(SLOW_AFTER_MS));

    fireEvent.click(within(panel()).getByRole('button', { name: 'Cancel' }));
    await act(() => vi.advanceTimersByTimeAsync(0));

    expect(field()).toHaveValue('tomorrow?');
    expect(within(panel()).queryByRole('alert')).not.toBeInTheDocument();
  });
});
