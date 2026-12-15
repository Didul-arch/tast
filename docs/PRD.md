# Progress tracker: PRD and feature list

Dec 14, 2026 · @Deedol

The MVP is one web app where you keep tasks and documents under projects, split a big project into sub-projects, and see every project's progress and next step on one screen. You invite people into a project to work on it with you, and each person's Inbox tells them what changed for them. Per-project planning (blocked-by links, a Gantt chart and uploaded files) follows straight after as MVP 2. Everything else waits until that core is in daily use.

## 1. Problem

You run many things at once: coursework, the thesis, the internship logbook, the KKN village website and several side projects. Tasks and notes for them sit in different places, so no single view answers "where does each thing stand, and what do I do next?".

Plain to-do apps track single tasks, not the progress of the bigger thing the tasks belong to. Note apps hold context but don't tell you what's stalled.

Some of it is group work, where you also need to know who is doing what, and the usual answer is a chat thread that scrolls away.

## 2. Target user

- **Primary:** you, on a laptop and a phone, running personal projects and group work.
- **Collaborators:** people you invite into one project, like a group-assignment team or a friend on a side project. They make an account, see only the projects they were invited to, and work on tasks there.
- **Later, maybe:** other students or solo builders who start their own projects.
- **Not in v1:** organisations, admin consoles, clients, billing.

## 3. Goals and non-goals

| Goal | How you'd know | Phase |
| --- | --- | --- |
| G1. Capture a task or note fast from any screen | One shortcut or one tap, then type and Enter | MVP |
| G2. See every active project's progress and next step on one screen | Dashboard shows % done, next task, deadline, last activity and number of sub-projects | MVP |
| G3. Know what to do today without rereading lists | A Today view you fill in the morning | MVP |
| G4. Share a project and see who is doing what | Invite by link; every task shows who it is assigned to and who assigned it; filter a project by person; each project has an activity feed | MVP |
| G5. Hear what changed for you without opening every project | An Inbox of notifications: assigned to you, ready to start, deadline changed, file linked, invited or removed | MVP |
| G6. Break a big project down and work it your way | Sub-projects one level deep, custom statuses, list and board views | MVP |
| G7. Plan the order and dates of a project's work | Start dates, blocked-by links and a Gantt chart per project | MVP 2 |
| G8. Keep a project's files next to its tasks | Markdown notes, PDFs and images in the project, linked to tasks | MVP 2 |
| G9. Look back each week at what moved and what stalled | A weekly review page | After MVP 2 |

Non-goals for v1:

- Organisation-level teams, admin consoles and fine-grained permissions.
- Live co-editing (two people typing in one note) and live presence. Other people's changes show on refresh or within a few seconds.
- Native mobile apps. Responsive web (and later a PWA) covers the phone.
- AI features and time tracking.
- Blocked-by links and a Gantt chart across projects. Both work inside one project (with its sub-projects) for now.
- Sub-projects inside sub-projects. One level only.
- Replacing Notion or Docs. Notes stay simple.
- Offline-first sync.

## 4. Core concepts (data model in plain words)

Eight things exist. Everything else is a view on them.

| Concept | What it is | Key fields |
| --- | --- | --- |
| User | Anyone with an account | name, email, sign-in |
| Project | Something you're moving forward, like the thesis or a group assignment. A sub-project is a project with a parent | name, description, status (active, paused, done), optional deadline, optional parent (one level only) |
| Membership | Who can open a project, and as what | user, top-level project, role (owner or member) |
| Status | One step in a project's workflow, like To do or In review | top-level project, name, colour, order, counts as done (yes or no) |
| Task | One action someone can finish | title, description, status, start date, deadline, Today flag, project, assignee, assigner, blocked by (other tasks), linked documents |
| Document | A Markdown note, PDF or image kept in a project | name, type, note text or file, project, author, linked tasks |
| Activity | One line per change in a project, written automatically | who, what changed, when |
| Notification | One line in someone's Inbox about a change that concerns them | recipient, kind, task or project, read or unread, when |

Seven rules keep it simple:

