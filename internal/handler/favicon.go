// Package handler provides the handler functions for the http server.
package handler

import (
	"net/http"

	"github.com/gowizzard/mobyspulse/files"
)

// Favicon is to return the favicon.ico file.
func Favicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/x-icon")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFileFS(w, r, files.Assets, "assets/favicon.ico")
}
