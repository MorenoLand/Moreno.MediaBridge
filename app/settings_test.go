package app

import (
	"testing"
)

func TestSanitizeSessionSettings(t *testing.T) {
	ok, err := sanitizeSessionSettings(map[string]any{
		"peer-port":               63984.0,
		"port-forwarding-enabled": true,
		"download-dir":            `F:\Videos\Prestaging`,
		"encryption":              "preferred",
		"seedRatioLimit":          0.0,
		"alt-speed-time-day":      127.0,
	})
	if err != nil {
		t.Fatalf("valid settings rejected: %v", err)
	}
	if ok["peer-port"] != int64(63984) {
		t.Errorf("peer-port mangled: %v", ok["peer-port"])
	}

	// Script paths must never pass, even though session-set would honor them.
	if _, err := sanitizeSessionSettings(map[string]any{
		"script-torrent-done-filename": "evil.exe",
	}); err == nil {
		t.Errorf("script filename accepted and must never be")
	}

	// Unknown keys are rejected wholesale.
	if _, err := sanitizeSessionSettings(map[string]any{
		"peer-port": 1.0, "no-such-key": true,
	}); err == nil {
		t.Errorf("unknown key accepted")
	}

	// Wrong types and out-of-range values are rejected.
	cases := []map[string]any{
		{"peer-port": "63984"},
		{"port-forwarding-enabled": 1.0},
		{"peer-port": 1.5},
		{"peer-port": 0.0},
		{"peer-port": 70000.0},
		{"encryption": "sometimes"},
		{"alt-speed-time-day": 128.0},
		{"seedRatioLimit": -1.0},
		{"download-dir": 42.0},
	}
	for i, c := range cases {
		if _, err := sanitizeSessionSettings(c); err == nil {
			t.Errorf("case %d accepted and should not have been: %v", i, c)
		}
	}

	// Empty objects save nothing.
	if _, err := sanitizeSessionSettings(map[string]any{}); err == nil {
		t.Errorf("empty settings accepted")
	}
}
