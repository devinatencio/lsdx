// Package explorer is LSDX's full-screen terminal file explorer.
//
// The model is deliberately independent of the render loop: keys arrive as a
// small abstract `key` value, directories load through tea.Cmd commands, and
// every filesystem result carries a generation token so stale loads are
// discarded. Tests drive the model directly without a terminal.
//
// Rendering uses the same theme roles and text measurement as the rest of
// LSDX. Bubble Tea owns input, alt-screen and redraw; no second styling system
// is involved.
package explorer

import (
	"context"
	"image"
	"io"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/ignore"
	"github.com/devinatencio/lsdx/internal/theme"
)

// Options configures an explorer session.
type Options struct {
	Root         string
	All          bool
	Sort         entry.SortKey
	Style        *theme.Style
	Home         string
	Workers      int
	MaxEntries   int
	PreviewBytes int
	Images       ImagesMode
	PDFPreview   PDFPreviewMode
	Ignore       []string
	GitIgnore    bool
	Choose       bool
	Output       io.Writer // choose mode draws here; nil means os.Stderr
}

// node is one loaded entry in the lazily expanded tree.
type node struct {
	e        entry.Entry
	path     string
	parent   *node
	children []*node
	depth    int
	last     bool
	expanded bool
	loaded   bool
	loading  bool
	token    int
}

// previewState is the current right-hand pane content.
type previewState struct {
	path      string
	lines     []string
	binary    bool
	truncated bool
	loading   bool
	err       error
	offset    int
	token     int
	requested bool

	img      image.Image
	note     string
	imgCache []string
	cacheW   int
	cacheH   int
}

// Model implements tea.Model.
type Model struct {
	opts  Options
	ctx   context.Context
	style *theme.Style

	baseRules *ignore.Rules

	root  *node
	nodes map[string]*node

	cursor int
	offset int
	sort   entry.SortKey

	filter     string
	filterMode bool
	help       bool

	// Finder state. search is the query, searchMode owns the keyboard, and
	// searchIndex is the one-shot walk of the explorer root. searchNodes is the
	// flattened result list exposed through visible().
	search        string
	searchMode    bool
	searchNodes   []*node
	searchIndex   []searchEntry
	searchGen     int
	searchLoading bool
	searchErr     error
	kindFilter    kindMode

	// chosen is written only in --choose mode; the CLI prints it after the
	// program restores the screen.
	chosen []string

	selected map[string]struct{}

	width  int
	height int
	now    time.Time

	preview      previewState
	previewToken int
	pdfCancel    context.CancelFunc
	pdfPath      string
	pdfPage      int
	images       map[string]image.Image
	imageOrder   []string
	imageProto   ImagesMode
	placement    imagePlacement
	imageSeq     uint32

	treeGen      int
	loadingCount int
	warnings     int
	statusMsg    string
}

// New builds a model with the root directory collapsed into a single node.
// Init loads its children.
func New(o Options) *Model {
	abs, err := filepath.Abs(o.Root)
	if err != nil || abs == "" {
		abs = o.Root
	}
	if o.PreviewBytes <= 0 {
		o.PreviewBytes = 32 << 10
	}
	baseRules, _ := ignore.Root(o.Ignore) // validated by the CLI already
	m := &Model{
		opts:      o,
		ctx:       context.Background(),
		style:     o.Style,
		baseRules: baseRules,
		sort:      o.Sort,
		selected:  map[string]struct{}{},
		nodes:     map[string]*node{},
		images:    map[string]image.Image{},
		width:     80,
		height:    24,
		now:       time.Now(),
	}
	if m.style == nil {
		m.style = &theme.Style{}
	}
	m.imageProto = resolveImages(o.Images, os.Getenv)
	m.root = &node{
		e:        entry.Entry{Name: filepath.Base(abs), Kind: entry.KindDir},
		path:     abs,
		depth:    -1,
		expanded: true,
	}
	m.nodes[abs] = m.root
	return m
}

// Run starts the Bubble Tea program and blocks until it exits.
func (m *Model) Run(ctx context.Context) error {
	m.ctx = ctx
	opts := []tea.ProgramOption{tea.WithContext(ctx)}
	if m.opts.Choose {
		out := m.opts.Output
		if out == nil {
			out = os.Stderr
		}
		// Keep stdout clean for the chosen paths: the UI goes elsewhere, which
		// is still the terminal when stdout is captured by $(...).
		opts = append(opts, tea.WithOutput(out))
	}
	p := tea.NewProgram(m, opts...)
	_, err := p.Run()
	m.cleanupImages()
	return err
}

// Chosen returns the accepted paths (nil when the user cancelled).
func (m *Model) Chosen() []string { return m.chosen }

// Init loads the starting directory.
func (m *Model) Init() tea.Cmd {
	return m.reload(m.root.path)
}

// View renders the current screen in the alternate buffer.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "lsdx"
	return v
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return m, m.resize(msg.Width, msg.Height)
	case tea.KeyPressMsg:
		return m, m.handleKey(keyFromTea(msg))
	case dirLoadedMsg:
		return m, m.onDirLoaded(msg)
	case searchLoadedMsg:
		return m, m.onSearchLoaded(msg)
	case previewLoadedMsg:
		return m, m.onPreviewLoaded(msg)
	case imageLoadedMsg:
		return m, m.onImageLoaded(msg)
	case pdfAutoMsg:
		if msg.token != m.previewToken || m.opts.PDFPreview != PDFAuto {
			return m, nil
		}
		n := m.current()
		if n == nil || n.path != msg.path {
			return m, nil
		}
		return m, m.startPDFPreview(n)
	case sixelPlaceMsg:
		if msg.token != m.previewToken {
			return m, nil
		}
		return m, tea.Raw(msg.seq)
	case execDoneMsg:
		if msg.err != nil {
			m.statusMsg = "external command: " + msg.err.Error()
		}
		return m, nil
	}
	return m, nil
}

// key is the terminal-independent key representation used by tests.
type key struct {
	name string
	text string
}

func keyFromTea(msg tea.KeyPressMsg) key {
	return key{name: msg.String(), text: msg.Key().Text}
}

func (m *Model) resize(w, h int) tea.Cmd {
	if w < 20 {
		w = 20
	}
	if h < 8 {
		h = 8
	}
	m.width, m.height = w, h
	m.clampCursor()
	m.ensureVisible()
	return m.placePreviewCmd()
}
