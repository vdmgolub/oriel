package review_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/render"
)

// In a review session the diff's right column is the review's: the agent's comments as it makes them, worst first,
// each a click from its line and kept or dropped there, never the empty column of a reviewer nobody asked for. A
// second opinion is asked for at its foot, and what it finds joins the list, tagged.
func TestReviewColumnListsTheAgentsComments(t *testing.T) {
	s, lw, _, _, id, _ := prReviewScene(t, false)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	s.Until("the review tab", func() bool { return s.Has("Start reading") })
	s.ClickText("Start reading")
	s.Until("the column on the PR's diff, waiting on the agent", func() bool {
		return s.Has("Take() int", "The agent is reviewing the PR", "SECOND OPINION", "Get a second opinion")
	})
	if strings.Contains(s.Text(), "No second opinion yet") {
		t.Error("a review session shows the second opinion's own column")
	}

	a.Call(t, "comment", map[string]any{"file": "bucket.go", "line": 1, "severity": "nit", "category": "style", "body": "The name says nothing of rate limits.", "outgoing": "Name the package for what it limits."})
	a.Call(t, "comment", map[string]any{"file": "bucket.go", "line": 3, "severity": "high", "category": "correctness", "body": "Take ignores n: checked every caller.", "outgoing": "Takes one whatever the cost."})
	s.Until("the agent's comments in the column, worst first", func() bool {
		return s.Has("2 comments · 0 triaged", "1 HIGH", "1 NIT", "CORRECTNESS: HIGH", "bucket.go:3", "STYLE: NIT", "bucket.go:1")
	})
	high, nit := s.Within("Review comments", "Show bucket.go:3"), s.Within("Review comments", "Show bucket.go:1")
	if high.Bounds.Min.Y >= nit.Bounds.Min.Y {
		t.Error("the high comment isn't above the nit")
	}

	// A click on a comment shows it at its line: it's the review's selected comment.
	s.Click(apptest.Centre(high.Bounds), 0)
	s.Until("the comment selected", func() bool {
		n := s.NodeRole(render.RoleGroup, "correctness: high: Takes one whatever the cost.")
		return n != nil && n.Selected
	})

	// Drop from the column.
	s.Click(apptest.Centre(s.Within("correctness: high: Takes one", "Drop").Bounds), 0)
	s.UntilState("the comment dropped", func(st core.State) bool {
		sess, _ := st.Session(id)
		se := sess.Snapshot()
		for _, th := range se.Threads {
			if len(th.Comments) > 0 && th.Comments[0].Outgoing == "Takes one whatever the cost." {
				return th.Status == core.ThreadResolved
			}
		}
		return false
	})
	s.Until("the count triaged", func() bool { return s.Has("2 comments · 1 triaged") })

	// A second opinion, asked for at the foot; its finding on a line the agent commented on folds into that comment, tagged.
	s.Click(apptest.Centre(s.NodeRole(render.RoleButton, "Get a second opinion").Bounds), 0)
	rv := lw.Fake.WaitStarted(t)
	if rv.Spec.Pack.Name != hostapi.AIReviewPack {
		t.Fatalf("the second opinion started on the %q pack", rv.Spec.Pack.Name)
	}
	s.Until("the second opinion reading", func() bool { return s.Has("is reading the PR…") })
	rv.Call(t, "finding", map[string]any{"severity": "medium", "category": "tests", "title": "No test for an empty bucket", "file": "bucket.go", "line": 2})
	s.Until("its finding folded into the agent's comment, tagged", func() bool {
		return s.Has("agent + second opinion", "2 comments · 1 triaged")
	})
	// One on lines of their own is a thread there, tagged as the second opinion's.
	rv.Call(t, "finding", map[string]any{"severity": "critical", "category": "security", "title": "Keys are logged", "file": "doc.go", "line": 1})
	rv.Emit(agent.TurnEnd{})
	s.Until("its own finding a thread, tagged", func() bool {
		return s.Has("SECURITY: CRITICAL", "second opinion", "Keys are logged", "doc.go:1", "3 comments · 1 triaged", "Ask again", "From fake")
	})
}
