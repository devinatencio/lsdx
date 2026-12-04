package fs

import (
	"os"
	"path/filepath"
	"strings"
)

// IsCloudPath reports whether abs is a known cloud-sync directory or lies
// inside one. Reads under iCloud Drive, file providers and third-party sync
// roots can block while the provider materialises metadata, and a blocked
// kernel read cannot be interrupted with Ctrl-C. Recursive scans prune these
// paths unless the caller opts in or explicitly makes one the scan root.
func IsCloudPath(abs string) bool {
	home, _ := os.UserHomeDir()
	return isCloudPath(abs, home)
}

func isCloudPath(abs, home string) bool {
	p := filepath.ToSlash(abs)
	for _, suffix := range []string{"/Library/Mobile Documents", "/Library/CloudStorage"} {
		if strings.HasSuffix(p, suffix) || strings.Contains(p, suffix+"/") {
			return true
		}
	}
	if home == "" {
		return false
	}
	h := filepath.ToSlash(home)
	for _, name := range []string{"Dropbox", "Google Drive", "OneDrive"} {
		root := h + "/" + name
		if p == root || strings.HasPrefix(p, root+"/") {
			return true
		}
	}
	return false
}
