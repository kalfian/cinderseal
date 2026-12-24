//go:build !unix

package mcpserver

import "io/fs"

// checkPrivate cannot check anything here: Windows keeps permissions in access
// control lists, which files inherit from their folder. See docs/MCP.md.
func checkPrivate(fs.FileInfo) error { return nil }
