package kanban

import (
	"testing"
	"time"
)

// TestEntitle: topics gather under the title they were done for, a new title
// starts a root, and what didn't change adds nothing.
func TestEntitle(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	c := Card{Title: "fix the S3 retry in writer.go", Created: at}
	if c.Topic() != "" || c.TitleTree(9, 9) != "" {
		t.Fatal("a card not named yet has no history")
	}
	step := func(title, topic, now string) {
		t.Helper()
		at = at.Add(time.Hour)
		c.Entitle(title, topic, at)
		if c.Topic() != now {
			t.Fatalf("topic %q, want %q", c.Topic(), now)
		}
	}
	step("Billing exports", "Pick the bucket region", "Pick the bucket region")
	step("billing exports", "pick the bucket region", "Pick the bucket region")
	step("Billing exports", "", "Pick the bucket region")
	step("Billing exports", "Billing Exports", "Pick the bucket region")
	step("Billing exports", "Add tests", "Add tests")
	old := c
	step("Release pipeline", "", "")
	step("Release pipeline", "Sign the MSI", "Sign the MSI")
	want := "- Billing exports\n  - fix the S3 retry in writer.go\n  - Pick the bucket region\n  - Add tests\n- Release pipeline\n  - Sign the MSI\n"
	if got := c.TitleTree(9, 9); got != want || c.Title != "Release pipeline" {
		t.Errorf("title %q, tree\n%s", c.Title, got)
	}
	if got := c.TitleTree(2, 1); got != "- Billing exports\n  - Add tests\n- Release pipeline\n  - Sign the MSI\n" {
		t.Errorf("cut tree\n%s", got)
	}
	if !c.Titles[0].At.Equal(c.Created) || !c.Titles[0].Topics[0].At.Equal(c.Created) || !c.Titles[1].At.Equal(at.Add(-time.Hour)) || !c.Titles[1].Topics[0].At.Equal(at) {
		t.Errorf("times %+v", c.Titles)
	}
	if len(old.Titles) != 1 {
		t.Error("a copy of the card changed with it")
	}
	if !c.Matches("'bucket region") {
		t.Error("the search finds a card by what it did")
	}
	same := Card{Title: "Billing"}
	same.Entitle("Billing", "", at)
	if len(same.Titles) != 1 || len(same.Titles[0].Topics) != 0 {
		t.Errorf("same title: %+v", same.Titles)
	}
}
