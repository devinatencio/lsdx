package cli

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestLigSpecCommand(t *testing.T) {
	var out bytes.Buffer
	root := newRoot(&flagValues{}, &out, "lsdx")
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"lig-spec", "--name", "lsdx"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Name string `json:"name"`
		Args *struct {
			Template string `json:"template"`
		} `json:"args"`
		Options []struct {
			Name any `json:"name"`
		} `json:"options"`
	}
	if err := json.Unmarshal(out.Bytes(), &spec); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if spec.Name != "lsdx" || spec.Args == nil || spec.Args.Template != "filepaths" {
		t.Fatalf("spec=%+v", spec)
	}
	found := false
	for _, o := range spec.Options {
		switch n := o.Name.(type) {
		case string:
			found = found || n == "-l"
		case []any:
			for _, v := range n {
				found = found || v == "-l"
			}
		}
	}
	if !found {
		t.Fatal("root spec is missing -l")
	}
}
