package render

import (
	"encoding/json"
	"io"
	"time"

	"github.com/devinatencio/lsdx/internal/entry"
)

func init() {
	Register(Renderer{
		Name: "json",
		Needs: func(Options) entry.Needs {
			return entry.NeedSize | entry.NeedMode | entry.NeedMtime | entry.NeedOwner | entry.NeedLink
		},
		Render: func(w io.Writer, snap *entry.Snapshot, o Options) error {
			return renderJSON(w, snap, o)
		},
	})
}

// JSONSchemaVersion is the version of the machine-readable contract. Bump it
// only for a breaking change; additive fields keep the version stable.
const JSONSchemaVersion = 1

type jsonDoc struct {
	SchemaVersion int         `json:"schema_version"`
	Root          string      `json:"root"`
	IsFile        bool        `json:"is_file,omitempty"`
	Truncated     bool        `json:"truncated,omitempty"`
	Warnings      []string    `json:"warnings,omitempty"`
	Repo          *jsonRepo   `json:"repo,omitempty"`
	Entries       []jsonEntry `json:"entries"`
}

type jsonRepo struct {
	Root     string `json:"root"`
	Branch   string `json:"branch,omitempty"`
	Upstream string `json:"upstream,omitempty"`
	Head     string `json:"head,omitempty"`
	Ahead    int    `json:"ahead,omitempty"`
	Behind   int    `json:"behind,omitempty"`
}

type jsonEntry struct {
	Name     string        `json:"name"`
	Path     string        `json:"path"`
	Kind     string        `json:"kind"`
	Size     *int64        `json:"size,omitempty"`
	Mode     string        `json:"mode,omitempty"`
	Mtime    string        `json:"mtime,omitempty"`
	UID      *uint32       `json:"uid,omitempty"`
	GID      *uint32       `json:"gid,omitempty"`
	Nlink    *uint32       `json:"nlink,omitempty"`
	Target   string        `json:"target,omitempty"`
	Git      string        `json:"git,omitempty"`
	Detected *jsonDetected `json:"detected,omitempty"`
	Err      string        `json:"error,omitempty"`
	Depth    int           `json:"depth"`
	Parent   int           `json:"parent"`
}

type jsonDetected struct {
	Description string `json:"description,omitempty"`
	MIME        string `json:"mime,omitempty"`
	Language    string `json:"language,omitempty"`
	Interpreter string `json:"interpreter,omitempty"`
	Binary      bool   `json:"binary,omitempty"`
	Source      string `json:"source,omitempty"`
}

func renderJSON(w io.Writer, snap *entry.Snapshot, o Options) error {
	doc := jsonDoc{
		SchemaVersion: JSONSchemaVersion,
		Root:          snap.Root,
		IsFile:        snap.IsFile,
		Truncated:     snap.Truncated,
	}
	if o.Git != nil {
		r := o.Git.Repo
		doc.Repo = &jsonRepo{
			Root:     r.Root,
			Branch:   r.Branch,
			Upstream: r.Upstream,
			Head:     r.Head,
			Ahead:    r.Ahead,
			Behind:   r.Behind,
		}
	}
	for _, warn := range snap.Warns {
		doc.Warnings = append(doc.Warnings, warn.String())
	}
	doc.Entries = make([]jsonEntry, 0, len(snap.Entries))
	for i := range snap.Entries {
		e := &snap.Entries[i]
		je := jsonEntry{
			Name:   e.Name,
			Path:   e.Rel,
			Kind:   e.Kind.String(),
			Depth:  int(e.Depth),
			Parent: int(e.Parent),
		}
		if e.Err != nil {
			je.Err = e.Err.Error()
		}
		if e.Has&entry.NeedSize != 0 {
			v := e.Meta.Size
			je.Size = &v
		}
		if e.Has&entry.NeedMode != 0 {
			je.Mode = ModeString(e.Meta.Mode)
		}
		if e.Has&entry.NeedMtime != 0 {
			je.Mtime = e.Meta.ModTime.Format(time.RFC3339Nano)
		}
		if e.Has&entry.NeedOwner != 0 {
			uid, gid, nl := e.Meta.UID, e.Meta.GID, e.Meta.Nlink
			je.UID, je.GID, je.Nlink = &uid, &gid, &nl
		}
		if e.Has&entry.NeedLink != 0 {
			je.Target = e.Meta.LinkTo
		}
		if o.Git != nil {
			je.Git = o.Git.State(e).String()
		}
		if info, ok := o.Detect[e.Rel]; ok && !info.Empty() {
			je.Detected = &jsonDetected{
				Description: info.Description,
				MIME:        info.MIME,
				Language:    info.Language,
				Interpreter: info.Interpreter,
				Binary:      info.Binary,
				Source:      info.Source.String(),
			}
		}
		doc.Entries = append(doc.Entries, je)
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(doc)
}

// WriteJSONSections combines several target documents into the multi-path
// document: {"schema_version":1,"sections":[...]}. Section documents keep the
// exact single-path shape, so a consumer can treat each one independently.
func WriteJSONSections(w io.Writer, docs [][]byte) error {
	type sectionsDoc struct {
		SchemaVersion int               `json:"schema_version"`
		Sections      []json.RawMessage `json:"sections"`
	}
	out := sectionsDoc{SchemaVersion: JSONSchemaVersion, Sections: make([]json.RawMessage, 0, len(docs))}
	for _, doc := range docs {
		out.Sections = append(out.Sections, json.RawMessage(doc))
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}
