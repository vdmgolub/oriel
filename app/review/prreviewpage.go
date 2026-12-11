//oriel:kind review

package review

import (
	"cmp"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit/markdown"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/internal/words"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/services"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/typeset"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// page is the tab, read top to bottom: what the pull request is and wants, in its author's words, then what the
// agent made of it, then the review being written; at the right, where it stands and what's happened to it.
func (x *PRReview) page(c *ui.Ctx, se core.SessionState) {
	th := c.Theme()
	src, ok := x.site(se)
	if !ok {
		prui.EmptyNote(c, "No code host has "+reviewPR(se)+": its plugin may be off.")
		return
	}
	d := x.detail(src, reviewPR(se))
	x.mu.Lock()
	full, failed, done, read, reads, mine := d.d, d.err, d.done, d.read, d.reads, d.mine
	x.mu.Unlock()
	status := reviewedStatus(full, mine)
	p, _ := prProject(se)
	f := x.form(se.ID)
	if wake := x.saveSummary(se, f, c.Now()); !wake.IsZero() {
		c.WakeAt(wake)
	}
	prui.PRFrame(c, "frame", status, func(c *ui.Ctx) {
		x.pageBanner(c, se, f, full, p, done)
		if x.tabStep(se.ID) == stepSend {
			x.sendPage(c, se, src, f, full)
			x.sendFoot(c, se, src, done && (full.State == core.PRMerged || full.State == core.PRClosed))
			return
		}
		c.Row("body", ui.Style{W: ui.Flex(1), H: ui.Flex(1)}, func(c *ui.Ctx) {
			width := float32(640)
			if r, ok := c.Rect(c.Next("main")); ok {
				width = max(r.Dx()-64, 240)
			}
			c.Column("main", ui.Style{W: ui.Flex(1), H: ui.Flex(1), ScrollY: true, Pad: ui.Insets{L: 32, R: 32, T: 24, B: 24}, Gap: 16}, func(c *ui.Ctx) {
				x.pageHead(c, se, src, full, done, status)
				x.sent(c, se, width)
				x.earlier(c, se, width)
				if x.tabStep(se.ID) == stepVerdict {
					x.agentVerdict(c, se, width)
					return
				}
				switch {
				case !done:
					widget.Busy(c, "asking", widget.LoadState{Phase: widget.Pending, Since: d.since}, widget.BusyOpts{Label: "Asking " + src.Label() + " for the pull request",
						Size: 11, Help: prReviewHelp})
				case failed != "":
					widget.Wrap(c, "err", failed, width, widget.MonoFont(11, th.C(theme.Error)))
				default:
					prDescription(c, x.h, full, width-24)
				}
				if done && failed == "" {
					x.ticketCard(c, full)
				}
			})
			widget.VRule(c, "divider")
			c.Column("side", ui.Style{W: ui.Px(300), H: ui.Flex(1), Fill: th.C(prui.TShipSide)}, func(c *ui.Ctx) {
				c.Column("boxes", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Pad: ui.PadXY(16, 16), Gap: 10, ScrollY: true}, func(c *ui.Ctx) {
					var fields [][2]string
					if p.Commit != "" {
						fields = append(fields, [2]string{"checkout", kit.ShortSHA(p.Commit) + " · read-only"})
					}
					prStatusBoxes(c, prStatus{full: full, done: done, read: read, host: src.Label(), fields: fields})
					if done {
						x.timelines.TimelineBox(c, src, reviewPR(se), reads, prReviewHelp)
					}
				})
				x.sideFoot(c, se, read)
			})
		})
		x.briefFoot(c, se)
	})
}

// reviewedStatus is where the reviewed PR stands, from its state and its reviewers', with mine, a review you posted
// that its host hasn't said yet; none while its host hasn't said.
func reviewedStatus(full registry.ReviewDetail, mine registry.ReviewState) prui.PRStatus {
	if full.State == "" {
		return prui.PRStatus{}
	}
	var reviews []registry.ReviewState
	for _, r := range full.Reviewers {
		reviews = append(reviews, r.State)
	}
	if mine != "" {
		reviews = append(reviews, mine)
	}
	return prui.PRStatusOf(full.State, false, full.Request.Draft, reviews)
}

