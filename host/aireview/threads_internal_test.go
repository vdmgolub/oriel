package aireview

import (
	"testing"

	"github.com/liamg/oriel/core"
)

// A finding folds only into a comment the review column can still list it with: the agent's own, open, on its
// project's lines, and not posted to the code host yet.
func TestAFindingFoldsOnlyIntoTheAgentsUnpostedComment(t *testing.T) {
	f := core.Finding{Project: "api", File: "bucket.go", Line: 4}
	agents := func(change func(*core.Thread)) core.Thread {
		t := core.Thread{Status: core.ThreadOpen, Anchor: &core.Anchor{Project: "api", File: "bucket.go", Line: 3},
			Comments: []core.Comment{{Author: core.AuthorAgent}}}
		change(&t)
		return t
	}
	for name, c := range map[string]struct {
		t    core.Thread
		want bool
	}{
		"the agent's":        {agents(func(*core.Thread) {}), true},
		"posted":             {agents(func(t *core.Thread) { t.Hosted = &core.HostThread{} }), false},
		"resolved":           {agents(func(t *core.Thread) { t.Status = core.ThreadResolved }), false},
		"another project's":  {agents(func(t *core.Thread) { t.Anchor.Project = "web" }), false},
		"far":                {agents(func(t *core.Thread) { t.Anchor.Line = 9 }), false},
		"the user's":         {agents(func(t *core.Thread) { t.Comments[0].Author = core.AuthorYou }), false},
		"a second opinion's": {agents(func(t *core.Thread) { t.Origin = core.OriginAIReview }), false},
	} {
		if got := agentsOwn(c.t, f); got != c.want {
			t.Errorf("%s: folds %v, want %v", name, got, c.want)
		}
	}
}
