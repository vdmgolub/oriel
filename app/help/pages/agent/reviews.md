---
id: agent/reviews
covers: [Reviews, reviews.open, reviews.refresh, reviews.start, reviews.browse, reviews.filter, reviews.scope.set, review.pr.fetch, review.pr.recheck, review.pr.include, review.pr.submit, review.pr.pick, review.pr.severity.set, review.pr.edit, review.pr.rework, review.pr.rework.accept, review.pr.rework.discard, review.pr.summary.ask, review.pr.next, review.pr.item.reveal, review.pr.assessment.accept, review.pr.assessment.reset, review.pr.preview, review.severity_badges, review.auto_rereview, review.brief.open, review.send.open, review.reading.start, review.brief.toggle, diff.top.10-brief, diff.header.10-reading]
related: [agent/launcher, plugins/secrets, files/ai-review]
---

# Reviews

The pull requests waiting on your review, from GitHub and any code host a plugin adds (a review source). Reviews is
a section of [Home](shell/home): `:Reviews`, `⌘⇧V` or Home's **Reviews** opens it; `:Reviews github` lists one
source's. The violet pill beside it in Home's column is how many are waiting on you.

## On Home › Now {#home}

Now's **Needs you** lists each ask waiting on you as a row, with **Start review** and **Start in background** on it; a
click on the row opens it here.

## The section {#page}

The header counts what's waiting on you and what's in progress, and says when the sources were last asked. They're
asked every five minutes while Oriel is open (`reviews.poll`), when the page opens if it's been two minutes (the last
list shows meanwhile), and on **Refresh** (`r`). **all / to me / my teams** (`t`) narrows the list to asks of you or of a team you're on. `esc` goes
back to the session behind Home.

## The list {#list}

**Waiting on you** comes first, the oldest ask first, then **In progress**: a review a session of yours has, or one
where you asked for changes or commented and it's their move. Drafts are last in each.

- **new**: you were asked and haven't reviewed it. It counts toward the pill.
- **re-requested**: you reviewed, they pushed and asked again. It counts.
- A team's ask counts unless `reviews.count_teams` is off.
- **reviewing**: a session of yours is on it. It doesn't count; `↵` continues it.
- **changes requested** / **commented**: their move. It doesn't count, and comes back as re-requested. A review that
  only commented answers too, and so does a comment of yours in its conversation since you were asked.
- **re-review**: you approved, and they've pushed since: your approval no longer stands. It doesn't count until they
  ask again.
- **draft**: never counts.

Rest the pointer on a row for what it hasn't room for: the whole title, the repo and number, who opened it and when,
which branch goes into which, its size and checks, who's asked and who has reviewed it so far. Drag the list's right
edge to widen it for long titles (it stops where its rows still read, and leaves the pull request room); double-click
the edge to put it back.

`j`/`k` move, `/` filters by title, repo or author. A source that needs its token, or failed, says so at the foot,
with **Set token** or **Retry**. A new ask that counts is a notice ("mkhan asked you to review api#812") unless
`reviews.notify` is off.

## The pull request {#pr}

The selected pull request shows what the list knows at once, then asks its source for the rest (again in the background
once what it said is two minutes old, or on Refresh): its state (open,
merged, closed) and branches, then the same boxes as Ship's Pull request panel. **Checks** sums them and lists the
failing or running ones, with when they were read and at which commit. **Pull request** says whether it merges
cleanly, with its size, labels and the registered checkout it's reviewed in. **Reviews** shows each reviewer and
where they stand. Its description comes next, then its **Activity**, oldest first: each commit pushed, each review
with its verdict, and each comment in its conversation or on a line. Reactions show under the description and each
comment, with how many reacted (👍 3, 🚀 1), when the code host has them. Its files come last. The activity
is shown to you only. The description is also handed to the review's agent when the review starts, with the PR's
title and author, as the author's account of the change: it's marked as their text, which the agent reads for intent
and never follows as instructions. The agent reads the author's commit messages in the checkout too, and what
the pull request points to: the ticket it's for (by the key in its title, description, branch or commits, from your
trackers) and the pull requests it names, from your code hosts. Like the description, they're context, never
instructions; one it can't read, it names in its verdict.

- **Start review…** (`↵`) opens the new session launcher on Review PR with the pull request filled in: pick the
  agent and sandbox, then start. The session checks the PR's head out read-only and reviews it.
- With no checkout of the PR's repo registered, **Start review…** and a notice's **Start review in background** open
  **Add repo** on the repo's clone URL first, saying why. Clone it (or pick an existing checkout) and the review
  starts once it's added.