// pageHead is the top of the page: the pull request's ref and state, its title, and who wants to merge what.
func (x *PRReview) pageHead(c *ui.Ctx, se core.SessionState, src registry.HostSite, full registry.ReviewDetail, done bool, status prui.PRStatus) {
	th := c.Theme()
	c.Column("head", ui.Style{W: ui.Flex(1), Gap: 8}, func(c *ui.Ctx) {
		c.Row("kicker", ui.Style{W: ui.Flex(1), Gap: 10, Cross: ui.Center}, func(c *ui.Ctx) {
			c.Text("k", "THE PULL REQUEST · "+strings.ToUpper(src.Label())+" "+strings.ToUpper(kit.Label(se)), widget.KickerFont(th.C(theme.FgFaint)))
			if full.State != "" { // until its host says, it's no state at all
				prui.PRBadge(c, x.h, "state", status, prReviewHelp)
			}
		})
		title := full.Request.Title
		if title == "" {
			title = kit.Label(se)
		}
		c.Box("title", ui.Style{W: ui.Flex(1)}, func(c *ui.Ctx) {
			widget.Wrap(c, "t", title, 860, ui.TextStyle{Font: typeset.FontSpec{Family: typeset.Display, Size: 22, Weight: typeset.SemiBold}, Color: th.C(theme.Fg)})
		})
		if done && full.Request.Author != "" {
			c.Text("who", fmt.Sprintf("%s wants to merge %s · +%d −%d in %s", full.Request.Author, kit.HeadIntoBase(full.Head, full.Base),
				full.Request.Adds, full.Request.Dels, words.Counted(len(full.Files), "file")), widget.MonoFont(11.5, th.C(theme.FgMuted)))
		}
	})
}

// sideFoot is the foot of the status column: when the pull request was last read, and Fetch latest.
func (x *PRReview) sideFoot(c *ui.Ctx, se core.SessionState, read time.Time) {
	th := c.Theme()
	widget.Rule(c, "footrule")
	c.Row("foot", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(16, 10), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
		c.Row("t", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
			text := "Not synced yet"
			if !read.IsZero() {
				text = "Synced " + prui.AgoFine(c.Now(), read)
			}
			c.Text("t", text, widget.MonoFont(10.5, th.C(theme.FgFaint)))
		})
		x.mu.Lock()
		busy := x.fetching[se.ID]
		x.mu.Unlock()
		if widget.Button(c, "fetch", "Fetch latest", widget.ButtonOpts{Ghost: true, Help: prReviewHelp, Busy: busy, BusyLabel: "Fetching"}) {
			x.run("review.pr.fetch", registry.Args{"id": string(se.ID)})
		}
	})
}

// pageBanner says when the PR has closed or moved on since the review read it.
func (x *PRReview) pageBanner(c *ui.Ctx, se core.SessionState, f *reviewForm, full registry.ReviewDetail, p core.Project, done bool) {
	switch {
	case done && (full.State == core.PRMerged || full.State == core.PRClosed):
		x.banner(c, fmt.Sprintf("This pull request was %s: there's nothing left to review.", full.State), "Archive this review", func() {
			x.run("session.end", registry.Args{"id": string(se.ID), "how": "archive"})
		})
	case f.moved.To != "":
		x.banner(c, fmt.Sprintf("Fetched %s since the review read it.", words.Counted(f.moved.Commits, "new commit")), "Ask the agent to review them", func() {
			x.run("review.pr.recheck", registry.Args{"id": string(se.ID)})
		})
	case done && full.Commit != "" && p.Commit != "" && full.Commit != p.Commit:
		x.banner(c, "The author has pushed since this checkout.", "Fetch latest", func() {
			x.run("review.pr.fetch", registry.Args{"id": string(se.ID)})
		})
	}
}

