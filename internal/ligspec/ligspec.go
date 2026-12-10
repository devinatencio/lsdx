// Package ligspec generates lig/fig autocomplete specs from the real Cobra
// command tree. Generating from the command tree avoids the duplicate options
// produced by parsing the long help prose.
package ligspec

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Spec is one command in a lig spec file.
type Spec struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Subcommands []*Spec  `json:"subcommands,omitempty"`
	Args        *Args    `json:"args,omitempty"`
}

// Option is one flag. Lig accepts a string for a single name or an array for
// aliases; Names marshals to the right shape.
type Option struct {
	Names       Names  `json:"name"`
	Description string `json:"description,omitempty"`
	Args        *Args  `json:"args,omitempty"`
}

// Names is a flag's short and long spellings.
type Names []string

// MarshalJSON emits a string for a single name, matching lig's own specs.
func (n Names) MarshalJSON() ([]byte, error) {
	if len(n) == 1 {
		return json.Marshal(n[0])
	}
	return json.Marshal([]string(n))
}

// UnmarshalJSON accepts either a string or an array, matching lig's schema.
func (n *Names) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*n = Names{single}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return err
	}
	*n = Names(many)
	return nil
}

// Args describes a positional argument.
type Args struct {
	Name        string   `json:"name"`
	IsOptional  bool     `json:"isOptional,omitempty"`
	IsVariadic  bool     `json:"isVariadic,omitempty"`
	Template    string   `json:"template,omitempty"`
	Suggestions []string `json:"suggestions,omitempty"`
}

// Generate walks the command tree. Hidden commands (including this generator)
// are omitted.
func Generate(root *cobra.Command) *Spec {
	return generate(root, true)
}

func generate(cmd *cobra.Command, isRoot bool) *Spec {
	cmd.InitDefaultHelpFlag()
	s := &Spec{Name: cmd.Name(), Description: cmd.Short}
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if f.Hidden {
			return
		}
		s.Options = append(s.Options, optionFor(f))
	})
	if isRoot {
		addCombinedAliases(s)
	}
	s.Args = argsFor(cmd, isRoot)
	for _, sub := range cmd.Commands() {
		if sub.Hidden {
			continue
		}
		s.Subcommands = append(s.Subcommands, generate(sub, false))
	}
	sort.SliceStable(s.Subcommands, func(i, j int) bool { return s.Subcommands[i].Name < s.Subcommands[j].Name })
	return s
}

func optionFor(f *pflag.Flag) Option {
	names := Names{}
	if f.Shorthand != "" {
		names = append(names, "-"+f.Shorthand)
	}
	names = append(names, "--"+f.Name)
	o := Option{Names: names, Description: f.Usage}
	if takesValue(f) {
		o.Args = &Args{Name: "value"}
		if sug, ok := flagSuggestions[f.Name]; ok {
			o.Args.Suggestions = sug
		}
		if tmpl, ok := flagTemplates[f.Name]; ok {
			o.Args.Template = tmpl
		}
	}
	return o
}

func takesValue(f *pflag.Flag) bool {
	if f.Value.Type() == "bool" {
		return false
	}
	return f.NoOptDefVal == ""
}

var flagSuggestions = map[string][]string{
	"color":         {"auto", "always", "never"},
	"icons":         {"auto", "always", "never"},
	"images":        {"auto", "blocks", "kitty", "sixel"},
	"pdf-preview":   {"manual", "auto", "off"},
	"pager":         {"never", "auto", "always"},
	"meta-color":    {"theme", "text"},
	"time-style":    {"default", "iso", "long-iso", "full-iso", "long", "relative"},
	"sort":          {"name", "size", "time", "ctime", "birthtime", "atime", "type", "ext", "none"},
	"only":          {"all", "dirs", "files"},
	"find-mode":     {"auto", "exact", "literal", "glob", "regex", "fuzzy"},
	"find-format":   {"long", "short", "path"},
	"quoting-style": {"literal", "shell", "shell-escape", "c", "escape"},
	"restore":       {"last"},
}

var flagTemplates = map[string]string{
	"config": "filepaths",
	"output": "filepaths",
	"theme":  "filepaths",
}

