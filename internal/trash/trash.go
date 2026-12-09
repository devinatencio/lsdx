// Package trash moves files into a managed, restorable trash.
//
// It is deliberately separate from internal/fs: the scanner stays read-only.
// The only way files leave their original location is an explicit `lsx trash`
// invocation, and they are moved into a session directory with a manifest, so
// they can be restored. Nothing here unlinks a file.
package trash

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// SchemaVersion is the manifest format version.
const SchemaVersion = 1

// Entry is one moved path.
type Entry struct {
	Original string `json:"original"`
	Trashed  string `json:"trashed"` // relative to the session directory
	Size     int64  `json:"size"`
	Mode     string `json:"mode,omitempty"`
}

// Candidate is one path to move and the size to report for it. Directories
// should carry their subtree size so the manifest matches the preview.
type Candidate struct {
	Path string
	Size int64
}

// Session is one trash operation and its undo information.
type Session struct {
	SchemaVersion int       `json:"schema_version"`
	ID            string    `json:"id"`
	Created       time.Time `json:"created"`
	Roots         []string  `json:"roots,omitempty"`
	Query         string    `json:"query,omitempty"`
	Items         int       `json:"items"`
	Total         int64     `json:"total"`
	Entries       []Entry   `json:"entries"`
}

// Meta describes the command that produced a session.
type Meta struct {
	Roots []string
	Query string
}

// Dir returns the managed trash directory. LSDX_TRASH_DIR overrides it, which
// is useful for tests and for users who keep data outside $XDG_DATA_HOME.
func Dir() (string, error) {
	if d := strings.TrimSpace(os.Getenv("LSDX_TRASH_DIR")); d != "" {
		return d, nil
	}
	if d := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); d != "" {
		return filepath.Join(d, "lsdx", "trash"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "lsdx", "trash"), nil
}

// Move relocates candidates into a new trash session. If any move fails, every
// path already moved is put back and the session directory is removed.
func Move(candidates []Candidate, meta Meta) (*Session, error) {
	if len(candidates) == 0 {
		return nil, errors.New("trash: no paths")
	}
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	id, err := newID()
	if err != nil {
		return nil, err
	}
	sessionDir := filepath.Join(dir, "sessions", id)
	filesDir := filepath.Join(sessionDir, "files")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return nil, fmt.Errorf("trash: create session: %w", err)
	}

	session := &Session{
		SchemaVersion: SchemaVersion,
		ID:            id,
		Created:       time.Now().UTC(),
		Roots:         append([]string(nil), meta.Roots...),
		Query:         meta.Query,
	}
	moved := make([]Entry, 0, len(candidates))
	for i, c := range candidates {
		abs, err := filepath.Abs(c.Path)
		if err != nil {
			rollback(sessionDir, moved)
			return nil, fmt.Errorf("trash %q: %w", c.Path, err)
		}
		info, err := os.Lstat(abs)
		if err != nil {
			rollback(sessionDir, moved)
			return nil, fmt.Errorf("trash %q: %w", c.Path, err)
		}
		rel := filepath.Join("files", fmt.Sprintf("%04d-%s", i+1, safeBase(filepath.Base(abs))))
		dest := filepath.Join(sessionDir, rel)
		if err := os.Rename(abs, dest); err != nil {
			cause := fmt.Errorf("trash %q: %w", c.Path, err)
			if errors.Is(err, syscall.EXDEV) {
				cause = fmt.Errorf("trash %q: cross-device move is not supported; keep %s on the same volume as %s", c.Path, c.Path, dir)
			}
			return nil, failMove(sessionDir, session, moved, cause)
		}
		entry := Entry{
			Original: abs,
			Trashed:  rel,
			Size:     c.Size,
			Mode:     info.Mode().String(),
		}
		session.Entries = append(session.Entries, entry)
		session.Items++
		session.Total += entry.Size
		moved = append(moved, entry)
	}

	if err := writeManifest(sessionDir, session); err != nil {
		return nil, failMove(sessionDir, session, moved, err)
	}
	return session, nil
}

// failMove puts already-moved entries back. If any cannot be restored (for
// example because the disk is full), the session directory is kept and a
// recovery manifest is written for the stranded files. Never delete a session
// directory while it still contains a file.
func failMove(sessionDir string, session *Session, moved []Entry, cause error) error {
	stranded := rollback(sessionDir, moved)
	if len(stranded) == 0 {
		return cause
	}
	rec := &Session{
		SchemaVersion: SchemaVersion,
		ID:            session.ID,
		Created:       session.Created,
		Roots:         session.Roots,
		Query:         session.Query,
		Entries:       stranded,
	}
	for _, e := range stranded {
		rec.Items++
		rec.Total += e.Size
	}
	// Best effort: if the disk is full this may fail too, but the files stay
	// in the session directory and the error points at it.
	_ = writeManifest(sessionDir, rec)
	return fmt.Errorf("%w; %d file(s) could not be moved back and remain in %s", cause, len(stranded), sessionDir)
}

