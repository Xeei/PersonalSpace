import type { ReactNode } from 'react';

/** A message that fills a Widget's body: empty, not set up, unavailable. */
export function WidgetMessage(props: { icon: ReactNode; title: string; accent?: boolean; children?: ReactNode }) {
  return (
    <div className="widget-message">
      <span className={props.accent ? 'widget-message-icon widget-message-icon-accent' : 'widget-message-icon'}>
        {props.icon}
      </span>
      <h3>{props.title}</h3>
      {props.children}
    </div>
  );
}
