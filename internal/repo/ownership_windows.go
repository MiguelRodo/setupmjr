package repo

import "os"

// Windows exposes the read-only attribute via FileMode, not Unix permission bits.
func writableByUserOnly(info os.FileInfo) bool { return info.Mode().Perm()&0200 != 0 }
