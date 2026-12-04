package detect

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

func write(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func snapshot(t *testing.T, dir string, entries ...entry.Entry) *entry.Snapshot {
	t.Helper()
	for i := range entries {
		if entries[i].Rel == "" {
			entries[i].Rel = entries[i].Name
		}
		if entries[i].Kind == 0 {
			entries[i].Kind = entry.KindFile
		}
	}
	return &entry.Snapshot{Root: dir, Entries: entries}
}

// openerFor counts and performs real opens under dir.
func openerFor(t *testing.T, dir string, count *atomic.Int64) openFunc {
	t.Helper()
	return func(rel string) (fileHandle, error) {
		count.Add(1)
		return os.Open(filepath.Join(dir, filepath.FromSlash(rel)))
	}
}

func TestKnownExtensionNeverOpens(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "main.go", []byte("package main\n"))
	var opens atomic.Int64
	snap := snapshot(t, dir, entry.Entry{Name: "main.go", Has: entry.NeedSize, Meta: entry.Meta{Size: 13}})
	infos, err := decorate(context.Background(), snap, Options{ReadContent: true}, openerFor(t, dir, &opens))
	if err != nil {
		t.Fatal(err)
	}
	info := infos["main.go"]
	if info.Language != "Go" || info.Description != "Go source" || info.Source != SourceName {
		t.Fatalf("info=%+v", info)
	}
	if n := opens.Load(); n != 0 {
		t.Fatalf("known extension caused %d opens", n)
	}
}

func TestEmptyFileNeedsNoOpen(t *testing.T) {
	dir := t.TempDir()
	var opens atomic.Int64
	snap := snapshot(t, dir, entry.Entry{Name: "empty", Has: entry.NeedSize, Meta: entry.Meta{Size: 0}})
	infos, err := decorate(context.Background(), snap, Options{ReadContent: true}, openerFor(t, dir, &opens))
	if err != nil {
		t.Fatal(err)
	}
	if infos["empty"].Description != "Empty file" {
		t.Fatalf("info=%+v", infos["empty"])
	}
	if opens.Load() != 0 {
		t.Fatal("empty file was opened")
	}
}

func TestShebang(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "tool", []byte("#!/usr/bin/env python3 -u\nprint('hi')\n"))
	var opens atomic.Int64
	snap := snapshot(t, dir, entry.Entry{Name: "tool", Has: entry.NeedSize, Meta: entry.Meta{Size: 32}})
	infos, err := decorate(context.Background(), snap, Options{ReadContent: true}, openerFor(t, dir, &opens))
	if err != nil {
		t.Fatal(err)
	}
	info := infos["tool"]
	if info.Source != SourceShebang || info.Language != "Python" || info.Interpreter != "python3" {
		t.Fatalf("info=%+v", info)
	}
	if info.Description != "Python script" {
		t.Fatalf("description=%q", info.Description)
	}
}

func TestMIMEDetection(t *testing.T) {
	dir := t.TempDir()
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 13, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0}
	write(t, dir, "picture", png)
	write(t, dir, "notes", []byte("just some text\n"))
	var opens atomic.Int64
	snap := snapshot(t, dir,
		entry.Entry{Name: "picture", Has: entry.NeedSize, Meta: entry.Meta{Size: int64(len(png))}},
		entry.Entry{Name: "notes", Has: entry.NeedSize, Meta: entry.Meta{Size: 15}},
	)
	infos, err := decorate(context.Background(), snap, Options{ReadContent: true}, openerFor(t, dir, &opens))
	if err != nil {
		t.Fatal(err)
	}
	if got := infos["picture"]; got.MIME != "image/png" || got.Description != "PNG image" {
		t.Fatalf("png info=%+v", got)
	}
	if got := infos["notes"]; got.Description != "Plain text" || !strings.HasPrefix(got.MIME, "text/plain") {
		t.Fatalf("text info=%+v", got)
	}
}

func TestBinaryDescription(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skip("no test executable path")
	}
	dir := filepath.Dir(exe)
	name := filepath.Base(exe)
	var opens atomic.Int64
	snap := snapshot(t, dir, entry.Entry{Name: name, Has: entry.NeedSize, Meta: entry.Meta{Size: 1}})
	infos, err := decorate(context.Background(), snap, Options{ReadContent: true}, openerFor(t, dir, &opens))
	if err != nil {
		t.Fatal(err)
	}
	info := infos[name]
	if !info.Binary || info.Source != SourceMagic {
		t.Fatalf("binary info=%+v", info)
	}
	switch runtime.GOOS {
	case "darwin":
		if !strings.Contains(info.Description, "Mach-O") {
			t.Fatalf("description=%q", info.Description)
		}
	case "linux":
		if !strings.Contains(info.Description, "ELF") {
			t.Fatalf("description=%q", info.Description)
		}
	}
}

func TestSpecialFilesAreNeverOpened(t *testing.T) {
	dir := t.TempDir()
	var opens atomic.Int64
	snap := snapshot(t, dir,
		entry.Entry{Name: "pipe", Kind: entry.KindFIFO},
		entry.Entry{Name: "sock", Kind: entry.KindSocket},
		entry.Entry{Name: "link", Kind: entry.KindSymlink},
		entry.Entry{Name: "dir", Kind: entry.KindDir},
	)
	infos, err := decorate(context.Background(), snap, Options{ReadContent: true}, openerFor(t, dir, &opens))
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 0 {
		t.Fatalf("special files produced info: %+v", infos)
	}
	if n := opens.Load(); n != 0 {
		t.Fatalf("special files were opened %d times", n)
	}
}

func TestCancellation(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a", []byte("x"))
	snap := snapshot(t, dir, entry.Entry{Name: "a"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := decorate(ctx, snap, Options{}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestParseShebang(t *testing.T) {
	for _, tc := range []struct {
		in     string
		interp string
		lang   string
		ok     bool
	}{
		{"#!/bin/bash\n", "bash", "Shell", true},
		{"#!/usr/bin/env python3 -u\n", "python3", "Python", true},
		{"#!/usr/bin/env -S node --enable-source-maps\n", "node", "JavaScript", true},
		{"#!/usr/bin/perl -w\n", "perl", "Perl", true},
		{"#! /bin/zsh\n", "zsh", "Shell", true},
		{"#!/usr/local/bin/myinterp\n", "myinterp", "", true},
		{"#!\n", "", "", false},
	} {
		interp, lang, ok := parseShebang([]byte(tc.in))
		if ok != tc.ok || interp != tc.interp || lang != tc.lang {
			t.Errorf("parseShebang(%q)=(%q,%q,%v) want (%q,%q,%v)", tc.in, interp, lang, ok, tc.interp, tc.lang, tc.ok)
		}
	}
}

func TestUnreadableIsSilent(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "secret", []byte("hello"))
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	if os.Geteuid() == 0 {
		t.Skip("root can read anything")
	}
	var opens atomic.Int64
	snap := snapshot(t, dir, entry.Entry{Name: "secret", Has: entry.NeedSize, Meta: entry.Meta{Size: 5}})
	infos, err := decorate(context.Background(), snap, Options{ReadContent: true}, openerFor(t, dir, &opens))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := infos["secret"]; ok {
		t.Fatalf("unreadable file should produce no info: %+v", infos)
	}
	if opens.Load() == 0 {
		t.Fatal("expected one attempted open")
	}
}
