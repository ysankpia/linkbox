// Package web holds the embedded single page user interface.
package web

import "embed"

// Files holds the assets served at / and /static/.
//
//go:embed index.html app.js styles.css
var Files embed.FS
