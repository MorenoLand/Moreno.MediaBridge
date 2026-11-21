package app

import (
	"encoding/json"
	"testing"
)

// The Transmission sign-in option is deliberately gated. These pin the gates,
// because getting them wrong either hides a working method or offers one that
// signs in without checking anything.

func TestTransmissionAuthEnabled(t *testing.T) {
	cases := []struct {
		name string
		cfg  TransmissionConfig
		want bool
	}{
		{"nothing set stays off", TransmissionConfig{}, false},
		{"username enables it", TransmissionConfig{Username: "u"}, true},
		{"noauth enables it", TransmissionConfig{NoAuth: true}, true},
		{"password alone does not", TransmissionConfig{Password: "p"}, false},
		{"transauth alone does not", TransmissionConfig{TransAuth: true}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.TransmissionAuthEnabled(); got != tc.want {
				t.Fatalf("TransmissionAuthEnabled() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPreferredAuth(t *testing.T) {
	cases := []struct {
		name string
		cfg  TransmissionConfig
		want string
	}{
		{"default is jelly", TransmissionConfig{}, "jelly"},
		{"explicit trans when enabled", TransmissionConfig{DefaultAuth: "trans", Username: "u"}, "trans"},
		{"explicit trans via noauth", TransmissionConfig{DefaultAuth: "trans", NoAuth: true}, "trans"},
		// Asking for trans while it is disabled must not produce a login page
		// that cannot work.
		{"trans ignored when unavailable", TransmissionConfig{DefaultAuth: "trans"}, "jelly"},
		{"case insensitive", TransmissionConfig{DefaultAuth: "TRANS", Username: "u"}, "trans"},
		{"unknown value falls back", TransmissionConfig{DefaultAuth: "nonsense", Username: "u"}, "jelly"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.PreferredAuth(); got != tc.want {
				t.Fatalf("PreferredAuth() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTransmissionConfigJSONTags(t *testing.T) {
	// The documented config keys must keep their spelling; a rename here would
	// silently disable the feature on an existing deployment.
	var cfg TransmissionConfig
	if err := json.Unmarshal([]byte(`{"username":"u","password":"p","noauth":true,"transauth":true,"defaultAuth":"trans"}`), &cfg); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if cfg.Username != "u" || cfg.Password != "p" {
		t.Errorf("credentials not decoded: %+v", cfg)
	}
	if !cfg.NoAuth || !cfg.TransAuth || cfg.DefaultAuth != "trans" {
		t.Errorf("flags not decoded: %+v", cfg)
	}
}