// List returns sessions newest first. Unreadable or malformed manifests are
// skipped so one bad file cannot hide the rest of the trash.
func List() ([]Session, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(dir, "sessions"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]Session, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, "sessions", entry.Name(), "manifest.json"))
		if err != nil {
			continue
		}
		var s Session
		if err := json.Unmarshal(data, &s); err != nil || s.ID == "" {
			continue
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Created.Equal(out[j].Created) {
			return out[i].Created.After(out[j].Created)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// Restore moves a session's files back to their original paths. It refuses to
// overwrite an existing destination and rolls back partial restores.
func Restore(id string) (*Session, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	if id == "" || id == "last" {
		sessions, err := List()
		if err != nil {
			return nil, err
		}
		if len(sessions) == 0 {
			return nil, errors.New("trash: nothing to restore")
		}
		id = sessions[0].ID
	}
	if id != filepath.Base(id) || strings.ContainsAny(id, `/\`) {
		return nil, fmt.Errorf("trash: invalid session id %q", id)
	}
	sessionDir := filepath.Join(dir, "sessions", id)
	data, err := os.ReadFile(filepath.Join(sessionDir, "manifest.json"))
	if err != nil {
		return nil, fmt.Errorf("trash: session %q: %w", id, err)
	}
	var s Session
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("trash: session %q: %w", id, err)
	}
	if s.ID != id {
		return nil, fmt.Errorf("trash: session %q has id %q", id, s.ID)
	}

	// Preflight every destination so a collision cannot leave a half-restore.
	for _, e := range s.Entries {
		if err := safeSessionPath(sessionDir, e.Trashed); err != nil {
			return nil, err
		}
		if !filepath.IsAbs(e.Original) {
			return nil, fmt.Errorf("trash: session %q has a non-absolute path %q", id, e.Original)
		}
		if _, err := os.Lstat(e.Original); err == nil {
			return nil, fmt.Errorf("trash: restore %q: destination already exists", e.Original)
		} else if !os.IsNotExist(err) {
			return nil, fmt.Errorf("trash: restore %q: %w", e.Original, err)
		}
	}

	restored := make([]Entry, 0, len(s.Entries))
	for _, e := range s.Entries {
		if err := os.MkdirAll(filepath.Dir(e.Original), 0o755); err != nil {
			rollbackRestore(sessionDir, restored)
			return nil, fmt.Errorf("trash: restore %q: %w", e.Original, err)
		}
		if err := os.Rename(filepath.Join(sessionDir, e.Trashed), e.Original); err != nil {
			rollbackRestore(sessionDir, restored)
			return nil, fmt.Errorf("trash: restore %q: %w", e.Original, err)
		}
		restored = append(restored, e)
	}
	if err := os.RemoveAll(sessionDir); err != nil {
		return nil, fmt.Errorf("trash: restored session %q but could not remove %s: %w", id, sessionDir, err)
	}
	return &s, nil
}

// Empty permanently removes every session in the managed trash. It is the
// only operation that destroys data; callers must confirm before calling it.
func Empty() error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dir, "sessions")); err != nil {
		return fmt.Errorf("trash: empty: %w", err)
	}
	return nil
}

func newID() (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b[:]), nil
}

func safeBase(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || name == string(filepath.Separator) {
		return "item"
	}
	r := []rune(name)
	if len(r) > 80 {
		name = string(r[:80])
	}
	return name
}

func writeManifest(sessionDir string, s *Session) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("trash: encode manifest: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(filepath.Join(sessionDir, "manifest.json"), data, 0o600); err != nil {
		return fmt.Errorf("trash: write manifest: %w", err)
	}
	return nil
}

func safeSessionPath(sessionDir, rel string) error {
	clean := filepath.Clean(rel)
	if clean == "." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || clean == ".." || filepath.IsAbs(clean) {
		return fmt.Errorf("trash: invalid stored path %q", rel)
	}
	inside := filepath.Join(sessionDir, clean)
	if !strings.HasPrefix(inside, sessionDir+string(filepath.Separator)) {
		return fmt.Errorf("trash: stored path %q escapes the session", rel)
	}
	return nil
}

func rollback(sessionDir string, moved []Entry) []Entry {
	var stranded []Entry
	for i := len(moved) - 1; i >= 0; i-- {
		dst := filepath.Join(sessionDir, moved[i].Trashed)
		if err := os.Rename(dst, moved[i].Original); err != nil {
			stranded = append(stranded, moved[i])
		}
	}
	if len(stranded) == 0 {
		_ = os.RemoveAll(sessionDir)
	}
	return stranded
}

func rollbackRestore(sessionDir string, restored []Entry) {
	for i := len(restored) - 1; i >= 0; i-- {
		_ = os.Rename(restored[i].Original, filepath.Join(sessionDir, restored[i].Trashed))
	}
}