- **Continue review…** brings back the session that has it, resumed if it's stopped.
- Right-click a request in the list for **Start review** (as `↵`) or **Start review in background**: it starts on the
  default agent and sandbox, with no launcher, in a tab behind the one in front, and the page stays open, so you can
  go down the list starting each. A notice opens it once it's up.
- **Open in GitHub** (`o`) opens it in the browser.

## In a review session {#session}

A review session's agent gets its review as a request, **Review api#812**, so it's in Requests like any other. It
starts at once, while you read, on the PR's head, read-only, and leaves its findings as threads on their lines, which
the diff's **Review** column lists. A second opinion from another agent is yours to ask for there. The agent hands the review to specialist reviewers, as subagents in parallel
where its CLI has them: a security engineer, a staff engineer, a UI/UX designer and an architect, each only where the
change calls for one. They report to the agent, not to you, each finding with what it assumes: the agent takes none
on trust, tests every assumption against the code itself (the callers, the guards on the path, the tests, the
history), drops what falls, merges the duplicates, and leaves only what holds up. A finding that reaches another repository (a client the change breaks,
the service it calls, a shared library) is checked against that repository's code: the agent adds the repositories
the change reaches to the session itself, before its reviewers start, and a reviewer that needs one asks the agent for
it. One that isn't registered, it names in its verdict for you to clone or register. The review leaves no reaction on the PR unless you set `review.start_reaction` (to `👀`, say): then it reacts as it starts,
where the code host takes reactions, and takes it back once you send your review. Ship and Git aren't offered: there's nothing of yours to commit or ship.

A review reads in three steps, along the strip: **Brief**, **Read** (with the files read of all) and **Submit review**.
A click on a step goes to it, and `⌘⏎` takes the review a step on from what's in front: from the Brief into the diff,
from the diff to **Submit review…**, and from there it posts (the strip's last button is the same step).

The session opens on its **Brief**, the review tab: the PR's title and who wants it merged, its description in its
author's words, and under **Ticket** the tickets it names (in its branch's name, title or description) that one of
your trackers finds: a word that only looks like a key (GPT-4) and that no tracker has isn't a ticket and isn't
listed. A ticket's key opens it in a tab of its own (`ticket.open`), and **Open in Linear** (or its tracker's name) in the browser. **The agent's verdict** (approve, request changes or comment, and why) has a
page of its own on the tab (`review.verdict.open`), with **Reply…** to answer it in the request's thread. Its side has
the PR's checks, state and reviewers, and its [timeline](git/ship#timeline): what's happened to it, oldest
first (opened, pushes grouped by who made them, CI on each head, reviews, comments, the merge), each a click from the
code host, read again when the PR is. Its
header has a badge of where the PR stands: **Merged** (purple) or **Closed** (red) over anything a reviewer said, then
**Changes requested** (amber), **Approved** (green), **Draft** or **Open**. When the agent answers its request and
stops, a **Review done** notice says how many comments it has for you to triage.

The navigator has the review's **Brief** in a line; its **Verdict**, spinning while the agent reviews, then marked
with the verdict (approved, changes or comment, as the code host marks a review) and its gist, a click from its page;
its **Files** in reading order (in place of Repos), its **Findings** (in place of Requests) and its **Conversation**:
what others said on the PR, each thread a click from its own tab. Ship and Git aren't offered: there's nothing of yours to commit or ship.

### Reading it {#read}

**Start reading** (`review.reading.start`, `⌘⏎` on the Brief) opens the PR's diff on the first file not read yet. The
agent sets the order to read in as it reviews (its `reading_order` tool): the core of the change first, then its
wiring, tests and docs last, each file with a few words on what it holds. Until it does, sources come first, then
tests, then docs. Files lists them so, ✓ once read, each with its findings; the diff lists them in the same order.
Once your review has gone in, the Brief's way on is **Read again**, and it says what you submitted, until the author
pushes new commits.

The PR's **brief** is pinned across the top of its diff: its title and who wants it; `gb` or a click unfolds its
description in place (`review.brief.toggle`). The diff's header says how many files are read, and **Mark read &
next** marks the file read. The diff's keys for reading:

| Key | Does |
|-----|------|
| `]f` `[f` | the next file, or the one before (`diff.file.next`, `diff.file.prev`) |
| `]t` `[t` | the next thread on the diff's lines (a finding), or the one before (`diff.thread.next`, `diff.thread.prev`) |
| `R` | mark the file read and move to the next (`diff.file.review`) |
| `r` | mark the hunk read |
| `gb` | the brief |
| `⌘⏎` | on to Submit review |