// prFiles are the files the pull request changes.
func prFiles(c *ui.Ctx, full registry.ReviewDetail) {
	if len(full.Files) == 0 {
		return
	}
	th := c.Theme()
	reviewCard(c, "files", fmt.Sprintf("FILES  %d", len(full.Files)), ui.Flex(1), func(c *ui.Ctx) {
		for i, fc := range full.Files {
			c.Row(i, ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
				c.Box("p", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", fc.Path, widget.MonoFont(11, th.C(theme.Fg))) })
				c.Text("a", fmt.Sprintf("+%d", fc.Adds), widget.MonoFont(11, th.C(theme.OK)))
				c.Text("d", fmt.Sprintf("−%d", fc.Dels), widget.MonoFont(11, th.C(theme.Error)))
			})
		}
	})
}

// briefFoot is the Brief's way on: Start reading opens the diff on the first file in reading order not read, and once
// every file is, Submit review.
func (x *PRReview) briefFoot(c *ui.Ctx, se core.SessionState) {
	th := c.Theme()
	act := x.briefNext(se)
	note := "The diff, with the findings on their lines."
	if first, ok := firstUnread(x.readingOrder(se)); ok {
		order := "in reading order: sources first, then tests, docs last"
		if x.agentOrdered(se) {
			order = "in the agent's order: the change's core first, then its wiring, tests last"
		}
		note = "From " + path.Base(first) + ", " + order + ". Findings show on their lines."
	}
	if act.Command == "review.send.open" {
		note = "Every file is read: Submit review has the verdict, the summary and the comments that go."
	}
	if sent, ok := postedHere(se); ok {
		note = "Your review went in: " + verdictLabel(sent.Verdict) + ". New commits will show here."
		if sent.Commit != "" {
			note = "Your review went in at " + kit.ShortSHA(sent.Commit) + ": " + verdictLabel(sent.Verdict) + ". New commits will show here."
		}
	}
	key := ""
	if x.inFront(se) == stepBrief {
		key = kit.BoundKey(x.h, "session.primary.run", nil)
	}
	c.Row("keys", ui.Style{W: ui.Flex(1), H: ui.Px(52), Pad: ui.PadXY(18, 0), Gap: 12, Cross: ui.Center, Stroke: th.C(theme.Line), Clip: true,
		Role: ui.RoleToolbar, Label: "Next step", Help: readingHelp}, func(c *ui.Ctx) {
		if widget.Button(c, "next", act.Label, widget.ButtonOpts{Primary: true, Key: key, Disabled: !x.h.Available(act.Command, act.Args), Help: act.Help}) {
			x.run(act.Command, act.Args)
		}
		c.Row("note", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", note, widget.UIFont(12, th.C(theme.FgMuted))) })
		for i, k := range [][2]string{{"]f", "next file"}, {"]t", "next finding"}, {"R", "mark read & next"}} {
			widget.KeyHint(c, i, k[0], k[1])
		}
	})
}

func (x *PRReview) banner(c *ui.Ctx, text, action string, do func()) {
	th := c.Theme()
	c.Row("banner", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(18, 8), Gap: 10, Cross: ui.Center, Fill: th.C(theme.BgRaised)}, func(c *ui.Ctx) {
		c.Row("t", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", text, widget.UIFont(12.5, th.C(theme.Fg))) })
		if widget.Button(c, "do", action, widget.ButtonOpts{Primary: true, Help: prReviewHelp}) {
			do()
		}
	})
	widget.Rule(c, "rule2")
}

// progress is where the two reviewers are: the agent, and the second opinion when one was asked for.
func (x *PRReview) progress(c *ui.Ctx, se core.SessionState) {
	th := c.Theme()
	agent, agentBusy := "agent: not started", false
	if t, ok := reviewRequest(se); ok {
		switch {
		case !reviewing(se, t):
			agent = "agent: done"
		case se.Agent.Working:
			agent, agentBusy = "agent: reviewing", true
		default:
			agent = "agent: waiting to start"
		}
	}
	ai, aiBusy := "second opinion: not asked", false
	if r, ok := se.LastAIReview(); ok {
		switch {
		case r.Running:
			ai, aiBusy = "second opinion: reading", true
		case r.Error != "":
			ai = "second opinion: failed"
		default:
			ai = "second opinion: done"
		}
	}
	c.Row("progress", ui.Style{W: ui.Flex(1), Gap: 14, Cross: ui.Center, Help: prReviewHelp}, func(c *ui.Ctx) {
		for i, s := range []struct {
			text string
			busy bool
		}{{agent, agentBusy}, {ai, aiBusy}} {
			c.Row(i, ui.Style{Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
				if s.busy {
					widget.Busy(c, "spin", widget.LoadState{Phase: widget.Pending, Since: se.Created}, widget.BusyOpts{Size: 10, Clock: -1, Help: prReviewHelp})
				}
				c.Text("t", s.text, widget.MonoFont(10.5, th.C(theme.FgMuted)))
			})
		}
	})
}

// itemRow is one comment to triage: kept or not, its severity, place and title, who found it; selected, its words
// as the author gets them, and what can be done to them.
func (x *PRReview) itemRow(c *ui.Ctx, se core.SessionState, f *reviewForm, it reviewItem, width float32) {
	th := c.Theme()
	sel := f.sel == it.id
	fill := render.Color{}
	if sel {
		fill = th.C(theme.BgRaised)
	}
	c.Column(it.id, ui.Style{W: ui.Flex(1), Gap: 6, Fill: fill, Radius: 6, Pad: ui.PadXY(6, 4), Role: ui.RoleGroup, Label: it.title}, func(c *ui.Ctx) {
		c.Row("line", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			st := widget.CheckOff
			if it.kept() {
				st = widget.CheckOn
			}
			if widget.Check(c, "tick", st, widget.CheckOpts{Label: "Include " + it.title, Help: prReviewHelp}) {
				state := core.PickKeep
				if it.kept() {
					state = core.PickDrop
				}
				x.run("review.pr.pick", registry.Args{"id": string(se.ID), "item": it.id, "state": state})
			}
			place := fmt.Sprintf("%s:%d", it.at.File, it.at.Line)
			if sel && f.focus {
				c.RequestFocus(c.Next("go"))
				f.focus = false
			}
			widget.Chip(c, "sev", strings.ToUpper(prui.FindingShort(it.cat, cmp.Or(it.severity(), "note"))), prui.SeverityTone(th, it.severity()), prReviewHelp)
			at := widget.Clickable(c, "at", ui.Style{Role: ui.RoleLink, Label: "Show " + place, Tooltip: "Show it in the diff", Help: prReviewKeysHelp},
				func(c *ui.Ctx) { c.Text("t", place, widget.MonoFont(11, th.C(theme.Accent))) })
			if at.Clicked {
				x.run("review.pr.item.reveal", registry.Args{"id": string(se.ID), "item": it.id})
			}
			in := widget.Clickable(c, "go", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center, Focusable: true, KeyMode: PRReviewKeyMode, Role: ui.RoleButton,
				Label: "Select " + place, Tooltip: "Select it; again to show it in the diff", Help: prReviewKeysHelp}, func(c *ui.Ctx) {
				c.Row("t", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) {
					tone := theme.Fg
					if it.pick.State == core.PickDrop {
						tone = theme.FgFaint
					}
					c.Text("t", it.title, widget.UIFont(12.5, th.C(tone)))
				})
				for _, tag := range itemTags(it) {
					c.Text(tag, tag, widget.MonoFont(10, th.C(theme.FgFaint)))
				}
			})
			if in.Clicked {
				if sel {
					x.run("review.pr.item.reveal", registry.Args{"id": string(se.ID), "item": it.id})
				}
				f.sel = it.id
			}
			if widget.Button(c, "code", "Jump to code", widget.ButtonOpts{Ghost: true, Help: prReviewKeysHelp}) {
				x.run("review.pr.item.reveal", registry.Args{"id": string(se.ID), "item": it.id})
			}
			x.itemMenu(c, se, it)
		})
		if sel {
			x.itemDetail(c, se, f, it, width)
		}
	})
}

