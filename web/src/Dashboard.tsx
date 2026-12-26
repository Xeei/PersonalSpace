import type { ReactNode } from 'react';
import { Navigate, Route, Routes } from 'react-router';
import { CalendarWidget } from './CalendarWidget';
import { DashboardChat } from './DashboardChat';
import { GitHubWidget } from './GitHubWidget';
import { HomeworkPage } from './HomeworkPage';
import { AutoRefresh } from './refresh';
import { Sidebar } from './Sidebar';

/** The whole Dashboard: the sidebar and the page for the current address, refreshed every 5 minutes. */
export function Dashboard() {
  return (
    <AutoRefresh>
      <DashboardLayout />
    </AutoRefresh>
  );
}

function DashboardLayout() {
  return (
    <div className="dashboard">
      <aside className="dashboard-sidebar">
        <Sidebar />
      </aside>
      <Routes>
        <Route
          path="/"
          element={
            <Page name="Overview" eyebrow="Overview" title={todayLabel()}>
              <div className="overview-widgets">
                <CalendarWidget short />
                <GitHubWidget short />
              </div>
            </Page>
          }
        />
        <Route
          path="/calendar"
          element={
            <Page name="Calendar" eyebrow={todayLabel()} title="Calendar">
              <div className="page-widget">
                <CalendarWidget />
              </div>
            </Page>
          }
        />
        <Route
          path="/github"
          element={
            <Page name="GitHub" eyebrow={todayLabel()} title="GitHub">
              <div className="page-widget">
                <GitHubWidget />
              </div>
            </Page>
          }
        />
        <Route
          path="/homework"
          element={
            <Page name="Homework" eyebrow={todayLabel()} title="Homework">
              <HomeworkPage />
            </Page>
          }
        />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
      <DashboardChat />
    </div>
  );
}

function Page(props: { name: string; eyebrow: string; title: string; children?: ReactNode }) {
  return (
    <main className="page" aria-label={props.name}>
      <header className="page-header">
        <p className="page-eyebrow">{props.eyebrow}</p>
        <h1 className="page-title">{props.title}</h1>
      </header>
      {props.children}
    </main>
  );
}

/** Today in the Mac's time zone, as the design writes it: "Monday, 21 December". */
function todayLabel(): string {
  const now = new Date();
  const weekday = now.toLocaleDateString('en-GB', { weekday: 'long' });
  const dayMonth = now.toLocaleDateString('en-GB', { day: 'numeric', month: 'long' });
  return `${weekday}, ${dayMonth}`;
}
