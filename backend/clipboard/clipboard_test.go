package clipboard

import "testing"

func TestSetGetTextUnicode(t *testing.T) {
	old, hadOld, _ := GetText()
	defer func() {
		if hadOld {
			_ = SetText(old)
		}
	}()

	samples := []string{
		"Halo, ini percobaan menggunakan TinyType — untuk mengetik!",
		"Baris pertama.\nBaris kedua: 1.000.000 rupiah, 25°C.",
	}
	for _, want := range samples {
		if err := SetText(want); err != nil {
			t.Fatalf("SetText: %v", err)
		}
		got, had, err := GetText()
		if err != nil {
			t.Fatalf("GetText: %v", err)
		}
		if !had || got != want {
			t.Fatalf("clipboard round trip = %q (had=%v), want %q", got, had, want)
		}
	}
}

func TestSequenceNumberChangesOnSet(t *testing.T) {
	old, hadOld, _ := GetText()
	defer func() {
		if hadOld {
			_ = SetText(old)
		}
	}()
	before := SequenceNumber()
	if err := SetText("tinytype-sequence-test"); err != nil {
		t.Fatalf("SetText: %v", err)
	}
	after := SequenceNumber()
	if after == before {
		t.Fatalf("sequence number did not change: %d", before)
	}
}
