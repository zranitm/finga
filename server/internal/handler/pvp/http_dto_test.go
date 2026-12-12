package pvp

import (
	"encoding/json"
	"strings"
	"testing"

	"finga/internal/application/pvp"
	"finga/pkg/copytest"
)

// A character's standings and arena build reach the client with every field.
func TestAProfileKeepsEveryField(t *testing.T) {
	if got := copytest.Diff(copytest.Match{
		Renames: map[string]string{"Build.Bar": "Build.SkillBar"},
		Skip: map[string]string{
			"Build.Revision": "the client reads a build by its keys and traits; its revision is the module's own",
		},
	}, toPvpProfile); len(got) > 0 {
		t.Error(got)
	}
}

// A board's rows reach the client with every field.
func TestALeaderboardRowKeepsEveryField(t *testing.T) {
	match := copytest.Match{Renames: map[string]string{"Character": "CharacterID"}}
	if got := copytest.Diff(
		match,
		func(r pvp.Row) LeaderboardRowResponse { return toLeaderboard("duel", []pvp.Row{r}).Rows[0] },
	); len(
		got,
	) > 0 {
		t.Error(got)
	}
}

// What openapi.yaml calls a required array or object is one on the wire even when nothing is behind it, never null,
// which the client's parser refuses.
func TestAnEmptyProfileBuildAndBoardAreNeverNull(t *testing.T) {
	for name, v := range map[string]any{
		"a profile of nothing": toPvpProfile(pvp.Profile{}),
		"a build of nothing":   toArenaBuild(pvp.Build{}),
		"a board of nothing":   toLeaderboard("duel", nil),
	} {
		got, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(got), "null") {
			t.Errorf("%s: %s", name, got)
		}
	}
}
