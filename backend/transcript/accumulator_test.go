package transcript

import (
	"strings"
	"testing"
)

func TestPartialReplacesAndCommitAppends(t *testing.T) {
	var a Accumulator
	if err := a.ApplyJSON(`[
		{"type":"partial","open":[{"text":"Halo,"},{"text":"ini","join":true}],"tail":[{"text":"dunia"}]},
		{"type":"partial","open":[{"text":"Halo,"}],"tail":[{"text":"ini"}]},
		{"type":"commit","words":[{"text":"Halo,"},{"text":"ini"}]},
		{"type":"partial","open":[{"text":"percobaan"}]}
	]`); err != nil {
		t.Fatal(err)
	}
	snap := a.Snapshot()
	if snap.Committed != "Halo, ini" {
		t.Fatalf("committed = %q", snap.Committed)
	}
	if snap.Partial != "percobaan" {
		t.Fatalf("partial = %q", snap.Partial)
	}
	if snap.Text != "Halo, ini percobaan" {
		t.Fatalf("text = %q", snap.Text)
	}
	if snap.Words != 3 {
		t.Fatalf("words = %d", snap.Words)
	}
}

func TestDuplicatePartialIsNotDuplicated(t *testing.T) {
	var a Accumulator
	_ = a.ApplyJSON(`[{"type":"partial","open":[{"text":"satu"}]}]`)
	_ = a.ApplyJSON(`[{"type":"partial","open":[{"text":"satu"}]}]`)
	_ = a.ApplyJSON(`[{"type":"partial","open":[{"text":"satu"}]}]`)
	if got := a.Snapshot().Text; got != "satu" {
		t.Fatalf("repeated partial produced %q", got)
	}
}

func TestJoinWordsRespectsJoinFlag(t *testing.T) {
	words := []Word{
		{Text: "Halo,"}, {Text: "ini"}, {Text: "percobaan."},
		{Text: "Pertama."}, {Text: "\n\n", Join: true}, {Text: "Kedua.", Join: true},
	}
	got := JoinWords(words)
	want := "Halo, ini percobaan. Pertama.\n\nKedua."
	if got != want {
		t.Fatalf("join = %q, want %q", got, want)
	}
}

func TestReplaceEventWinsOverCommits(t *testing.T) {
	var a Accumulator
	_ = a.ApplyJSON(`[{"type":"commit","words":[{"text":"lama"}]},{"type":"replace","words":[{"text":"baru"},{"text":"sekali"}]}]`)
	if got := a.Snapshot().Committed; got != "baru sekali" {
		t.Fatalf("committed = %q", got)
	}
}

func TestEouDoesNotAlterText(t *testing.T) {
	var a Accumulator
	_ = a.ApplyJSON(`[{"type":"commit","words":[{"text":"Halo."}]},{"type":"eou","at":1.2,"p":0.9}]`)
	if got := a.Snapshot().Text; got != "Halo." {
		t.Fatalf("text = %q", got)
	}
}

func TestInvalidJSONReturnsError(t *testing.T) {
	var a Accumulator
	if err := a.ApplyJSON(`not-json`); err == nil || !strings.Contains(err.Error(), "parse") {
		t.Fatalf("expected parse error, got %v", err)
	}
}

func TestParseWords(t *testing.T) {
	words, err := ParseWords(`[{"text":"Halo,"},{"text":"dunia."}]`)
	if err != nil || len(words) != 2 {
		t.Fatalf("words=%v err=%v", words, err)
	}
}
