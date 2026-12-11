package review_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// bucketWithRefill is bucket.go with a line after Take, so a card can be seen to sit between the two.
const bucketWithRefill = "package ratelimit\n\nfunc Take() int { return 1 }\n\nfunc Refill() {}\n"

// A second opinion's finding on a line is a thread there at once: its card shows at its line in the diff and in the
// editor, and its item in the review column brings it into view. A reply on the card goes to the agent, and the
// agent's new words for the author are what the review posts.
func TestASecondOpinionsFindingIsAThreadOnItsLine(t *testing.T) {
	s, lw, _, _, id, _ := prReviewSceneOf(t, false, bucketWithRefill)
	a := lw.Fake.WaitStarted(t)
	for a.Spec.Pack.Name != "review" {
		a = lw.Fake.WaitStarted(t)
	}
	a.WaitSent(t)
	sess, _ := s.Store().State().Session(id)
	a.Call(t, "reply", map[string]any{"thread": string(sess.Snapshot().Threads[0].ID), "body": "**Comment**\n\nReads fine.", "no_outgoing": true})
	a.Emit(agent.TurnEnd{})
	s.Until("the review tab", func() bool { return s.Has("Start reading") })
	s.ClickText("Start reading")
	s.Until("the column on the PR's diff", func() bool { return s.Has("Refill() {}", "Get a second opinion") })

	s.Click(apptest.Centre(s.NodeRole(render.RoleButton, "Get a second opinion").Bounds), 0)
	rv := lw.Fake.WaitStarted(t)
	rv.Call(t, "finding", map[string]any{"severity": "medium", "category": "tests", "title": "No test for an empty bucket",
		"body": "An empty bucket is never tested.", "file": "bucket.go", "line": 3})
	rv.Emit(agent.TurnEnd{})
	var th core.Thread
	s.UntilState("the finding's thread", func(st core.State) bool {
		sess, _ := st.Session(id)
		se := sess.Snapshot()
		for _, f := range se.Findings {
			if f.Thread != "" {
				th, _ = se.Thread(f.Thread)
				return true
			}
		}
		return false
	})

	// onLine3 says the thread's card sits under line 3 (Take) and over line 5 (Refill).
	onLine3 := func() bool {
		card := s.Find("An empty bucket is never tested.")
		take, ok1 := s.TextStart("Take")
		refill, ok2 := s.TextStart("Refill")
		return card != nil && ok1 && ok2 && card.Bounds.Min.Y >= take.Y && card.Bounds.Max.Y <= refill.Y
	}

	// In the diff: a click on its item shows its card at its line, once.
	s.Click(apptest.Centre(s.Within("Review comments", "Show bucket.go:3").Bounds), 0)
	s.Until("the thread's card under line 3 in the diff", onLine3)
	if n := s.Count("An empty bucket is never tested."); n != 1 {
		t.Errorf("the finding shows %d times in the diff, want once", n)
	}

	// In the editor: the same card on the same line.
	var dir string
	s.UntilState("the session's checkout", func(st core.State) bool {
		sess, _ := st.Session(id)
		for _, p := range sess.Snapshot().Projects {
			dir = p.Dir
		}
		return dir != ""
	})
	s.Run("editor.open", registry.Args{"path": filepath.Join(dir, "bucket.go")})
	s.Until("the thread's card under line 3 in the editor", onLine3)

	// A reply on the card goes to the agent; its answer's words for the author are what the review posts.
	s.ClickText("Reply…")
	s.TypeText("Say how to test it.")
	s.Press("<CR>")
	if in := a.WaitSent(t); !strings.Contains(in.Text, "Say how to test it.") {
		t.Errorf("the reply sent %q", in.Text)
	}
	a.Call(t, "reply", map[string]any{"thread": string(th.ID), "body": "Reworded.", "outgoing": "Add a Take test on an empty bucket."})
	a.Emit(agent.TurnEnd{})
	s.Run("diff.open", registry.Args{"root": dir, "file": "bucket.go", "line": 3})
	s.Until("the new words in the column, from the reply", func() bool { return s.Has("from reply", "Add a Take test on an empty bucket.") })
}
