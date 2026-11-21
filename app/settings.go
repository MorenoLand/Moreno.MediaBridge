package app

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
)

// Daemon settings exposed through the settings window. The allowlist is the
// entire security model here: Transmission honors arbitrary session-set keys,
// including script-torrent-done-filename (command execution), so anything not
// listed below is rejected before it ever reaches the daemon. Key names match
// session-get verbatim — note the mixed conventions (kebab-case almost
// everywhere, camelCase for seedRatioLimit/seedRatioLimited).
type settingRule struct {
	kind    string   // "bool", "int", "float", "string", "options"
	min     float64  // numeric range, when hasRange
	max     float64  // numeric range, when hasRange
	maxLen  int      // strings
	options []string // options kind
}

var sessionSetRules = map[string]settingRule{
	// Download tab.
	"download-dir":                 {kind: "string", maxLen: 1024},
	"incomplete-dir-enabled":       {kind: "bool"},
	"incomplete-dir":               {kind: "string", maxLen: 1024},
	"rename-partial-files":         {kind: "bool"},
	"cache-size-mb":                {kind: "int", min: 1, max: 4096},
	"seedRatioLimited":             {kind: "bool"},
	"seedRatioLimit":               {kind: "float", min: 0, max: 10000},
	"idle-seeding-limit-enabled":   {kind: "bool"},
	"idle-seeding-limit":           {kind: "int", min: 1, max: 10080},
	"start-added-torrents":         {kind: "bool"},
	"trash-original-torrent-files": {kind: "bool"},

	// Network tab.
	"peer-port":                 {kind: "int", min: 1, max: 65535},
	"peer-port-random-on-start": {kind: "bool"},
	"port-forwarding-enabled":   {kind: "bool"},
	"peer-limit-global":         {kind: "int", min: 1, max: 10000},
	"peer-limit-per-torrent":    {kind: "int", min: 1, max: 10000},
	"pex-enabled":               {kind: "bool"},
	"dht-enabled":               {kind: "bool"},
	"lpd-enabled":               {kind: "bool"},
	"utp-enabled":               {kind: "bool"},
	"tcp-enabled":               {kind: "bool"},
	"encryption":                {kind: "options", options: []string{"required", "preferred", "tolerated"}},
	"blocklist-enabled":         {kind: "bool"},
	"blocklist-url":             {kind: "string", maxLen: 2048},

	// Bandwidth tab.
	"speed-limit-down-enabled": {kind: "bool"},
	"speed-limit-down":         {kind: "int", min: 0, max: 10000000},
	"speed-limit-up-enabled":   {kind: "bool"},
	"speed-limit-up":           {kind: "int", min: 0, max: 10000000},
	"alt-speed-enabled":        {kind: "bool"},
	"alt-speed-down":           {kind: "int", min: 0, max: 10000000},
	"alt-speed-up":             {kind: "int", min: 0, max: 10000000},
	"alt-speed-time-enabled":   {kind: "bool"},
	"alt-speed-time-begin":     {kind: "int", min: 0, max: 1439},
	"alt-speed-time-end":       {kind: "int", min: 0, max: 1439},
	"alt-speed-time-day":       {kind: "int", min: 0, max: 127},

	// Queue tab.
	"download-queue-enabled": {kind: "bool"},
	"download-queue-size":    {kind: "int", min: 0, max: 10000},
	"seed-queue-enabled":     {kind: "bool"},
	"seed-queue-size":        {kind: "int", min: 0, max: 10000},
	"queue-stalled-enabled":  {kind: "bool"},
	"queue-stalled-minutes":  {kind: "int", min: 1, max: 10080},
}

// unreadableSessionKeys are stripped from session-get before it leaves the
// server. Paths and the RPC session id have no business in the browser.
var unreadableSessionKeys = map[string]bool{
	"config-dir":                           true,
	"session-id":                           true,
	"script-torrent-added-filename":        true,
	"script-torrent-done-filename":         true,
	"script-torrent-done-seeding-filename": true,
}

// sanitizeSessionSettings filters a client-supplied object down to allowlisted
// keys with correctly typed, ranged values. Anything else is an error and
// nothing is applied.
func sanitizeSessionSettings(in map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(in))
	for key, val := range in {
		rule, ok := sessionSetRules[key]
		if !ok {
			return nil, fmt.Errorf("setting not allowed: %s", key)
		}
		switch rule.kind {
		case "bool":
			b, ok := val.(bool)
			if !ok {
				return nil, fmt.Errorf("setting %s needs true/false", key)
			}
			out[key] = b
		case "int":
			f, ok := val.(float64)
			if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
				return nil, fmt.Errorf("setting %s needs a whole number", key)
			}
			if f < rule.min || f > rule.max {
				return nil, fmt.Errorf("setting %s out of range", key)
			}
			out[key] = int64(f)
		case "float":
			f, ok := val.(float64)
			if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, fmt.Errorf("setting %s needs a number", key)
			}
			if f < rule.min || f > rule.max {
				return nil, fmt.Errorf("setting %s out of range", key)
			}
			out[key] = f
		case "string":
			s, ok := val.(string)
			if !ok {
				return nil, fmt.Errorf("setting %s needs text", key)
			}
			if len(s) > rule.maxLen {
				return nil, fmt.Errorf("setting %s is too long", key)
			}
			out[key] = s
		case "options":
			s, ok := val.(string)
			if !ok {
				return nil, fmt.Errorf("setting %s needs text", key)
			}
			allowed := false
			for _, o := range rule.options {
				if s == o {
					allowed = true
					break
				}
			}
			if !allowed {
				return nil, fmt.Errorf("setting %s has an unknown value", key)
			}
			out[key] = s
		default:
			return nil, fmt.Errorf("setting %s cannot be set", key)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("nothing to save")
	}
	return out, nil
}

// SessionSettings reads the daemon configuration, minus unreadable keys.
func (c *TransmissionClient) SessionSettings(ctx context.Context) (map[string]any, error) {
	raw, err := c.call(ctx, "session-get", map[string]any{})
	if err != nil {
		return nil, err
	}
	var all map[string]any
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, fmt.Errorf("transmission: bad session-get reply: %w", err)
	}
	for key := range unreadableSessionKeys {
		delete(all, key)
	}
	return all, nil
}

// SetSessionSettings applies a sanitized object via session-set.
func (c *TransmissionClient) SetSessionSettings(ctx context.Context, settings map[string]any) error {
	_, err := c.call(ctx, "session-set", settings)
	if err != nil {
		return fmt.Errorf("transmission: session-set: %w", err)
	}
	return nil
}

// PortTest asks the daemon whether its peer port is reachable. The boolean
// reports openness; any error means the check itself failed.
func (c *TransmissionClient) PortTest(ctx context.Context) (bool, error) {
	raw, err := c.call(ctx, "port-test", map[string]any{})
	if err != nil {
		return false, err
	}
	var parsed struct {
		Open bool `json:"port-is-open"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return false, fmt.Errorf("transmission: bad port-test reply: %w", err)
	}
	return parsed.Open, nil
}