func addCombinedAliases(s *Spec) {
	has := map[string]bool{}
	for _, o := range s.Options {
		for _, n := range o.Names {
			has[n] = true
		}
	}
	if has["-a"] && has["-l"] && !has["-al"] {
		s.Options = append(s.Options, Option{
			Names:       Names{"-al", "-la"},
			Description: "all entries in long format (combined -a -l)",
		})
	}
}

func argsFor(cmd *cobra.Command, isRoot bool) *Args {
	switch cmd.Name() {
	case "completion":
		return &Args{Name: "shell", Suggestions: []string{"bash", "zsh", "fish", "powershell"}}
	case "alias", "config", "theme":
		if len(cmd.Commands()) > 0 {
			return nil
		}
	}
	use := cmd.Use
	switch {
	case isRoot:
		return fileArgs(true)
	case strings.Contains(use, "[path...]"):
		return fileArgs(true)
	case strings.Contains(use, "[path]"), strings.Contains(use, "<path>"):
		return fileArgs(false)
	case strings.Contains(use, "<file>"):
		return fileArgs(false)
	case strings.Contains(use, "<query>"), strings.Contains(use, "<pattern>"):
		return fileArgs(true)
	}
	return nil
}

func fileArgs(variadic bool) *Args {
	return &Args{Name: "file", IsOptional: true, IsVariadic: variadic, Template: "filepaths"}
}

// MarshalIndent returns a lig spec document.
func MarshalIndent(s *Spec) ([]byte, error) {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// WithName deep-copies a spec and renames the root command. Human-readable
// strings that mention the old name are updated so an alias spec says
// "help for lsx" rather than "help for lsdx".
func WithName(s *Spec, name string) *Spec {
	clone := deepCopy(s)
	old := clone.Name
	clone.Name = name
	if old != "" && old != name {
		replaceStrings(clone, old, name)
	}
	return clone
}

func deepCopy(s *Spec) *Spec {
	if s == nil {
		return nil
	}
	out := &Spec{Name: s.Name, Description: s.Description}
	if s.Args != nil {
		a := *s.Args
		a.Suggestions = append([]string(nil), s.Args.Suggestions...)
		out.Args = &a
	}
	for _, o := range s.Options {
		no := Option{Names: append(Names(nil), o.Names...), Description: o.Description}
		if o.Args != nil {
			a := *o.Args
			a.Suggestions = append([]string(nil), o.Args.Suggestions...)
			no.Args = &a
		}
		out.Options = append(out.Options, no)
	}
	for _, sub := range s.Subcommands {
		out.Subcommands = append(out.Subcommands, deepCopy(sub))
	}
	return out
}

func replaceStrings(s *Spec, old, new string) {
	repl := func(v string) string { return replaceProgramName(v, old, new) }
	s.Description = repl(s.Description)
	if s.Args != nil {
		s.Args.Name = repl(s.Args.Name)
		for i := range s.Args.Suggestions {
			s.Args.Suggestions[i] = repl(s.Args.Suggestions[i])
		}
	}
	for i := range s.Options {
		s.Options[i].Description = repl(s.Options[i].Description)
		if s.Options[i].Args != nil {
			s.Options[i].Args.Name = repl(s.Options[i].Args.Name)
			for j := range s.Options[i].Args.Suggestions {
				s.Options[i].Args.Suggestions[j] = repl(s.Options[i].Args.Suggestions[j])
			}
		}
	}
	for _, sub := range s.Subcommands {
		replaceStrings(sub, old, new)
	}
}

// replaceProgramName renames command references without rewriting paths such
// as ~/.config/lsdx/themes.
func replaceProgramName(s, old, new string) string {
	if old == "" || old == new || !strings.Contains(s, old) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		j := strings.Index(s[i:], old)
		if j < 0 {
			b.WriteString(s[i:])
			break
		}
		j += i
		b.WriteString(s[i:j])
		before := byte(0)
		if j > 0 {
			before = s[j-1]
		}
		after := byte(0)
		if j+len(old) < len(s) {
			after = s[j+len(old)]
		}
		if before == '/' || after == '/' {
			b.WriteString(old)
		} else {
			b.WriteString(new)
		}
		i = j + len(old)
	}
	return b.String()
}

// Check verifies the basics a useful spec must have; used by tests and by the
// CLI after writing.
func Check(s *Spec) error {
	if s == nil || s.Name == "" {
		return fmt.Errorf("ligspec: empty spec")
	}
	return nil
}
