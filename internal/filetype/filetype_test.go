package filetype

import "testing"

func TestLookup(t *testing.T) {
	for _, tc := range []struct {
		name     string
		category Category
		language string
		mime     string
	}{
		{"main.go", Code, "Go", "text/x-go"},
		{"lib.RS", Code, "Rust", "text/x-rust"},
		{"script.py", Code, "Python", "text/x-python"},
		{"index.tsx", Code, "TypeScript", "text/typescript"},
		{"styles.scss", Code, "Sass", "text/x-sass"},
		{"photo.png", Image, "", "image/png"},
		{"archive.tar.gz", Archive, "", "application/gzip"},
		{"notes.md", Text, "", "text/markdown"},
		{"config.yaml", Config, "", "application/yaml"},
		{"paper.pdf", PDF, "", "application/pdf"},
		{"sheet.xlsx", Sheet, "", ""},
		{"font.woff2", Font, "", "font/woff2"},
		{"key.pem", Lock, "", "application/x-pem-file"},
		{"main.o", Binary, "", "application/x-object"},
		{"Makefile", Code, "Make", "text/x-makefile"},
		{"Dockerfile", Code, "Docker", "text/x-dockerfile"},
		{"CMakeLists.txt", Code, "CMake", "text/x-cmake"},
		{".gitignore", Config, "", "text/plain"},
		{"LICENSE", Text, "", "text/plain"},
		{"go.mod", Config, "Go", "text/x-go-module"},
		{"README", Text, "", "text/markdown"},
	} {
		got, ok := Lookup(tc.name)
		if !ok {
			t.Errorf("Lookup(%q) not found", tc.name)
			continue
		}
		if got.Category != tc.category {
			t.Errorf("%q category=%v want %v", tc.name, got.Category, tc.category)
		}
		if got.Language != tc.language {
			t.Errorf("%q language=%q want %q", tc.name, got.Language, tc.language)
		}
		if tc.mime != "" && got.MIME != tc.mime {
			t.Errorf("%q mime=%q want %q", tc.name, got.MIME, tc.mime)
		}
		if got.Desc == "" {
			t.Errorf("%q has an empty description", tc.name)
		}
	}
}

func TestUnknown(t *testing.T) {
	if _, ok := Lookup("mystery.zzz"); ok {
		t.Fatal("unknown extension should not resolve")
	}
	if _, ok := Lookup("noextension"); ok {
		t.Fatal("unknown name should not resolve")
	}
	if CategoryOf("mystery.zzz") != Other {
		t.Fatal("unknown category should be Other")
	}
}

func TestLookupExt(t *testing.T) {
	if got, ok := LookupExt(".GO"); !ok || got.Language != "Go" {
		t.Fatalf("LookupExt(.GO) = %+v, %v", got, ok)
	}
	if _, ok := LookupExt("nope"); ok {
		t.Fatal("unknown ext resolved")
	}
}

func TestTableInvariants(t *testing.T) {
	for ext, typ := range byExt {
		if typ.Category == Other {
			t.Errorf("%q has no category", ext)
		}
		if typ.Desc == "" {
			t.Errorf("%q has no description", ext)
		}
		if typ.MIME == "" {
			t.Errorf("%q has no MIME type", ext)
		}
	}
	for name, typ := range byName {
		if typ.Desc == "" {
			t.Errorf("name %q has no description", name)
		}
	}
	if len(byExt) < 150 {
		t.Fatalf("extension table shrank to %d entries", len(byExt))
	}
}
