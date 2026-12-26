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

**Homework**:
One piece of university work the owner has to do, noted with its title and optionally a course, due date, priority and notes. It is kept by the Dashboard itself, not read from a Source.
_Avoid_: Task, todo, assignment

**Homework calendar**:
The Google calendar, named Homework, that the Dashboard made and keeps matching Homework, so the owner sees it on their phone. It is a copy, not a Source: nothing is read back from it into Homework.
_Avoid_: Sync calendar, university calendar

**Chat**:
The one conversation, open from every page, that answers the owner's questions about their calendar, GitHub work and Homework. It only looks; the separate Homework chat adds Homework.
_Avoid_: Assistant, bot, copilot

**Draft**:
The Homework details collected so far in the Homework chat, not saved until the owner agrees to them.
_Avoid_: Proposal, pending item

**Stale**:
The condition of a Widget that is showing its last good information because its Source could not be reached.
_Avoid_: Cached, offline, error

**Unavailable**:
The condition of a Widget whose Source has not supplied any information since the Dashboard last started, so there is nothing to show, not even Stale information.
_Avoid_: Error, failed, broken
