package logging

import (
	"os"
	"strings"
	"testing"
)

func TestInitWritesAndNeverRequiresConsole(t *testing.T) {
	dir := t.TempDir()
	p, err := Init(dir)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	Infof("hello %d", 42)
	Warnf("careful")
	Errorf("boom")
	Close()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	text := string(data)
	for _, want := range []string{"INFO hello 42", "WARN careful", "ERROR boom"} {
		if !strings.Contains(text, want) {
			t.Fatalf("log missing %q in:\n%s", want, text)
		}
	}
}