1. **Every task belongs to a project.** Quick add puts it in the project you're in, or the one you used last (D11). A personal project is just a project with only you in it.
2. **Progress is calculated, not typed.** Progress = tasks in a status marked "counts as done" / all tasks. A project's figure includes its sub-projects' tasks. It can't go stale because nobody has to update it.
3. **Access follows the project.** You see a project's tasks and documents only if you are a member. The owner invites and removes people and can delete the project; members do everything else.
4. **Sub-projects share their parent's members and statuses.** Access is checked on the top-level project, so joining a project gives you all its sub-projects, and a board column means the same thing everywhere in it.
5. **Blocked-by links stay inside one top-level project and never loop.** The server refuses a link that would make A wait on B while B waits on A, directly or through other tasks. A task whose blockers are all done is ready to start. A task starts after the open tasks it waits on end: when one of them runs later, the task and everything waiting on it move later by the same days, keeping their length. Nothing moves earlier on its own.
6. **The assigner is recorded, not picked.** Whoever sets or changes the assignee is saved as the assigner, so "Assigned by me" can be trusted.
7. **Every change writes one activity line.** That line powers last activity, the stalled flag, the activity feed and the weekly review. A change that concerns a specific person also writes a notification to their Inbox.

The honest weakness of rule 2: ten tiny tasks and one huge task count the same. Milestones (later) or a manual % are the fixes. This is decision D1 below.

## 5. Key user flows

