// Package kits holds the shared kits, built into rk so that rk setup can install them without a clone.
package kits

import "embed"

//go:embed all:*
var FS embed.FS
