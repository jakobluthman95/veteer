// Package skills embeds the bundled agent skill (the veteer folder).
package skills

import "embed"

//go:embed veteer
var FS embed.FS
