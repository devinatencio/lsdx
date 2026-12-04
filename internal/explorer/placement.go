package explorer

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
)

func (m *Model) nextImageID() uint32 {
	m.imageSeq++
	if m.imageSeq == 0 {
		m.imageSeq = 1
	}
	return m.imageSeq
}

// placePreviewCmd transmits and displays the current image at its pane
// rectangle. Kitty (and terminals implementing its graphics protocol) draws
// the raster underneath the text, so the view keeps those cells blank.
func (m *Model) placePreviewCmd() tea.Cmd {
	if (m.imageProto != ImagesKitty && m.imageProto != ImagesSixel) || m.preview.img == nil {
		return nil
	}
	rect, ok := m.imageRect()
	if !ok {
		return m.deletePlacementCmd()
	}
	if m.placement.active && m.placement.proto == m.imageProto &&
		m.placement.path == m.preview.path && m.placement.rect.equal(rect) {
		return nil
	}
	if m.imageProto == ImagesSixel {
		seq, err := sixelEncode(m.preview.img, rect)
		if err != nil {
			m.preview.note = "image display failed: " + err.Error()
			return nil
		}
		if m.placement.active {
			seq = sixelClear(m.placement.rect) + seq
		}
		m.placement = imagePlacement{active: true, path: m.preview.path, rect: rect, proto: ImagesSixel}
		return sixelPlaceCmd(m.previewToken, seq)
	}
	id := m.nextImageID()
	seq, err := kittyPlace(id, m.preview.img, rect.x, rect.y, rect.w, rect.h)
	if err != nil {
		m.preview.note = "image display failed: " + err.Error()
		return nil
	}
	if m.placement.active {
		seq = kittyDelete(m.placement.id) + seq
	}
	m.placement = imagePlacement{active: true, id: id, path: m.preview.path, rect: rect, proto: ImagesKitty}
	return tea.Raw(seq)
}

func (m *Model) deletePlacementCmd() tea.Cmd {
	if !m.placement.active {
		return nil
	}
	p := m.placement
	m.placement = imagePlacement{}
	if p.proto == ImagesSixel {
		return tea.Raw(sixelClear(p.rect))
	}
	return tea.Raw(kittyDelete(p.id))
}

// cleanupImages removes the last image after the program exits. Alt-screen
// teardown usually clears it, but deleting releases the terminal's image store.
func (m *Model) cleanupImages() {
	if m.placement.active {
		if m.placement.proto == ImagesSixel {
			fmt.Fprint(os.Stdout, sixelClear(m.placement.rect))
		} else {
			fmt.Fprint(os.Stdout, kittyDelete(m.placement.id))
		}
		m.placement = imagePlacement{}
	}
}

// imageRect mirrors the layout math in previewLines: metadata, separator, then
// a centered image in the remaining pane.
func (m *Model) imageRect() (imageRect, bool) {
	if (m.imageProto != ImagesKitty && m.imageProto != ImagesSixel) || m.preview.img == nil {
		return imageRect{}, false
	}
	n := m.current()
	if n == nil || n.path != m.preview.path {
		return imageRect{}, false
	}
	w, h := m.width, m.height
	if w < 96 || h < 12 {
		return imageRect{}, false
	}
	listW := w * 55 / 100
	previewW := w - listW - 3
	bodyH := h - 4
	meta := m.metaLines(n, previewW)
	avail := bodyH - len(meta) - 1
	if avail < 2 {
		return imageRect{}, false
	}
	fit := fitImage(m.preview.img, previewW, avail)
	return imageRect{
		x: listW + 3 + fit.left,
		y: 2 + len(meta) + 1 + fit.top,
		w: fit.cols,
		h: fit.rows,
	}, true
}

func batchCmds(cmds ...tea.Cmd) tea.Cmd {
	var live []tea.Cmd
	for _, c := range cmds {
		if c != nil {
			live = append(live, c)
		}
	}
	switch len(live) {
	case 0:
		return nil
	case 1:
		return live[0]
	default:
		return tea.Batch(live...)
	}
}
