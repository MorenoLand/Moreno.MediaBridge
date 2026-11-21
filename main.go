// Command mtview serves a small read-only dashboard showing active
// Transmission transfers. Users sign in with their Jellyfin credentials;
// no password is ever stored by this service.
//
// The binary embeds its web assets, so it is a single self-contained file.
// Keep this file thin so `go run .` works from the repository root; the
// implementation lives in the app package.
package main

import "moreno.tview/app"

func main() {
	app.Run()
}
