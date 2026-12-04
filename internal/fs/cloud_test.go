package fs

import "testing"

func TestIsCloudPath(t *testing.T) {
	home := "/Users/test"
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"/Users/test/Library/CloudStorage", true},
		{"/Users/test/Library/CloudStorage/CloudMounter", true},
		{"/Users/test/Library/CloudStorage/CloudMounter/subdir", true},
		{"/Users/test/Library/Mobile Documents/com~apple~CloudDocs", true},
		{"/Users/test/Dropbox", true},
		{"/Users/test/Dropbox/file.txt", true},
		{"/Users/test/Google Drive", true},
		{"/Users/test/Google Drive/file.txt", true},
		{"/Users/test/OneDrive", true},
		{"/Users/test/OneDrive/file.txt", true},
		{"/Users/test/Documents", false},
		{"/Users/test/Library/CloudStorageFoo", false},
		{"/Users/test/DropboxBackup", false},
		{"/Volumes/External/Library/CloudStorage", true},
	} {
		if got := isCloudPath(tc.path, home); got != tc.want {
			t.Errorf("isCloudPath(%q)=%v want %v", tc.path, got, tc.want)
		}
	}
}