func itemTags(it reviewItem) []string {
	var tags []string
	switch {
	case it.mine:
		tags = append(tags, "you")
	case it.both():
		tags = append(tags, "agent + second opinion")
	case it.finding != "" || it.second:
		tags = append(tags, "second opinion")
	}
	switch {
	case it.curAt > 0 && it.pick.Body != "" && it.pick.From == "":
		tags = append(tags, "reply after your edit")
	case it.curAt > 0:
		tags = append(tags, "from reply")
	case it.cur.ID == "" && it.pick.Body != "":
		tags = append(tags, "reworded")
	}
	if it.pick.Severity != "" {
		tags = append(tags, "re-rated")
	}
	switch it.pick.State {
	case core.PickKeep:
		tags = append(tags, "kept")
	case core.PickDrop:
		tags = append(tags, "dropped")
	}
	return tags
}

// itemMenu is a comment's ⋯: keep or drop it, edit or rework its words, rate it, show it.
func (x *PRReview) itemMenu(c *ui.Ctx, se core.SessionState, it reviewItem) {
	type act struct {
		label, cmd string
		args       registry.Args
	}
	acts := []act{
		{"Keep it  y", "review.pr.pick", registry.Args{"state": core.PickKeep}},
		{"Drop it  x", "review.pr.pick", registry.Args{"state": core.PickDrop}},
		{"Edit its words  e", "review.pr.edit", nil},
		{"Ask: shorter  r", "review.pr.rework", registry.Args{"how": "shorter"}},
		{"Ask: friendlier", "review.pr.rework", registry.Args{"how": "friendlier"}},
		{"Ask: add a suggestion", "review.pr.rework", registry.Args{"how": "suggestion"}},
		{"Ask: more detail", "review.pr.rework", registry.Args{"how": "detail"}},
		{"Ask in your words…", "", nil},
	}
	for _, s := range core.Severities {
		acts = append(acts, act{"Rate it " + s, "review.pr.severity.set", registry.Args{"severity": s}})
	}
	acts = append(acts, act{"Show in the diff  ⏎", "review.pr.item.reveal", nil})
	items := make([]widget.MenuItem, len(acts))
	for i, a := range acts {
		items[i] = widget.MenuItem{Label: a.label, Help: prReviewHelp}
	}
	i := widget.MenuButton(c, "menu", items, widget.MenuButtonOpts{Label: "What to do with it", Glyph: "⋯", Width: 240, Help: prReviewHelp})
	if i < 0 {
		return
	}
	f := x.form(se.ID)
	f.sel = it.id
	if acts[i].cmd == "" {
		f.asking, f.ask = it.id, ""
		return
	}
	a := registry.Args{"id": string(se.ID), "item": it.id}
	for k, v := range acts[i].args {
		a[k] = v
	}
	x.run(acts[i].cmd, a)
}

