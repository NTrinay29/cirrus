// Package web holds the embedded browser UI.
package web

import "embed"

// FS contains index.html (app), share.html (public share page) and assets.
//
//go:embed index.html share.html favicon.svg assets
var FS embed.FS
