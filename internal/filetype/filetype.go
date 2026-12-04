// Package filetype is the single source of truth for "what is this file",
// based on its name alone.
//
// It is pure data and pure functions: no file is opened, no lock is taken, and
// nothing here can fail. Icons and the optional content detector both build on
// it, so the extension list exists exactly once.
package filetype

import "strings"

// Category is the coarse presentation bucket.
type Category uint8

const (
	Other Category = iota
	Code
	Text
	Config
	Image
	Archive
	Audio
	Video
	PDF
	Doc
	Sheet
	Slides
	Lock
	Binary
	Font
)

// Type is everything LSDX knows from the name alone.
type Type struct {
	Category Category
	Language string // programming language, if any
	MIME     string // canonical guess
	Desc     string // short human description
}

var (
	byExt  = map[string]Type{}
	byName = map[string]Type{}
)

func add(t Type, exts ...string) {
	for _, e := range exts {
		byExt[e] = t
	}
}

func addNames(t Type, names ...string) {
	for _, n := range names {
		byName[n] = t
	}
}

func lang(cat Category, language, mime, desc string, exts ...string) {
	add(Type{Category: cat, Language: language, MIME: mime, Desc: desc}, exts...)
}

func init() {
	// Languages. Descriptions read naturally in a "smart" column.
	lang(Code, "Go", "text/x-go", "Go source", "go")
	lang(Code, "Rust", "text/x-rust", "Rust source", "rs")
	lang(Code, "Python", "text/x-python", "Python source", "py", "pyi", "pyw")
	lang(Code, "JavaScript", "text/javascript", "JavaScript source", "js", "mjs", "cjs", "jsx")
	lang(Code, "TypeScript", "text/typescript", "TypeScript source", "ts", "tsx", "mts", "cts")
	lang(Code, "C", "text/x-c", "C source", "c")
	lang(Code, "C header", "text/x-c", "C header", "h")
	lang(Code, "C++", "text/x-c++", "C++ source", "cc", "cpp", "cxx", "c++")
	lang(Code, "C++ header", "text/x-c++", "C++ header", "hpp", "hh", "hxx", "h++")
	lang(Code, "Objective-C", "text/x-objc", "Objective-C source", "m")
	lang(Code, "Objective-C++", "text/x-objc++", "Objective-C++ source", "mm")
	lang(Code, "C#", "text/x-csharp", "C# source", "cs")
	lang(Code, "Java", "text/x-java", "Java source", "java")
	lang(Code, "Kotlin", "text/x-kotlin", "Kotlin source", "kt", "kts")
	lang(Code, "Scala", "text/x-scala", "Scala source", "scala", "sc")
	lang(Code, "Ruby", "text/x-ruby", "Ruby source", "rb", "rake", "gemspec")
	lang(Code, "PHP", "text/x-php", "PHP source", "php", "phtml")
	lang(Code, "Swift", "text/x-swift", "Swift source", "swift")
	lang(Code, "Shell", "text/x-shellscript", "Shell script", "sh", "bash", "zsh", "ksh")
	lang(Code, "Fish", "text/x-fish", "Fish script", "fish")
	lang(Code, "PowerShell", "text/x-powershell", "PowerShell script", "ps1", "psm1")
	lang(Code, "Lua", "text/x-lua", "Lua source", "lua")
	lang(Code, "Perl", "text/x-perl", "Perl source", "pl", "pm", "t")
	lang(Code, "R", "text/x-r", "R source", "r", "rmd")
	lang(Code, "SQL", "application/sql", "SQL script", "sql")
	lang(Code, "HTML", "text/html", "HTML document", "html", "htm", "xhtml")
	lang(Code, "CSS", "text/css", "CSS stylesheet", "css")
	lang(Code, "Sass", "text/x-sass", "Sass stylesheet", "sass", "scss")
	lang(Code, "Less", "text/x-less", "Less stylesheet", "less")
	lang(Code, "Vue", "text/x-vue", "Vue component", "vue")
	lang(Code, "Svelte", "text/x-svelte", "Svelte component", "svelte")
	lang(Code, "Elixir", "text/x-elixir", "Elixir source", "ex", "exs")
	lang(Code, "Erlang", "text/x-erlang", "Erlang source", "erl", "hrl")
	lang(Code, "Haskell", "text/x-haskell", "Haskell source", "hs", "lhs")
	lang(Code, "OCaml", "text/x-ocaml", "OCaml source", "ml", "mli")
	lang(Code, "Clojure", "text/x-clojure", "Clojure source", "clj", "cljs", "cljc")
	lang(Code, "Elm", "text/x-elm", "Elm source", "elm")
	lang(Code, "Dart", "text/x-dart", "Dart source", "dart")
	lang(Code, "Zig", "text/x-zig", "Zig source", "zig")
	lang(Code, "Nim", "text/x-nim", "Nim source", "nim")
	lang(Code, "Julia", "text/x-julia", "Julia source", "jl")
	lang(Code, "Groovy", "text/x-groovy", "Groovy source", "groovy", "gradle")
	lang(Code, "Terraform", "text/x-hcl", "Terraform config", "tf", "tfvars")
	lang(Code, "Nix", "text/x-nix", "Nix expression", "nix")
	lang(Code, "Solidity", "text/x-solidity", "Solidity source", "sol")
	lang(Code, "Assembly", "text/x-asm", "Assembly source", "asm", "s")
	lang(Code, "CMake", "text/x-cmake", "CMake build file", "cmake")
	lang(Code, "Make", "text/x-makefile", "Makefile", "mk", "mak")
	lang(Code, "GraphQL", "application/graphql", "GraphQL schema", "graphql", "gql")
	lang(Code, "Protocol Buffers", "text/x-protobuf", "Protobuf schema", "proto")
	lang(Code, "WebAssembly", "application/wasm", "WebAssembly module", "wasm", "wat")

	// Data and config. These are text, but "config" is the useful distinction.
	lang(Config, "", "application/json", "JSON data", "json")
	lang(Config, "", "application/yaml", "YAML config", "yaml", "yml")
	lang(Config, "", "application/toml", "TOML config", "toml")
	lang(Config, "", "text/x-ini", "INI config", "ini", "cfg", "conf", "properties")
	lang(Config, "", "application/xml", "XML document", "xml", "xsd", "xsl", "plist")
	lang(Config, "", "text/x-env", "Environment file", "env")
	lang(Config, "", "text/plain", "Config file", "config", "editorconfig")
	lang(Config, "", "text/plain", "Lock file", "lock")
	lang(Config, "", "text/plain", "Git ignore rules", "gitignore", "dockerignore")
	lang(Config, "", "application/json", "JSON5 data", "json5")
	lang(Config, "", "application/x-ndjson", "JSON Lines data", "jsonl", "ndjson")
	lang(Config, "", "text/csv", "CSV data", "csv")
	lang(Config, "", "text/tab-separated-values", "TSV data", "tsv")

	// Documents and text.
	lang(Text, "", "text/markdown", "Markdown document", "md", "markdown", "mdx")
	lang(Text, "", "text/plain", "Plain text", "txt", "text", "log", "nfo")
	lang(Text, "", "text/x-rst", "reStructuredText", "rst")
	lang(Text, "", "text/org", "Org document", "org")
	lang(Text, "", "text/asciidoc", "AsciiDoc document", "adoc", "asciidoc")
	lang(Text, "", "text/x-tex", "LaTeX document", "tex", "sty", "cls")
	lang(Text, "", "text/x-diff", "Diff", "diff", "patch")
	lang(Text, "", "text/x-man", "Man page", "1", "2", "3", "4", "5", "6", "7", "8")

	// Images.
	lang(Image, "", "image/png", "PNG image", "png")
	lang(Image, "", "image/jpeg", "JPEG image", "jpg", "jpeg", "jpe")
	lang(Image, "", "image/gif", "GIF image", "gif")
	lang(Image, "", "image/webp", "WebP image", "webp")
	lang(Image, "", "image/avif", "AVIF image", "avif")
	lang(Image, "", "image/bmp", "BMP image", "bmp")
	lang(Image, "", "image/tiff", "TIFF image", "tif", "tiff")
	lang(Image, "", "image/svg+xml", "SVG image", "svg")
	lang(Image, "", "image/heic", "HEIC image", "heic", "heif")
	lang(Image, "", "image/x-icon", "Icon", "ico", "icns")
	lang(Image, "", "image/vnd.adobe.photoshop", "Photoshop document", "psd")
	lang(Image, "", "image/x-xcf", "GIMP image", "xcf")
	lang(Image, "", "image/x-camera-raw", "Camera RAW image", "raw", "dng", "cr2", "nef")

	// Archives and packages.
	lang(Archive, "", "application/zip", "ZIP archive", "zip")
	lang(Archive, "", "application/gzip", "gzip archive", "gz", "tgz")
	lang(Archive, "", "application/x-tar", "Tar archive", "tar")
	lang(Archive, "", "application/x-bzip2", "bzip2 archive", "bz2", "tbz", "tbz2")
	lang(Archive, "", "application/x-xz", "XZ archive", "xz", "txz")
	lang(Archive, "", "application/zstd", "Zstandard archive", "zst", "tzst")
	lang(Archive, "", "application/x-7z-compressed", "7-Zip archive", "7z")
	lang(Archive, "", "application/vnd.rar", "RAR archive", "rar")
	lang(Archive, "", "application/x-lz4", "LZ4 archive", "lz4")
	lang(Archive, "", "application/x-lzip", "lzip archive", "lz")
	lang(Archive, "", "application/x-archive", "ar archive", "a", "lib")
	lang(Archive, "", "application/vnd.debian.binary-package", "Debian package", "deb")
	lang(Archive, "", "application/x-rpm", "RPM package", "rpm")
	lang(Archive, "", "application/vnd.android.package-archive", "Android package", "apk")
	lang(Archive, "", "application/x-apple-diskimage", "Disk image", "dmg")
	lang(Archive, "", "application/x-iso9660-image", "ISO image", "iso")
	lang(Archive, "", "application/java-archive", "Java archive", "jar", "war", "ear")
	lang(Archive, "", "application/zip", "Python wheel", "whl")
	lang(Archive, "", "application/gzip", "Go module zip", "crate", "gem", "nupkg")

	// Audio / video.
	lang(Audio, "", "audio/mpeg", "MP3 audio", "mp3")
	lang(Audio, "", "audio/flac", "FLAC audio", "flac")
	lang(Audio, "", "audio/wav", "WAV audio", "wav")
	lang(Audio, "", "audio/ogg", "Ogg audio", "ogg", "oga")
	lang(Audio, "", "audio/opus", "Opus audio", "opus")
	lang(Audio, "", "audio/aac", "AAC audio", "aac")
	lang(Audio, "", "audio/mp4", "M4A audio", "m4a")
	lang(Audio, "", "audio/midi", "MIDI file", "mid", "midi")
	lang(Video, "", "video/mp4", "MP4 video", "mp4", "m4v")
	lang(Video, "", "video/x-matroska", "Matroska video", "mkv")
	lang(Video, "", "video/webm", "WebM video", "webm")
	lang(Video, "", "video/x-msvideo", "AVI video", "avi")
	lang(Video, "", "video/quicktime", "QuickTime video", "mov")
	lang(Video, "", "video/mpeg", "MPEG video", "mpg", "mpeg", "ts", "m2ts")
	lang(Video, "", "video/ogg", "Ogg video", "ogv")

	lang(PDF, "", "application/pdf", "PDF document", "pdf")
	lang(Doc, "", "application/msword", "Word document", "doc")
	lang(Doc, "", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "Word document", "docx")
	lang(Doc, "", "application/vnd.oasis.opendocument.text", "OpenDocument text", "odt")
	lang(Doc, "", "application/rtf", "Rich text", "rtf")
	lang(Doc, "", "application/epub+zip", "EPUB book", "epub")
	lang(Sheet, "", "application/vnd.ms-excel", "Excel spreadsheet", "xls")
	lang(Sheet, "", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "Excel spreadsheet", "xlsx", "xlsm")
	lang(Sheet, "", "application/vnd.oasis.opendocument.spreadsheet", "OpenDocument sheet", "ods")
	lang(Slides, "", "application/vnd.ms-powerpoint", "PowerPoint deck", "ppt")
	lang(Slides, "", "application/vnd.openxmlformats-officedocument.presentationml.presentation", "PowerPoint deck", "pptx")
	lang(Slides, "", "application/vnd.oasis.opendocument.presentation", "OpenDocument slides", "odp")

	// Keys and certificates.
	lang(Lock, "", "application/x-pem-file", "PEM key or certificate", "pem")
	lang(Lock, "", "application/x-pkcs12", "PKCS#12 bundle", "p12", "pfx")
	lang(Lock, "", "application/x-ssh-key", "SSH private key", "key")
	lang(Lock, "", "application/pgp-encrypted", "PGP data", "gpg", "asc", "sig")

	// Compiled artifacts.
	lang(Binary, "", "application/x-object", "Object file", "o", "obj")
	lang(Binary, "", "application/x-sharedlib", "Shared library", "so", "dylib")
	lang(Binary, "", "application/x-msdownload", "Windows executable", "exe", "dll")
	lang(Binary, "", "application/octet-stream", "Binary file", "bin")
	lang(Binary, "", "application/x-executable", "Executable", "out")

	// Fonts.
	lang(Font, "", "font/ttf", "TrueType font", "ttf")
	lang(Font, "", "font/otf", "OpenType font", "otf")
	lang(Font, "", "font/woff", "WOFF font", "woff")
	lang(Font, "", "font/woff2", "WOFF2 font", "woff2")

	// Names that carry meaning without an extension.
	addNames(Type{Category: Code, Language: "Make", MIME: "text/x-makefile", Desc: "Makefile"}, "makefile", "gnumakefile")
	addNames(Type{Category: Code, Language: "Docker", MIME: "text/x-dockerfile", Desc: "Dockerfile"}, "dockerfile")
	addNames(Type{Category: Code, Language: "Docker", MIME: "text/x-dockerfile", Desc: "Docker Compose file"}, "docker-compose.yml", "compose.yaml", "compose.yml")
	addNames(Type{Category: Code, Language: "CMake", MIME: "text/x-cmake", Desc: "CMake build file"}, "cmakelists.txt")
	addNames(Type{Category: Code, Language: "Ruby", MIME: "text/x-ruby", Desc: "Ruby script"}, "rakefile", "gemfile", "guardfile")
	addNames(Type{Category: Code, Language: "Rust", MIME: "text/x-rust", Desc: "Rust build file"}, "cargo.toml")
	addNames(Type{Category: Config, Language: "Go", MIME: "text/x-go-module", Desc: "Go module file"}, "go.mod")
	addNames(Type{Category: Config, Language: "Go", MIME: "text/plain", Desc: "Go checksum file"}, "go.sum", "go.work", "go.work.sum")
	addNames(Type{Category: Config, Language: "Nix", MIME: "text/x-nix", Desc: "Nix flake"}, "flake.nix", "flake.lock")
	addNames(Type{Category: Config, Language: "Shell", MIME: "text/x-shellscript", Desc: "Shell config"}, ".bashrc", ".zshrc", ".profile", ".bash_profile", ".zprofile", ".zshenv")
	addNames(Type{Category: Config, MIME: "text/plain", Desc: "Git config"}, ".gitconfig", ".gitattributes", ".gitmodules")
	addNames(Type{Category: Config, MIME: "text/x-env", Desc: "Environment file"}, ".env", ".env.local", ".env.example")
	addNames(Type{Category: Config, MIME: "text/plain", Desc: "Editor config"}, ".editorconfig")
	addNames(Type{Category: Config, MIME: "text/plain", Desc: "Ignore rules"}, ".gitignore", ".dockerignore", ".npmignore", ".rgignore")
	addNames(Type{Category: Config, MIME: "text/plain", Desc: "Package manager config"}, ".npmrc", ".yarnrc")
	addNames(Type{Category: Text, MIME: "text/plain", Desc: "License"}, "license", "licence", "copying", "notice", "authors", "contributors")
	addNames(Type{Category: Text, MIME: "text/markdown", Desc: "README"}, "readme")
	addNames(Type{Category: Text, MIME: "text/plain", Desc: "Changelog"}, "changelog", "changes", "history")
	addNames(Type{Category: Config, MIME: "text/plain", Desc: "Lock file"}, "package-lock.json", "yarn.lock", "pnpm-lock.yaml", "cargo.lock", "poetry.lock", "gemfile.lock", "composer.lock")
}

// Lookup resolves by full name, handling both extensions and well-known
// extensionless filenames. Case insensitive.
func Lookup(name string) (Type, bool) {
	lower := strings.ToLower(name)
	if t, ok := byName[lower]; ok {
		return t, true
	}
	if i := strings.LastIndexByte(lower, '.'); i > 0 && i < len(lower)-1 {
		if t, ok := byExt[lower[i+1:]]; ok {
			return t, true
		}
	}
	return Type{}, false
}

// LookupExt resolves a bare extension, without the dot.
func LookupExt(ext string) (Type, bool) {
	t, ok := byExt[strings.ToLower(strings.TrimPrefix(ext, "."))]
	return t, ok
}

// CategoryOf is the name-only category, used by the icon table.
func CategoryOf(name string) Category {
	t, ok := Lookup(name)
	if !ok {
		return Other
	}
	return t.Category
}
