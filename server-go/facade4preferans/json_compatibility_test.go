package facade4preferans

import "testing"

func TestAIActionParserPreservesLegacyMemberMatching(t *testing.T) {
	got, err := parseAIAction("```json\n" + `{"ACTION":"play","action":"pass"}` + "\n```")
	if err != nil {
		t.Fatal(err)
	}
	if got != "pass" {
		t.Fatalf("action = %q, want last matching member pass", got)
	}
}