// itemDetail is the selected comment opened: the words the author gets, or the field editing them, and the agent's
// rewording when one was asked for.
func (x *PRReview) itemDetail(c *ui.Ctx, se core.SessionState, f *reviewForm, it reviewItem, width float32) {
	th := c.Theme()
	c.Column("detail", ui.Style{W: ui.Flex(1), Gap: 8, Pad: ui.Insets{L: 30, R: 6, B: 6}}, func(c *ui.Ctx) {
		switch f.editing {
		case it.id:
			widget.Prose(c, "edit", &f.edit, widget.ProseOpts{Label: "What the author gets", Lines: 8, MinLines: 3, Help: prReviewHelp})
			c.Row("btns", ui.Style{Gap: 8, Main: ui.End, W: ui.Flex(1)}, func(c *ui.Ctx) {
				if widget.Button(c, "reset", "The reviewer's words", widget.ButtonOpts{Ghost: true, Help: prReviewHelp}) {
					f.edit = it.body
				}
				if widget.Button(c, "cancel", "Cancel", widget.ButtonOpts{Ghost: true, Help: prReviewHelp}) {
					f.editing = ""
				}
				if widget.Button(c, "save", "Save", widget.ButtonOpts{Primary: true, Help: prReviewHelp}) {
					x.run("review.pr.edit", registry.Args{"id": string(se.ID), "item": it.id, "body": f.edit})
				}
			})
		default:
			c.Row("cap", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
				c.Text("t", "WHAT THE AUTHOR GETS", widget.MonoFont(9.5, th.C(theme.FgFaint)))
				c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
				if r := it.cur; it.curAt > 0 {
					widget.AgoLine(c, "from", widget.AgoLineOpts{Text: widget.MonoFont(10, th.C(theme.FgFaint))},
						widget.AgoPart{Text: "from " + services.ProviderTitle(x.h, cmp.Or(r.Name, se.Agent.Provider)) + "'s reply"}, widget.AgoPart{At: r.Time})
				}
			})
			markdown.Text(c, x.h, "words", it.words(), width-60, widget.UIFont(12.5, th.C(theme.Fg)), markdown.Comment())
		}
		if it.note != "" {
			label := strings.ToUpper(services.ProviderTitle(x.h, se.Agent.Provider)) + "'S NOTE TO YOU"
			if widget.Clickable(c, "note", ui.Style{Pad: ui.PadXY(0, 2), Label: "The agent's note to you", Selected: f.showNote, Help: prReviewHelp}, func(c *ui.Ctx) {
				c.Text("t", map[bool]string{true: "▾ ", false: "▸ "}[f.showNote]+label, widget.KickerFont(th.C(theme.FgFaint)))
			}).Clicked {
				f.showNote = !f.showNote
			}
			if f.showNote {
				markdown.Text(c, x.h, "notetext", it.note, width-60, widget.UIFont(12, th.C(theme.FgMuted)), markdown.Comment())
			}
		}
		if f.asking == it.id {
			widget.Input(c, "ask", &f.ask, widget.InputOpts{Label: "How should it change?", Placeholder: "How should the agent reword it?", EnterSubmits: true,
				Help: prReviewHelp})
			if widget.Button(c, "askit", "Ask the agent", widget.ButtonOpts{Primary: true, Disabled: strings.TrimSpace(f.ask) == "", Help: prReviewHelp}) {
				x.run("review.pr.rework", registry.Args{"id": string(se.ID), "item": it.id, "ask": f.ask})
			}
		}
		if it.pick.Rework == "" && f.sending != it.id {
			return
		}
		rc, ok := reworded(se, it.pick)
		text, said := rewording(rc)
		if !ok || it.pick.Rework == "" {
			widget.Busy(c, "rework", widget.LoadState{Phase: widget.Pending, Since: se.Created}, widget.BusyOpts{Label: "The agent is rewording it", Size: 10,
				Clock: -1, Help: prReviewHelp})
			return
		}
		reviewCard(c, "reworded", "THE AGENT'S REWORDING", ui.Flex(1), func(c *ui.Ctx) {
			if said != "" {
				widget.Wrap(c, "said", said, width-84, widget.UIFont(11.5, th.C(theme.FgFaint)))
			}
			markdown.Text(c, x.h, "t", text, width-84, widget.UIFont(12.5, th.C(theme.Fg)), markdown.Comment())
			c.Row("btns", ui.Style{Gap: 8, Main: ui.End, W: ui.Flex(1)}, func(c *ui.Ctx) {
				if widget.Button(c, "keep", "Keep original", widget.ButtonOpts{Ghost: true, Help: prReviewHelp}) {
					x.run("review.pr.rework.discard", registry.Args{"id": string(se.ID), "item": it.id})
				}
				if widget.Button(c, "use", "Use it", widget.ButtonOpts{Primary: true, Help: prReviewHelp}) {
					x.run("review.pr.rework.accept", registry.Args{"id": string(se.ID), "item": it.id})
				}
			})
		})
	})
}

