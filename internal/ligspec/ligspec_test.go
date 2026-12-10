package ligspec

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func fixture() *cobra.Command {
	root := &cobra.Command{
		Use:   "lsdx [path...]",
		Short: "A fast, beautiful directory lister",
	}
	root.Flags().BoolP("all", "a", false, "include hidden entries")
	root.Flags().BoolP("long", "l", false, "long format")
	root.Flags().String("color", "auto", "color mode")
	root.Flags().String("config", "", "config file (default: ~/.config/lsdx/config.yaml)")
	root.PersistentFlags().String("theme", "tokyo-night", "color theme (list with: lsdx themes)")

	find := &cobra.Command{
		Use:   "find <query> [path...]",
		Short: "recursive search",
	}
	find.Flags().Bool("fast", false, "skip caches")
	root.AddCommand(find)
	return root
}

func optionByLong(s *Spec, long string) *Option {
	for i := range s.Options {
		for _, n := range s.Options[i].Names {
			if n == long {
				return &s.Options[i]
			}
		}
	}
	return nil
}

func TestGenerate(t *testing.T) {
	spec := Generate(fixture())
	if spec.Name != "lsdx" || spec.Args == nil || spec.Args.Template != "filepaths" || !spec.Args.IsVariadic {
		t.Fatalf("root=%+v", spec)
	}
	long := optionByLong(spec, "--long")
	if long == nil || len(long.Names) != 2 || long.Names[0] != "-l" || long.Names[1] != "--long" {
		t.Fatalf("long option=%+v", long)
	}
	if optionByLong(spec, "-al") == nil {
		t.Fatal("combined -al alias missing")
	}
	if optionByLong(spec, "--color") == nil || optionByLong(spec, "--color").Args == nil {
		t.Fatal("value flag missing args")
	}
	var find *Spec
	for _, sub := range spec.Subcommands {
		if sub.Name == "find" {
			find = sub
		}
	}
	if find == nil || find.Args == nil || !find.Args.IsVariadic {
		t.Fatalf("find=%+v", find)
	}
}

func TestWithNameKeepsPaths(t *testing.T) {
	spec := WithName(Generate(fixture()), "lsx")
	if spec.Name != "lsx" {
		t.Fatalf("name=%q", spec.Name)
	}
	cfg := optionByLong(spec, "--config")
	if cfg == nil || !strings.Contains(cfg.Description, "~/.config/lsdx/config.yaml") {
		t.Fatalf("config path rewritten: %+v", cfg)
	}
	theme := optionByLong(spec, "--theme")
	if theme == nil || !strings.Contains(theme.Description, "lsx themes") {
		t.Fatalf("command reference not rewritten: %+v", theme)
	}
}

func TestMarshalRoundTrip(t *testing.T) {
	data, err := MarshalIndent(Generate(fixture()))
	if err != nil {
		t.Fatal(err)
	}
	var spec Spec
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if spec.Name != "lsdx" || len(spec.Options) == 0 {
		t.Fatalf("spec=%+v", spec)
	}
}