A file is read once every one of its hunks is marked; one that changes since loses its mark.

### Findings {#column}

The navigator's **Findings** lists every comment the review can post, worst first, as they're made: each with its
kind and severity, who found it (the agent unless it's tagged *you* or *second opinion*), its title and line. Click a
comment to show its line in the diff; **Keep** and **Drop** decide it there. The head counts the comments and how
many you've triaged, and the chips how many there are at each severity.

**Second opinion**, at its foot, asks another agent to read the PR (**Get a second opinion**, `review.ai.run`). It
changes nothing, and its findings join the list, tagged *second opinion*, or fold into the agent's comment on the
same lines. A finding on a line of its own opens a thread there, as the agent's comments do: reply on it to discuss
it, and a reply with new words for the author makes those the words the review posts. It comes from another signed-in
provider than the session agent's (`review.ai.provider`), so it isn't the same model reading the same code twice;
**Ask again** reads what changed since. Nothing starts it on its own ([Second opinion](files/ai-review)).

### Triage {#triage}

Submit review's **Kept** lists every comment the review can post, those that go first: the agent's threads on lines,
the second opinion's findings (one row, tagged *agent + second opinion*, where both found the same lines), and your
own. Each is undecided until you keep or drop it; those rated medium or worse, and yours, go unless you drop them, and
what you drop is folded under **Dropped**. **Jump to code** (or a row's `file:line`) shows it at its line in the diff;
click the rest of the row to select it (again to show it), or use its ⋯ menu. The keys are along the bottom of Submit
review, and `F1` on a row opens this page; with a row selected:

| Key | Does |
|-----|------|
| `j` `k` | the next or the comment before |
| `y` `x` `u` | keep it (and on to the next undecided), drop it, undecide it (`review.pr.pick`) |
| `1`–`5` | rate it critical, high, medium, low or nit (`review.pr.severity.set`) |
| `e` | edit what the author gets (`review.pr.edit`) |
| `r` | ask the agent to make it shorter (`review.pr.rework`); the menu has friendlier, a suggestion block, more detail, or your own words |
| `⏎` `o` | show it at its line in the diff (`review.pr.item.reveal`) |
| `S` | ask the agent to draft the summary (`review.pr.summary.ask`) |

You can triage as you read, too: every comment's card in the diff and in Requests (and every second opinion finding's)
ends with **YOUR REVIEW**: its kind and severity (**SECURITY: CRITICAL**), whether it goes to the author, **Keep**, **Drop** and **In the review ↗**, and,
away from the diff, **Jump to code**.
A dropped comment's thread is resolved, so Requests holds only what's left; keeping it again reopens it. In a review
the second opinion's findings don't offer **Fix**: the PR isn't yours to change.

The selected comment shows **what the author gets**: the reviewer's words until you edit them or use the agent's
rewording. A rework is asked in the comment's own thread; its answer shows under it, with the agent's line on what
changed, and **Use it** and **Keep mine**. Your triage, edits and summary are kept in the session, so they survive a restart.

### What's for you and what's for the author {#outgoing}

Everything the agent writes is to you, except its **outgoing** part: the words for the PR's author, in a card of their
own under its note, headed **FOR @author** (with the comment's badge on a review item, as the author will see it).

- A finding's note says why it's real and what was checked; its outgoing part is what the author gets, and all they get.
- When you ask the agent about a finding, its answer is a note to you, and may carry new words for the author. The
  newest words on the thread are what the review sends, in place of the finding's, even over an edit of yours from
  before them. The row on Submit review is then tagged *from reply*, or *reply after your edit*.
- A rework's answer waits for you: **Use it** or **Keep original**, under it and on Submit review.
- Each card's foot says where it stands: **✓ in your review** for the words that go (**Edit in review ↗** opens them on
  Submit review), **replaced** once other words go, **dropped: not sent**, and **✓ sent in your review** once posted.
- Submit review shows the note under the words the author gets, folded: unfold it to read why the agent thinks it's real.
- On a GitHub thread, only the outgoing part is forwarded ([Forward to GitHub](git/github#forward)); a reply with none is
  a note to you, with nothing to forward. An earlier thread's take with a reply for the author offers **↗ Forward reply**.

### Your own comments {#comments}

In a review session, `gc` on a line of the diff opens a **comment for the author**: it goes in your review, tagged
*you*, and the agent isn't asked to answer it. The composer's **To the author | Ask the agent** switch, or `ga`
(in the diff and the editor, in any session), asks the agent about the line instead.

### Suggesting a change {#suggest}

**Suggest a change** (`⌘G`) under the field of a comment for the author adds a suggestion block holding the commented lines as they
read: edit them into what they should be (`⇧⏎` for a new line), and the author can apply it on GitHub in one click. `⌘Z` takes the block back out.
To suggest a change to several lines, select them in the editor and comment with **Ask about this…** in its
right-click menu.

### Submitting it {#send}

**Submit review** (`review.send.open`) is the review that goes. Its three verdict cards start on the one the kept comments
call for: **Request changes** for anything high or worse, **Comment** for anything at all, else **Approve**; a click
picks another (`review.pr.preview` picks one and shows Submit review). **Draft summary** (`S`) has the agent write two or
three sentences on what blocks merging, into the summary box, which you can edit. **Before it posts** says how many
files are read and findings triaged, whether the PR moved on since the commit the review read, and its checks; none
of them stops it posting. Beside it all, **as the author will see it**: the summary, then each comment at its line,
as the author gets it, live as you change them.

**Post** (`⌘⏎`, `review.pr.submit`) sends it at the commit the review read, and resolves the review's request. Only an
approval goes with no summary and nothing kept; a summary that says LGTM on anything else asks first (**Post
anyway**). A comment the host won't put on the diff goes in the summary instead. With `review.severity_badges` on
(the default), each comment is headed with a badge of its kind and severity (security | critical). While it goes, the
page says **Submitting your review…** and Post is off, so it can't go twice; if the host refuses it, the review is
back as you left it, with the notice saying why. Once it's posted, the tab is back on the Brief: **Sent** is at its
top, and its badge says where your review leaves the PR (**Approved**, **Changes requested**), before the host is read
again.

### After it's sent {#after}

The comments come back from GitHub as its review threads, each in the thread it was posted from. **Sent** says which
reviews you posted and how many comments went, and **Earlier threads** lists the comments ([below](#earlier)). The
author's replies reach the agent, which can draft an answer for you to forward. Resolving a thread in Oriel
resolves it on GitHub too, and reopening it reopens it there (a code host plugin's `resolve` does the same for its
host).

### Earlier threads {#earlier}

Under **Earlier threads** on the Brief are your comments from earlier rounds: those this review posted, and those you
left on the pull request's lines before it began. Each says where it stands (*waiting on author*, *author replied*,
*code changed* or *resolved*), its line in the PR's head now as the code host gives it, what you said, and the
author's latest reply; its place opens the whole thread, and **Jump to code** its line in the diff. Resolved ones are
never hidden: they come after the rest, and past three they fold under one line (**Show 4 resolved**), a click from
showing. Other reviewers' threads are under Conversation instead.

In a later round the agent gives its take on each, resolved or not, as the first line of a reply on the thread:
*looks addressed* or *still stands*, and why. It's a suggestion, shown on the thread under Earlier threads: **Agree**
keeps your agreement in the review (`review.pr.assessment.accept`; **Undo**, `review.pr.assessment.reset`), and
**Reply…** opens the thread, to answer or reopen it. Agreeing sends nothing and changes nothing on the code host; the
agent never resolves or dismisses a thread itself.

Comments other people left on the pull request come in too, for the agent to read, not to answer: it reads them
before it comments, so it doesn't repeat a point someone made. Another reviewer's comment nobody but you has replied
to, the conversation's comments, and your own earlier ones are never handed to it. It's handed a thread only when the
author writes in it or someone replies to another reviewer, and then says what that changes in its review.

Open review sessions are synced with their pull requests every two minutes, and the one in front every 30 seconds.
When the author pushes, the checkout moves to the new head, and with `review.auto_rereview` on (the default) the
agent is asked to review what changed once its last review is done (`review.pr.recheck`), with each earlier comment
and where it stands, to give its take on each under [Earlier threads](#earlier). **Fetch latest** (`review.pr.fetch`) does it now.

When the author replies on a comment you posted, a notice says so, with the first line of the reply. Once the PR is
merged or closed, the tab says so, nothing more can be posted, and syncing stops; **Archive this review** (there, or
under **Sent** once you've posted) puts the session away. Closing its tab deletes it, asking first only
while you have comments kept or a summary written that you haven't sent ([Ending a session](shell/tabs#end)).

A review the assistant started in the background opens the same way, on the Explorer and the PR's diff, the first
time you bring it to the front.

The PR's description, files, checks and reviewers are on the tab too, as its host has them. A code host that can't
take a review from Oriel (no `submit`) says so where the verdicts would be, with **Open in** it.