1. **Quick capture:** press N (desktop) or tap + (phone), type "Fix navbar on KKN site", press Enter. The project is already set to the one you're in, or the one you used last; change it if needed.
2. **Add a task with details:** on a project, press New task, or + on a board column. A window asks for title, description, start date, deadline, status, assignee, sub-project, order and files. Only the title is required. You are saved as the assigner automatically.
3. **Plan today:** open Today. It shows overdue and due-today tasks that are yours (assigned to you, or unassigned in a project where you're the only member). Flag a few more. Done.
4. **Check progress:** open the Dashboard. Each active project is a card with % done, the next open task, its deadline, days since last activity, its number of sub-projects and who's in it. Stalled ones stand out.
5. **Work a project:** open a project. If it has sub-projects, the list is grouped by sub-project, each with its progress and an Open link, and tasks outside any sub-project come last. If it has none, the list is grouped by status. Documents and activity sit beside the list (below it on a phone). Done tasks stay hidden until you press Show done.
6. **Open a sub-project:** press Open. It is the same page for just that part: its own title, description, progress and tasks, grouped by status, with a breadcrumb back to the parent.
7. **Filter:** status chips (All, To do, Doing and so on) with counts, plus a person filter: assigned to me, assigned by me, one member, or unassigned. Filters apply to the list, the board and the Gantt chart.
8. **Use the board:** switch to Board. Each status is a column, in the project's order. Drag a card to change its status, or press + on a column to add a task there.
9. **Change the statuses:** press Statuses. Rename, reorder (this is also the board's column order), add, and tick which ones count as done. A status that still has tasks can't be deleted until they are moved.
10. **Plan order and dates (MVP 2):** give tasks a start date and a deadline, and set their order without picking from a list: press Next step on a task (or type steps one after another in its window) and each new task waits on the one before and starts the day after it. A task's window shows what it comes after and what comes next; Wait for another task covers the rest. Switch to Gantt: one bar per task from start to deadline, grouped by sub-project, with an arrow from each blocker; a bar is dashed while it waits. When the last blocker is done, the waiting task's assignee gets a Ready to start notification.
11. **Keep documents (MVP 2):** in Documents, write a Markdown note or upload a PDF or image. Link it to tasks from the task window; each task shows a paperclip with its number of files.
12. **Invite people:** on a project, tap Share, copy the invite link and send it however you like. They sign in, land in the project (and all its sub-projects) as members, and you see them in the members list.
13. **Assign work:** pick a person on a task. They get an Assigned to you notification, the task shows on their Today when it's due, and the activity feed records who assigned it.
14. **Check the Inbox:** open Inbox to see what changed for you: assigned to you, ready to start, a deadline moved on something you wait on, a file linked to your task, a note edited, invited to or removed from a project. Unread ones come first; mark one or all as read, or filter to Assigned to me or Project access.
15. **Weekly review (after MVP 2):** see tasks done this week, projects with no activity for 7 days, and tasks still blocked.

## 6. Constraints

- **Responsive, web first.** Works from a 360 px phone screen up to a wide desktop. Keyboard friendly on desktop, thumb friendly on phone.
- **Board and Gantt need width.** A phone shows the list view only; the board and the Gantt chart appear from tablet width up.
- **Private by default.** Every project starts with only you in it. Nobody else sees it until they join through your invite.
- **Easy for invitees.** Someone you invite should get from link to project in under a minute (sign-in choice is D5).
- **Access checked on the server.** Every read and write checks membership of the top-level project; hiding a button in the UI is not protection. Uploaded files are served only to members, never from a public link.
- **Uploads have limits.** Markdown, PDF, PNG, JPG and WebP only, with a size cap per file (suggested 20 MB).
- **Simple, modern look.** Few elements per screen, plain words, one accent colour, clear type. A first-time invitee should understand any screen without help.
- **Few dependencies.** Each new library, database or hosted service is a decision for you, not a default.
- **No lock-in.** You can export your projects as JSON from day one.
- **Any language in content.** UI in English; tasks and notes in English or Indonesian.

## 7. Success measures

- You use it on at least 5 days a week for 4 weeks in a row.
- Capture takes one shortcut or one tap plus typing.
- Every active project shows a next task (no project without a next step).
- At least one shared project has 2 or more people updating tasks in the same week.
- An invitee joins and finishes a task without asking you how.
- People act on Inbox notifications: most Assigned to you items are opened within a day.
- After MVP 2: at least one group project is planned with blocked-by links, and its Gantt chart is opened every week.
- After MVP 2: you do the weekly review in at least 3 of 4 weeks.

## 8. Open decisions

| # | Decision | Options | Choice or suggested default |
| --- | --- | --- | --- |
| D1 | How progress is measured | Task % only; milestones; manual % per project | Picked: task % in MVP (done = statuses marked "counts as done"), milestones later |
| D2 | How projects are grouped | Flat list; areas that hold projects; sub-projects | Picked: sub-projects, one level deep (14 Dec 2026). Areas maybe later |
| D3 | How notes are written | Plain Markdown text box with a preview; live-preview editor | Picked: plain Markdown text box (Obsidian-compatible syntax, see section 11); live-preview editor later |
| D4 | Stack and database | Your call. A single-file database like SQLite still handles a small group on one server; a hosted database matters if you want serverless hosting | Decide before building |
| D5 | Sign-in | Google sign-in; emailed sign-in link; email and password | Suggested: Google sign-in (no new password for invitees). Decide before building |
| D6 | Install as an app on your phone (PWA) | MVP; later | Suggested: later |
| D7 | How invites work | Invite link you share yourself; email invites (needs a mail service) | Suggested: invite link in MVP, email invites later |
| D8 | How fast others' changes and notifications show | On refresh or a check every few seconds; live updates over a socket | Suggested: check every few seconds in MVP, live later |
| D9 | Roles | Owner and member; add viewer and editor | Suggested: owner and member only |
| D10 | Markdown libraries | remark with plugins, or markdown-it; plus an HTML sanitizer | Suggested: one renderer, its Obsidian-syntax plugins and a sanitizer in MVP; editor, math and diagrams later. Decide before building |
| D11 | Where a task goes when you capture it outside a project | Required project field defaulting to the current or last used project; an automatic Personal project | Suggested: required field with that default. Decide before building |
| D12 | Where uploaded files are stored | The server's own disk; S3-compatible object storage | Suggested: server disk if D4 is one server, object storage if hosting is serverless. Decide before MVP 2 |
| D13 | Scope order | Everything in one MVP; MVP then MVP 2 | Suggested: two steps, as this document is written |

D1 to D3 are settled: D1 and D3 on 13 Dec 2026, D2 changed to sub-projects on 14 Dec 2026. The design uses the suggested defaults for D7 to D9, D11 and D13. D4, D5, D10 and D11 must be settled before building, and D12 before MVP 2.

## 9. Feature list

MVP = needed for G1 to G6. MVP 2 = per-project planning (G7 and G8), built right after the MVP. Later = clear value once both are in daily use. Maybe = nice idea, only if a real need shows up.

### Capture

| Feature | What it lets you do | Phase |
| --- | --- | --- |
| Quick add | Add a task or note from any screen with one shortcut or the + button; the project is filled in for you | MVP |
| Basic shortcuts | N for new, / for search, Esc to close | MVP |
| Inline syntax | Type "#thesis tomorrow" to set project and due date in the title | Later |
| Install to home screen (PWA) | Open it like an app on your phone | Later |
| Save a link | Paste a URL and keep it with its page title | Maybe |
| Voice capture | Speak a task on your phone | Maybe |

### Tasks

| Feature | What it lets you do | Phase |
| --- | --- | --- |
| Create, edit, complete, delete | The basics | MVP |
| Description | Say what the task is and what done looks like | MVP |
| Custom statuses | Each project picks its own steps, like To do, Doing, In review, Done, and which ones count as done | MVP |
| Due date | Know what's overdue and what's coming | MVP |
| Today flag | Pick what you'll do today | MVP |
| Assigner | See who gave you a task; recorded automatically | MVP |
| Start date | Say when work can begin; the Gantt chart needs it | MVP 2 |
| Blocked by | Mark a task as waiting on other tasks in the same project; get told when it is ready to start | MVP 2 |
| Files on a task | Link the project's notes, PDFs or images to a task | MVP 2 |
| Subtasks or checklist | Break a task into small steps | Later |
| Recurring tasks | Weekly logbook entry, weekly meeting prep | Later |
| Priority | Mark what matters most (the Today flag covers most of this) | Later |
| Drag to reorder | Put tasks in your own order | Later |
| Estimates | Guess hours per task | Maybe |
| Bulk edit | Move or reschedule many tasks at once | Maybe |

### Projects and progress

| Feature | What it lets you do | Phase |
| --- | --- | --- |
| Projects with status | Active, paused, done; done ones drop off the dashboard | MVP |
| Description | Say what the project is for in a line or two | MVP |
| Sub-projects | Split a project into parts, one level deep; each part has its own progress and page | MVP |
| Progress % | See how far along each project is, sub-projects included | MVP |
| Next step | See the next open task per project | MVP |
| Deadline and days left | See what's due soon | MVP |
| Last activity and stalled flag | Spot projects nobody touched for 7 days | MVP |
| Milestones | Track progress by big steps, not task count | Later |
| Progress updates | Write a short dated "what moved" line per project | Later |
| Areas | Group top-level projects, for example Kuliah or Side projects | Later |
| Progress history chart | See a project's % over time | Maybe |

### Documents

| Feature | What it lets you do | Phase |
| --- | --- | --- |
| Markdown notes | Write notes inside a project (personal notes live in a personal project) | MVP |
| Upload PDFs and images | Keep briefs, templates and sketches with the project | MVP 2 |
| Link documents to tasks | Keep context next to the work; a task shows how many files it has | MVP 2 |
| Note templates | Start a meeting note or logbook entry from a template | Later |
| Backlinks | Link notes to each other with \[\[note name\]\] | Maybe |
| Daily journal | One note per day | Maybe |

### Views

| Feature | What it lets you do | Phase |
| --- | --- | --- |
| Dashboard | All active projects as cards | MVP |
| Today | What you picked for today, plus overdue | MVP |
| Project page | One project's tasks, documents and activity; grouped by sub-project when it has them, by status when it doesn't | MVP |
| Sub-project page | The same page for one part of a project, with a breadcrumb back | MVP |
| Kanban board | One column per status, in the project's order; drag cards between columns | MVP |
| Status and person filters | Show one status, your tasks, tasks you assigned, one member's, or unassigned ones | MVP |
| Dark mode | Light and dark themes that follow the system setting by default, with a System, Light or Dark switch in Settings. Colours are planned as tokens, so each screen is built once | MVP |
| Gantt chart per project | Bars from start date to deadline, grouped by sub-project, with arrows from blocking tasks | MVP 2 |
| Upcoming | Next 7 days of due tasks | Later |
| Calendar view | Due tasks on a month grid | Later |
| Gantt across projects | Every project's tasks and deadlines on one time line | Later |

### Review and habits

| Feature | What it lets you do | Phase |
| --- | --- | --- |
| Weekly review page | See done this week, stalled projects, tasks still blocked | Later |
| Stats | Tasks done per week | Later |
| Habit tracker | Daily check-offs with streaks | Maybe |
| Focus timer | Pomodoro on a task | Maybe |

### Find and organise

| Feature | What it lets you do | Phase |
| --- | --- | --- |
| Search | Find any task or note by text | MVP |
| Tags | Label across projects, for example #waiting | Later |
| Saved filters across projects | "All doing tasks", "due this week in thesis" | Later |
| Command palette | Ctrl+K to jump anywhere or run any action | Later |

### Reminders

| Feature | What it lets you do | Phase |
| --- | --- | --- |
| Browser reminders | Get a push notice when a task is due | Later |
| Daily digest | Get today's list every morning (by email or Telegram) | Later |

### Data and account

| Feature | What it lets you do | Phase |
| --- | --- | --- |
| Sign in | Your own account; invitees make one to join | MVP |
| Export to JSON | Take your projects out anytime | MVP |
| Import from CSV | Bring existing lists in | Later |
| Automatic backups | Daily copy of the database | Later |
| Offline mode | Use it with no connection and sync later | Maybe |

### Collaboration

| Feature | What it lets you do | Phase |
| --- | --- | --- |
| Invite link | Share a project; whoever opens the link and signs in joins it and all its sub-projects as a member | MVP |
| Members list | See who is in a project; the owner can remove someone or reset the link | MVP |
| Owner and member roles | Owner manages people and can delete the project; members do the rest | MVP |
| Assignee and assigner on tasks | Say who is doing what, and see who asked them | MVP |
| Activity feed | See what changed in a project, by whom and when | MVP |
| Notifications inbox | See what changed for you: assigned to you, ready to start, deadline changed, file linked, invited or removed; mark as read | MVP |
| Comments on tasks | Talk about a task in place | Later |
| Mentions | @someone in a comment to send them a notification | Later |
| Email invites | Invite by typing an email address | Later |
| Live updates | See others' changes instantly | Later |
| Viewer role | Let someone look without editing | Later |
| Presence | See who else has the project open | Maybe |
| Live co-editing of notes | Type in the same note at the same time | Maybe |
| Teams or workspaces | Group people and many projects under one team | Maybe |

## 10. Integration ideas

Effort is a rough guess for one person: S is a day or two, M is about a week, L is several weeks.

| Integration | What it gives you | Effort | Phase |
| --- | --- | --- | --- |
| JSON export | Your data is never locked in | S | MVP |
| Markdown and CSV export or import | Move notes and lists in and out | S | Later |
| Google Calendar (one way, calendar feed link) | Due tasks show in your calendar | S | Later |
| Google Calendar (two way, API) | Move a task in the calendar and it updates here | L | Maybe |
| Google Drive links | Attach Drive files to a project as links | S | Later |
| Google Drive backup | Save the export to Drive automatically | M | Later |
| GitHub | Show a repo's issues and commits as project activity; count closed issues toward progress | M | Later |
| Telegram bot | Capture by messaging a bot; get the daily digest there | M | Later |
| Your own API and webhooks | Script it, or connect n8n or Zapier | S if the backend already has an API | Later |
| Phone share sheet (PWA share target) | Share a link or text from any app into a project | M | Later |
| Email in | Forward an email to turn it into a task | M | Maybe |
| Slack | Capture with a slash command | M | Maybe |
| WhatsApp | Like Telegram, but the business API needs approval and costs money | L | Maybe |
| Browser extension | Save the current page as a task or note | M | Maybe |
| Import from Todoist, Trello or Notion | Bring an old system in | M | Maybe |
| AI assistant | Summarise your week, split a project into tasks | M | Maybe (non-goal for v1) |

### Obsidian

Obsidian can't be embedded in a web app: it is a desktop app that reads a folder of .md files (a vault). So the integration works through those files, from simplest to hardest.

| Option | What it gives you | Effort | Phase |
| --- | --- | --- | --- |
| 1. Obsidian-compatible Markdown | Notes use the same syntax: `[[wikilinks]]`, callouts, frontmatter, task checkboxes. They look and behave the same in both places | S to M (a Markdown library plus small plugins) | MVP |
| 2. Vault import and export | Upload a vault folder or zip; download your notes as .md files that Obsidian opens directly | S | MVP |
| 3. Open in Obsidian | A button that opens a note in the desktop app through an obsidian:// link | S | Later |
| 4. Two-way sync through Git | Your vault lives in a Git repo (Obsidian has a community Git plugin) and the web app reads and writes that repo | L | Later |

Option 2 moves Markdown export from Later into the MVP. Option 4 clashes with collaboration: Obsidian is single-user and offline, so if a teammate edits a note in the web app while you edit the same note in Obsidian, one set of changes can overwrite the other. If it ever lands, starting with personal projects only avoids most of that.

## 11. Notes: Markdown rendering and editing

MVP notes use a plain text box and a rendered view in Obsidian-compatible Markdown. A live-preview editor, math and diagrams come later, each only when a real need shows up.

Obsidian is closed source, so only its main pieces are known:

- **Editor (Live Preview):** CodeMirror 6. It hides the Markdown symbols and shows formatted text, except on the line with the cursor.
- **Math:** MathJax.
- **Diagrams:** Mermaid.
- **Code blocks:** syntax highlighting (Prism in reading view, as far as is known).
- **Wikilinks, callouts, embeds:** Obsidian's own code on top of a Markdown parser that isn't documented.
- **The rest:** much of the polish is typography and CSS: spacing, fonts and themes.

Candidate libraries for the web app:

| Need | Candidates | Phase |
| --- | --- | --- |
| Render Markdown to HTML | remark (with plugins) or markdown-it | MVP, pick one |
| Obsidian syntax: wikilinks, callouts, frontmatter, checkboxes | Small plugins for the chosen renderer | MVP |
| Make shared notes safe to display | An HTML sanitizer for the chosen renderer | MVP |
| Live-preview editor | CodeMirror 6 with a live-preview extension, Milkdown, or Tiptap | Later |
| Math | KaTeX | Later |
| Diagrams | Mermaid, loaded only on notes that use it | Later |
| Code highlighting | A highlighter such as Prism | Later |

Every row is a dependency, so each waits for your yes (D10). The sanitizer is not optional once notes are shared: without it, a member could put a script into a note that runs in everyone else's browser.

## 12. Proposed MVP

Eight screens plus three windows: Sign in, Dashboard, Today, Inbox (notifications), Project page (also used for each sub-project), Note, Search and Settings (theme, import and export). The Share panel, the New task window and the Statuses window open on top of the Project page, and Quick add opens on top of any screen.

- Sign in, one account per person.
- Projects with description, status, an optional deadline and sub-projects one level deep.
- Custom statuses per project, each marked as counting toward done or not.
- Tasks with description, status, due date, Today flag, assignee and an automatic assigner; every task sits in a project.
- A list grouped by sub-project (or by status when there are none), a Kanban board, and status and person filters.
- Obsidian-compatible Markdown notes inside projects.
- Sharing: invite link, members list, owner and member roles.
- An activity feed per project and a notifications Inbox per person.
- Dashboard cards: % done, next task, deadline, days since last activity, members and sub-projects.
- Today view, and Search across the tasks and notes you can see.
- Quick add, basic shortcuts, JSON export, and Obsidian vault import and export.
- Light and dark themes: follows the system setting, with a switch in Settings.

Collaboration is the most expensive part of this MVP. It adds accounts for other people, an invite flow, a membership check on every read and write, an activity log, and the case of two people changing the same task (the last save wins in MVP). A cheaper order is to build the single-user screens first and switch sharing on second. Because the data model already has owner, membership and assignee, that second step needs no rewrite.

MVP 2 adds start dates, blocked-by links with Ready to start notifications, the Gantt chart per project, PDF and image uploads, and documents linked to tasks. It needs D12 settled first.

The MVP has grown since 13 Dec 2026: sub-projects, custom statuses, the board and notifications each add tables, screens and server checks. If time runs short, move the board and custom statuses to MVP 2 first. A list view with fixed To do, Doing and Done still meets G1 to G5.