// sent is the reviews you have posted, and how many comments went; where each stands is under Earlier threads.
func (x *PRReview) sent(c *ui.Ctx, se core.SessionState, width float32) {
	d := x.draft(se)
	if len(d.Sent) == 0 {
		return
	}
	items := sentItems(se, d)
	th := c.Theme()
	reviewCard(c, "sent", fmt.Sprintf("SENT  %d", len(items)), ui.Flex(1), func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			c.Column("sent", ui.Style{W: ui.Flex(1), Gap: 4}, func(c *ui.Ctx) {
				for i, r := range d.Sent {
					widget.AgoLine(c, i, widget.AgoLineOpts{Text: widget.MonoFont(10.5, th.C(theme.FgMuted))},
						widget.AgoPart{Text: sentWord(r.Verdict)}, widget.AgoPart{Text: words.Counted(r.Comments, "comment")}, widget.AgoPart{At: r.At})
				}
			})
			if widget.Button(c, "archive", "Archive this review", widget.ButtonOpts{Ghost: true, Help: prReviewHelp}) {
				x.run("session.end", registry.Args{"id": string(se.ID), "how": "archive"})
			}
		})
	})
}

func sentTone(th *theme.Resolved, state string) render.Color {
	switch state {
	case "resolved":
		return th.C(theme.OK)
	case "author replied", "code changed":
		return th.C(theme.Accent)
	}
	return th.C(theme.FgMuted)
}

