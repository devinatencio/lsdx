// Package detect resolves what a file is, using the name first and content
// only when the name is not enough.
//
// The layering is a hard rule, not an optimisation detail:
//
//	L0 name (extension or well-known filename)  0 reads
//	L1 shebang (unknown, regular, readable)      <=128 bytes
//	L2 binary headers (ELF/Mach-O/PE/ar)         <=512 bytes
//	L3 MIME sniff                                <=512 bytes
//
// Nothing is ever opened unless the entry is a regular file and the name alone
// left the type unknown. FIFOs, sockets, devices and symlinks are never read:
// opening a FIFO would block, and following a link would break the scanner's
// symlink policy.
package detect

import (
	"bytes"
	"context"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gabriel-vasile/mimetype"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/filetype"
	"github.com/devinatencio/lsdx/internal/pool"
)

// Source records which layer produced the answer.
type Source uint8

const (
	SourceNone Source = iota
	SourceName
	SourceShebang
	SourceMagic
	SourceMIME
)

func (s Source) String() string {
	switch s {
	case SourceName:
		return "name"
	case SourceShebang:
		return "shebang"
	case SourceMagic:
		return "magic"
	case SourceMIME:
		return "mime"
	default:
		return "none"
	}
}

// Info is everything detection learned about one file.
type Info struct {
	Language    string
	MIME        string
	Description string
	Interpreter string
	Binary      bool
	Source      Source
}

// Empty reports whether detection produced nothing useful.
func (i Info) Empty() bool {
	return i.Description == "" && i.Language == "" && i.MIME == ""
}

// Options controls how much work detection may do.
type Options struct {
	Workers     int
	ReadContent bool // allow opening files whose name is unknown
	MaxBytes    int  // header budget per file, default 512
}

// fileHandle is the subset of *os.File used by the content layers. It exists
// so tests can count (or refuse) opens without touching the filesystem.
type fileHandle interface {
	io.ReaderAt
	io.ReadSeeker
	io.Closer
}

type openFunc func(rel string) (fileHandle, error)

// Decorate returns per-entry info keyed by entry.Rel. Unknown or unreadable
// files are simply absent from the map; detection never fails a listing.
func Decorate(ctx context.Context, snap *entry.Snapshot, opts Options) (map[string]Info, error) {
	var open openFunc
	if opts.ReadContent {
		root, err := os.OpenRoot(snap.Root)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		open = func(rel string) (fileHandle, error) {
			return root.Open(filepath.FromSlash(rel))
		}
	}
	return decorate(ctx, snap, opts, open)
}

func decorate(ctx context.Context, snap *entry.Snapshot, opts Options, open openFunc) (map[string]Info, error) {
	if opts.Workers <= 0 {
		opts.Workers = pool.DefaultWorkers(runtime.NumCPU())
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = 512
	}

	indices := make([]int, 0, len(snap.Entries))
	for i := range snap.Entries {
		// Git ghost rows reference paths that no longer exist.
		if snap.Entries[i].Kind == entry.KindFile && !snap.Entries[i].Deleted {
			indices = append(indices, i)
		}
	}
	infos := make([]Info, len(indices))
	if len(indices) == 0 {
		return map[string]Info{}, nil
	}

	err := pool.Run(ctx, opts.Workers, len(indices), func(_ context.Context, k int) error {
		e := &snap.Entries[indices[k]]
		info := fromName(e.Name)
		if info.Description == "" && e.Has&entry.NeedSize != 0 && e.Meta.Size == 0 {
			info.Description = "Empty file"
			info.Source = SourceName
		}
		if open != nil && info.Description == "" {
			readContent(open, e, &info, opts.MaxBytes)
		}
		infos[k] = info
		return nil
	})
	if err != nil {
		return nil, err
	}

	out := make(map[string]Info, len(infos))
	for k, info := range infos {
		if !info.Empty() {
			out[snap.Entries[indices[k]].Rel] = info
		}
	}
	return out, nil
}

func fromName(name string) Info {
	t, ok := filetype.Lookup(name)
	if !ok {
		return Info{}
	}
	return Info{
		Language:    t.Language,
		MIME:        t.MIME,
		Description: t.Desc,
		Source:      SourceName,
	}
}

// readContent applies L1-L3. Failures are silent: a file we cannot read is a
// file we describe only by name.
func readContent(open openFunc, e *entry.Entry, info *Info, max int) {
	f, err := open(e.Rel)
	if err != nil {
		return
	}
	defer f.Close()

	buf := make([]byte, max)
	n, _ := io.ReadFull(f, buf)
	if n <= 0 {
		return
	}
	buf = buf[:n]

	if bytes.HasPrefix(buf, []byte("#!")) {
		if interp, lang, ok := parseShebang(buf); ok {
			info.Interpreter = interp
			info.Language = lang
			info.Source = SourceShebang
			if lang != "" {
				info.Description = lang + " script"
			} else {
				info.Description = "Script"
			}
			return
		}
	}

	if desc, ok := describeBinary(f, buf); ok {
		info.Description = desc
		info.Binary = true
		info.Source = SourceMagic
		if mt := mimetype.Detect(buf); len(mt.String()) > 0 {
			info.MIME = mt.String()
		}
		return
	}

	// MIME sniff for text/data formats that have no magic number.
	mt := mimetype.Detect(buf)
	info.MIME = mt.String()
	info.Source = SourceMIME
	if typ, ok := filetype.LookupExt(mt.Extension()); ok && typ.Desc != "" {
		info.Description = typ.Desc
		info.Language = typ.Language
		return
	}
	if bytes.IndexByte(buf, 0) >= 0 || !mt.Is("text/plain") {
		info.Description = "Binary file"
		info.Binary = true
		return
	}
	info.Description = "Text file"
}

