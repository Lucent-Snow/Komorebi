//go:build !unix

package savepaths

import "os"

// Playtesting and local backups need a platform with link-count metadata.
func singleLink(info os.FileInfo) bool { return false }
