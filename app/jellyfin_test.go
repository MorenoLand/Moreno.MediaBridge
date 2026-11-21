package app

import (
	"encoding/json"
	"testing"
)

// The admin flag lives under User.Policy, not at the top level of User.
// encoding/json does not traverse dotted tag paths, so this test pins the
// nesting: a regression here would silently report every admin as a
// non-admin.
func TestJellyfinUserAdminParsing(t *testing.T) {
	adminPayload := []byte(`{
		"AccessToken": "tok",
		"ServerId": "srv",
		"User": {
			"Id": "u1",
			"Name": "admin",
			"Policy": {"IsAdministrator": true}
		}
	}`)

	var admin jellyfinAuthResponse
	if err := json.Unmarshal(adminPayload, &admin); err != nil {
		t.Fatalf("unmarshal admin response: %v", err)
	}
	if !admin.User.IsAdmin() {
		t.Errorf("expected IsAdmin() true for Policy.IsAdministrator=true")
	}

	userPayload := []byte(`{
		"AccessToken": "tok",
		"ServerId": "srv",
		"User": {
			"Id": "u2",
			"Name": "viewer",
			"Policy": {"IsAdministrator": false}
		}
	}`)

	var user jellyfinAuthResponse
	if err := json.Unmarshal(userPayload, &user); err != nil {
		t.Fatalf("unmarshal user response: %v", err)
	}
	if user.User.IsAdmin() {
		t.Errorf("expected IsAdmin() false for Policy.IsAdministrator=false")
	}

	// A missing Policy object must not error and must read as non-admin.
	barePayload := []byte(`{
		"AccessToken": "tok",
		"ServerId": "srv",
		"User": {"Id": "u3", "Name": "ghost"}
	}`)

	var bare jellyfinAuthResponse
	if err := json.Unmarshal(barePayload, &bare); err != nil {
		t.Fatalf("unmarshal policy-less response: %v", err)
	}
	if bare.User.IsAdmin() {
		t.Errorf("expected IsAdmin() false when Policy is absent")
	}
}