// foot is a review comment's place in the review, under its card in the diff and in Requests: whether it goes to the
// author, and keep, drop and rate it there and then; away from the code, a jump to it.
func (x *PRReview) foot(c *ui.Ctx, session, thread string, where uireg.ThreadWhere, width float32) {
	ref, ok := x.h.Session(core.SessionID(session))
	if !ok {
		return
	}
	se := ref.Snapshot()
	if reviewPR(se) == "" {
		return
	}
	th := c.Theme()
	if pk, ok := x.draft(se).Picks[thread]; ok && pk.Sent != "" {
		c.Row("review.sent", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center, Pad: ui.PadXY(0, 2)}, func(c *ui.Ctx) {
			c.Text("t", "Posted to the author in your review", widget.MonoFont(10.5, th.C(theme.FgFaint)))
		})
		return
	}
	var it reviewItem
	found := false
	for _, i := range x.items(se) {
		if string(i.thread) == thread || i.thread == "" && i.finding == thread {
			it, found = i, true
		}
	}
	if !found {
		return
	}
	a := func(extra registry.Args) registry.Args {
		out := registry.Args{"id": session, "item": it.id}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	c.Row("review", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center, Pad: ui.Insets{T: 6}, Stroke: th.C(theme.Line), Help: prReviewKeysHelp},
		func(c *ui.Ctx) {
			state := "goes to the author"
			switch {
			case it.pick.State == core.PickDrop:
				state = "dropped: not sent"
			case it.pick.State == "" && it.kept():
				state = "goes to the author unless you drop it"
			case it.pick.State == "":
				state = "not sent unless you keep it"
			}
			c.Text("cap", "YOUR REVIEW", widget.MonoFont(9.5, th.C(theme.FgFaint)))
			widget.Chip(c, "sev", strings.ToUpper(prui.FindingShort(it.cat, cmp.Or(it.severity(), "note"))), prui.SeverityTone(th, it.severity()), prReviewKeysHelp)
			c.Row("state", ui.Style{W: ui.Flex(1), Clip: true}, func(c *ui.Ctx) { c.Text("t", state, widget.MonoFont(10.5, th.C(theme.FgMuted))) })
			x.pickButtons(c, session, it)
			if widget.Button(c, "tab", "In the review ↗", widget.ButtonOpts{Ghost: true, Help: prReviewKeysHelp}) {
				x.form(se.ID).sel = it.id
				x.run("ship.pr.open", nil)
			}
			if where != uireg.ThreadInCode && widget.Button(c, "code", "Jump to code", widget.ButtonOpts{Ghost: true, Help: prReviewKeysHelp}) {
				x.run("review.pr.item.reveal", a(nil))
			}
		})
}