func describeBinary(f fileHandle, buf []byte) (string, bool) {
	// ELF
	if bytes.HasPrefix(buf, []byte{0x7f, 'E', 'L', 'F'}) {
		return describeELF(f), true
	}
	// Mach-O: thin and universal magics, both endiannesses.
	if len(buf) >= 4 {
		be := uint32(buf[0])<<24 | uint32(buf[1])<<16 | uint32(buf[2])<<8 | uint32(buf[3])
		switch be {
		case 0xfeedface, 0xfeedfacf, 0xcefaedfe, 0xcffaedfe, 0xcafebabe, 0xbebafeca:
			return describeMachO(f), true
		}
	}
	// PE
	if bytes.HasPrefix(buf, []byte("MZ")) {
		return describePE(f), true
	}
	if bytes.HasPrefix(buf, []byte("!<arch>\n")) {
		return "ar archive", true
	}
	return "", false
}

func describeELF(f fileHandle) string {
	ef, err := elf.NewFile(f)
	if err != nil {
		return "ELF binary"
	}
	class := "32-bit"
	if ef.Class == elf.ELFCLASS64 {
		class = "64-bit"
	}
	endian := "LSB"
	if ef.Data == elf.ELFDATA2MSB {
		endian = "MSB"
	}
	kind := "executable"
	switch ef.Type {
	case elf.ET_DYN:
		kind = "shared object" // PIE executables also land here
	case elf.ET_REL:
		kind = "object"
	case elf.ET_CORE:
		kind = "core dump"
	}
	s := fmt.Sprintf("ELF %s %s %s", class, endian, kind)
	if m := elfMachine(ef.Machine); m != "" {
		s += ", " + m
	}
	return s
}

func elfMachine(m elf.Machine) string {
	switch m {
	case elf.EM_X86_64:
		return "x86-64"
	case elf.EM_386:
		return "x86"
	case elf.EM_AARCH64:
		return "arm64"
	case elf.EM_ARM:
		return "arm"
	case elf.EM_RISCV:
		return "riscv"
	case elf.EM_PPC64:
		return "ppc64"
	case elf.EM_S390:
		return "s390x"
	case elf.EM_MIPS:
		return "mips"
	default:
		return ""
	}
}

func describeMachO(f fileHandle) string {
	mf, err := macho.NewFile(f)
	if err != nil {
		return "Mach-O binary"
	}
	kind := "binary"
	switch mf.Type {
	case macho.TypeExec:
		kind = "executable"
	case macho.TypeDylib:
		kind = "shared library"
	case macho.TypeBundle:
		kind = "bundle"
	case macho.TypeObj:
		kind = "object"
	}
	s := "Mach-O " + kind
	switch mf.Cpu {
	case macho.CpuAmd64:
		s += ", x86-64"
	case macho.CpuArm64:
		s += ", arm64"
	}
	return s
}

func describePE(f fileHandle) string {
	pf, err := pe.NewFile(f)
	if err != nil {
		return "PE binary"
	}
	kind := "executable"
	if pf.Characteristics&pe.IMAGE_FILE_DLL != 0 {
		kind = "DLL"
	}
	s := "PE " + kind
	switch pf.Machine {
	case pe.IMAGE_FILE_MACHINE_AMD64:
		s += ", x86-64"
	case pe.IMAGE_FILE_MACHINE_ARM64:
		s += ", arm64"
	case pe.IMAGE_FILE_MACHINE_I386:
		s += ", x86"
	}
	return s
}

// parseShebang extracts the interpreter and the language it implies.
func parseShebang(buf []byte) (interp, lang string, ok bool) {
	line := buf
	if i := bytes.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	line = bytes.TrimSpace(bytes.TrimPrefix(line, []byte("#!")))
	if len(line) == 0 {
		return "", "", false
	}
	fields := strings.Fields(string(line))
	if len(fields) == 0 {
		return "", "", false
	}
	cmd := filepath.Base(fields[0])
	if cmd == "env" {
		for _, f := range fields[1:] {
			if strings.HasPrefix(f, "-") {
				continue
			}
			cmd = filepath.Base(f)
			break
		}
	}
	return cmd, interpLanguage(cmd), true
}

func interpLanguage(cmd string) string {
	switch cmd {
	case "python", "python3", "pypy", "pypy3":
		return "Python"
	case "node", "nodejs", "deno", "bun":
		return "JavaScript"
	case "sh", "bash", "zsh", "dash", "ksh", "fish":
		return "Shell"
	case "ruby":
		return "Ruby"
	case "perl":
		return "Perl"
	case "php":
		return "PHP"
	case "lua", "luajit":
		return "Lua"
	case "pwsh", "powershell":
		return "PowerShell"
	case "Rscript":
		return "R"
	case "awk", "gawk", "mawk":
		return "Awk"
	case "tclsh", "wish":
		return "Tcl"
	default:
		return ""
	}
}
