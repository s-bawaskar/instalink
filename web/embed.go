// Package web embeds the single-page UI that the tray app serves to the PC and the phone.
package web

import "embed"

// FS holds index.html, app.css and app.js at its root.
//
//go:embed index.html app.css app.js
var FS embed.FS
