# PersonalSpace

A private, single-user dashboard that gathers the owner's day-to-day information from outside services onto one page.

## Language

**Dashboard**:
The private app the owner opens to see their information; it has an Overview and one page per Widget, reached from a sidebar.
_Avoid_: Start page, home, homepage

**Overview**:
The Dashboard page that opens first and shows a short version of every Widget together.
_Avoid_: Home, summary, landing page

**Widget**:
One self-contained block on the Dashboard that shows one kind of information, such as today's calendar or GitHub activity.
_Avoid_: Panel, card, tile, block

**Source**:
An outside service that a Widget reads its information from, such as Google Calendar or GitHub.
_Avoid_: Integration, provider, API

**Stale**:
The condition of a Widget that is showing its last good information because its Source could not be reached.
_Avoid_: Cached, offline, error

**Unavailable**:
The condition of a Widget whose Source has not supplied any information since the Dashboard last started, so there is nothing to show, not even Stale information.
_Avoid_: Error, failed, broken
