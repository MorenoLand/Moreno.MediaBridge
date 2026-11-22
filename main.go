// Command mediabridge serves a Jellyfin-authenticated Transmission dashboard
// with library management, discovery, and a request queue.
//
// The binary embeds its web assets, so it is a single self-contained file.
// Keep this file thin so `go run .` works from the repository root; the
// implementation lives in the app package.
package main

import "moreno.mediabridge/app"

func main() {
	app.Run()
}
