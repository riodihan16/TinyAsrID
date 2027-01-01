// Package transcript turns TinyASR JSON events into two separate transcript views:
// words the runtime has committed, and the replaceable partial tail.
//
// Nothing here is ever injected into another application. The final second-pass
// transcript is produced by backend/asr and only that final text is sent to the
// injector.
package transcript

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Word is one recognised word as emitted by TinyASR. Join means the word is
// written without a space before it (paragraph breaks, Chinese, Khmer, ...).
type Word struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Join  bool    `json:"join,omitempty"`
}

// Event is one element of the JSON array returned by tinyasr_session_push or
// tinyasr_session_finish.
type Event struct {
	Type  string  `json:"type"`
	Words []Word  `json:"words"`
	Open  []Word  `json:"open"`
	Tail  []Word  `json:"tail"`
	At    float64 `json:"at"`
	P     float64 `json:"p"`
}

// Snapshot is the derived transcript at one point in time.
type Snapshot struct {
	Committed string `json:"committed"`
	Partial   string `json:"partial"`
	Text      string `json:"text"`
	Words     int    `json:"words"`
	Chars     int    `json:"chars"`
}

// Accumulator applies commit / replace / partial events. Committed words only
// grow (or are replaced at finish when the paragraph model is active); partial
// words are replaced wholesale by every partial event.
type Accumulator struct {
	committed   []Word
	partialOpen []Word
	partialTail []Word
}

// ApplyJSON parses one event array and applies it. An empty string is a no-op.
func (a *Accumulator) ApplyJSON(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var events []Event
	if err := json.Unmarshal([]byte(raw), &events); err != nil {
		return fmt.Errorf("parse TinyASR events: %w", err)
	}
	a.Apply(events)
	return nil
}

// Apply applies decoded events in order.
func (a *Accumulator) Apply(events []Event) {
	for _, ev := range events {
		switch ev.Type {
		case "commit":
			a.committed = append(a.committed, ev.Words...)
		case "replace":
			a.committed = append([]Word(nil), ev.Words...)
		case "partial":
			a.partialOpen = append([]Word(nil), ev.Open...)
			a.partialTail = append([]Word(nil), ev.Tail...)
		case "eou":
			// Diagnostic only: it does not change text.
		}
	}
}

// Reset clears all state for a new dictation.
func (a *Accumulator) Reset() {
	a.committed = nil
	a.partialOpen = nil
	a.partialTail = nil
}

// CommittedWords returns a copy of the committed words.
func (a *Accumulator) CommittedWords() []Word {
	return append([]Word(nil), a.committed...)
}

// Snapshot returns the current committed and partial text.
func (a *Accumulator) Snapshot() Snapshot {
	committed := JoinWords(a.committed)
	partialWords := make([]Word, 0, len(a.partialOpen)+len(a.partialTail))
	partialWords = append(partialWords, a.partialOpen...)
	partialWords = append(partialWords, a.partialTail...)
	partial := JoinWords(partialWords)

	text := committed
	if partial != "" {
		if text == "" || strings.HasSuffix(text, "\n") {
			text += partial
		} else {
			text += " " + partial
		}
	}
	return Snapshot{
		Committed: committed,
		Partial:   partial,
		Text:      text,
		Words:     len(strings.Fields(text)),
		Chars:     utf8.RuneCountInString(text),
	}
}

// JoinWords follows the TinyASR word joining contract: a space precedes a word
// unless the word carries join=true (paragraph markers are join=true words
// whose text is "\n" or "\n\n").
func JoinWords(words []Word) string {
	var b strings.Builder
	for _, w := range words {
		if w.Text == "" {
			continue
		}
		if b.Len() > 0 && !w.Join {
			b.WriteByte(' ')
		}
		b.WriteString(w.Text)
	}
	return b.String()
}

// ParseWords decodes the JSON array returned by tinyasr_file_next.
func ParseWords(raw string) ([]Word, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil, nil
	}
	var words []Word
	if err := json.Unmarshal([]byte(raw), &words); err != nil {
		return nil, fmt.Errorf("parse TinyASR words: %w", err)
	}
	return words, nil
}
