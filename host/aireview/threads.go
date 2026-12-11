package aireview

import (
	"slices"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostcore"
)

// openThreads opens a thread on each open finding's line, rated as the finding and with its words for the PR's
// author, so it can be discussed and posted. Only a session that comments in its PR's diff gets them. A finding with
// no line has no place for one, and one on the agent's own comment folds into it. Each thread is emitted before the
// finding that points to it, so a failed emit leaves a finding with no thread, which the next start opens again.
func (x *Reviews) openThreads(id core.SessionID, fs []core.Finding) {
	se, err := x.st.Session(id)
	if err != nil || x.deps.Kinds == nil || !x.deps.Kinds.Spec(se).Can(core.CommentsInDiff) {
		return
	}
	for _, f := range fs {
		if f.Thread != "" || !se.FindingOpen(f) || f.File == "" || f.Line == 0 || f.Repo != "" ||
			slices.ContainsFunc(se.Threads, func(t core.Thread) bool { return agentsOwn(t, f) }) {
			continue
		}
		t := x.findingThread(se, f)
		if x.st.Emit(core.ThreadUpdated{Session: id, Thread: t}) != nil {
			return
		}
		f.Thread = t.ID
		if x.st.Emit(core.FindingsRecorded{Session: id, Findings: []core.Finding{f}}) != nil {
			return
		}
	}
}

// findingThread is f as a thread on its line: its reviewer's comment, with the finding's words as what the review posts.
func (x *Reviews) findingThread(se core.SessionState, f core.Finding) core.Thread {
	var rv core.AIReview
	if i := slices.IndexFunc(se.AIReviews, func(r core.AIReview) bool { return r.ID == f.Review }); i >= 0 {
		rv = se.AIReviews[i]
	}
	words := "**" + f.Title + "**"
	if f.Body != "" {
		words += "\n\n" + f.Body
	}
	now := x.env.Now().UTC()
	t := core.Thread{ID: core.ThreadID(hostcore.NewID(8)), Title: f.Title, Status: core.ThreadOpen, Origin: core.OriginAIReview, Created: now, Updated: now,
		Anchor: &core.Anchor{Project: f.Project, File: f.File, Line: f.Line},
		Comments: []core.Comment{{ID: hostcore.NewID(6), Author: core.AuthorAgent, Name: rv.Provider, Model: rv.Model, Body: "**" + f.Title + "**",
			Outgoing: words, Time: now, Severity: f.Severity, Category: f.Category, Delivered: true}}}
	t.Anchor.Text = hostcore.AnchorText(se, t.Anchor)
	return t
}

// agentsOwn says t is the session agent's open comment on f's lines, not posted yet, which the review column folds f
// into.
func agentsOwn(t core.Thread, f core.Finding) bool {
	return t.Open() && t.Anchor != nil && t.Hosted == nil && t.Origin == "" && len(t.Comments) > 0 && t.Comments[0].Author == core.AuthorAgent &&
		(t.Anchor.Project == "" || t.Anchor.Project == f.Project) && f.Near(*t.Anchor)
}
