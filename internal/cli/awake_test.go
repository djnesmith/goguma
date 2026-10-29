package cli

import (
	"testing"
	"time"
)

func TestParseAwakeArg(t *testing.T) {
	tests := []struct {
		arg     string
		want    time.Duration
		extend  bool
		wantErr bool
	}{
		{"30m", 30 * time.Minute, false, false},
		{"1h 30m", 90 * time.Minute, false, false},
		{"off", 0, false, false},
		{"-5m", 0, false, false},
		{"+30m", 30 * time.Minute, true, false},
		{" + 30m", 30 * time.Minute, true, false},
		{"+off", 0, false, true},
		{"+0s", 0, false, true},
		{"+-5m", 0, false, true},
		{"+", 0, false, true},
	}
	for _, tc := range tests {
		want, extend, err := parseAwakeArg(tc.arg)
		if (err != nil) != tc.wantErr {
			t.Errorf("parseAwakeArg(%q) err = %v, want error %v", tc.arg, err, tc.wantErr)
			continue
		}
		if want != tc.want || extend != tc.extend {
			t.Errorf("parseAwakeArg(%q) = %s, %v; want %s, %v", tc.arg, want, extend, tc.want, tc.extend)
		}
	}
}
