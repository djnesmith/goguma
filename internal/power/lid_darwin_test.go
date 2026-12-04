package power

import "testing"

// A Mac with a battery is a laptop, so its lid must read open or closed.
// "Unknown" turns every lid-closed feature off without a word: it did on
// Apple silicon, where the root domain is not at the path this used to read.
func TestLidReadsOnALaptop(t *testing.T) {
	if testing.Short() {
		t.Skip("on-device lid test skipped in short mode")
	}
	if _, _, ok := New().(*darwinPlatform).battery(); !ok {
		t.Skip("no battery: a desktop has no lid")
	}
	if got := lidReading(); got != 0 && got != 1 {
		t.Fatalf("lid reading = %d, want 0 (open) or 1 (closed)", got)
	}
}
