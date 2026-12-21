package project_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
)

const templatesProject = `project acme {
  canon: "0.2"
  roots {
    web: "../web"
    admin: "../admin"
  }
  out_templates {
    ts: { web: "web/{dotted}.ts" }
    go: {
      web: "{dir}"
      admin: "internal/gen/{dir}"
    }
    cpp: { admin: "gen/cpp" }
    view: { admin: "views/{dir}/{dotted}.view.json" }
  }
}
`

func loadTemplates(t *testing.T, text string) *project.Project {
	t.Helper()
	set := &source.FileSet{}
	src, err := set.Add(project.FileName, "/p/project.canon", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	bag := diag.NewBag(set, "")
	p, err := project.Load(src, bag)
	if err != nil {
		t.Fatalf("Load: %v, %d errors", err, bag.ErrorCount())
	}
	return p
}

// GRAMMAR.md §7.1: templates are stored by (target, root), interpolated strings kept.
func TestTemplatesSorted(t *testing.T) {
	p := loadTemplates(t, templatesProject)
	var got []string
	for _, tpl := range p.Templates {
		got = append(got, tpl.Target+"/"+tpl.Root)
	}
	want := []string{"cpp/admin", "go/admin", "go/web", "ts/web", "view/admin"}
	if !slices.Equal(got, want) {
		t.Errorf("Templates = %v, want %v", got, want)
	}
}

// GRAMMAR.md §7.1: {dir} is the package path with /, {dotted} as written, after @<root>/.
func TestTemplateExpand(t *testing.T) {
	p := loadTemplates(t, templatesProject)
	cases := []struct {
		target, root, pkg string
		want              string
		ok                bool
	}{
		{"go", "admin", "items.vocab", "@admin/internal/gen/items/vocab", true},
		{"go", "web", "items.vocab", "@web/items/vocab", true},
		{"go", "admin", "items", "@admin/internal/gen/items", true},
		{"ts", "web", "items.vocab", "@web/web/items.vocab.ts", true},
		{"cpp", "admin", "items.vocab", "@admin/gen/cpp", true},
		{"view", "admin", "a.b.c", "@admin/views/a/b/c/a.b.c.view.json", true},
		{"cpp", "web", "items", "", false},
		{"json", "admin", "items", "", false},
		{"go", "nowhere", "items", "", false},
	}
	for _, c := range cases {
		got, ok := p.Expand(c.target, c.root, c.pkg)
		if got != c.want || ok != c.ok {
			t.Errorf("Expand(%s, %s, %s) = %q, %v, want %q, %v", c.target, c.root, c.pkg, got, ok, c.want, c.ok)
		}
	}
}

// GRAMMAR.md §7.1: bin is an out_templates target; its template is stored like the others.
func TestTemplateBinTarget(t *testing.T) {
	p := loadTemplates(t, "project acme {\n  canon: \"0.2\"\n  roots { web: \"../web\" }\n  out_templates { bin: { web: \"data/{dir}\" } }\n}\n")
	var got []string
	for _, tpl := range p.Templates {
		got = append(got, tpl.Target+"/"+tpl.Root)
	}
	if want := []string{"bin/web"}; !slices.Equal(got, want) {
		t.Errorf("Templates = %v, want %v", got, want)
	}
}

// GRAMMAR.md §7.1, DECISIONS 721: c is an out_templates target; its template names a directory, as cpp's, so no ending is judged.
func TestTemplateCTarget(t *testing.T) {
	p := loadTemplates(t, "project acme {\n  canon: \"0.2\"\n  roots { web: \"../web\" }\n  out_templates { c: { web: \"gen/c/{dir}\" } }\n}\n")
	var got []string
	for _, tpl := range p.Templates {
		got = append(got, tpl.Target+"/"+tpl.Root)
	}
	if want := []string{"c/web"}; !slices.Equal(got, want) {
		t.Errorf("Templates = %v, want %v", got, want)
	}
	if exp, ok := p.Expand("c", "web", "items.vocab"); exp != "@web/gen/c/items/vocab" || !ok {
		t.Errorf("Expand(c) = %q, %v", exp, ok)
	}
	if got := templateFindings(t, "c", "gen/{dotted}"); len(got) != 0 {
		t.Errorf("c template without an ending: findings %v", got)
	}
}

// templateFindings are the messages of the findings of one out_templates entry for root web.
func templateFindings(t *testing.T, target, tpl string) []string {
	t.Helper()
	text := "project acme {\n  canon: \"0.2\"\n  roots { web: \"../web\" }\n  out_templates { " + target + ": { web: \"" + tpl + "\" } }\n}\n"
	set := &source.FileSet{}
	src, err := set.Add(project.FileName, "/p/project.canon", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	bag := diag.NewBag(set, "")
	_, _ = project.Load(src, bag)
	var got []string
	for _, f := range bag.Findings() {
		got = append(got, f.Message)
	}
	return got
}

// variantMessage is the message of an E1019 variant for root web, through the registry.
func variantMessage(t *testing.T, at func(source.Span, string) *diag.Builder) string {
	t.Helper()
	set := &source.FileSet{}
	src, err := set.Add(project.FileName, "/p/project.canon", []byte("project acme {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	bag := diag.NewBag(set, "")
	at(source.Span{File: src.ID, Start: 0, End: 1}, "web").Report(bag)
	return bag.Findings()[0].Message
}

// SHELL.md SH-02, CODEGEN.md §2.1 (ts and go rows).
func TestTemplateShellEndings(t *testing.T) {
	sh, env, ts := variantMessage(t, diag.E1019.AtSh), variantMessage(t, diag.E1019.AtEnv), variantMessage(t, diag.E1019.AtTs)
	cases := []struct {
		target, tpl, want string // want is the one finding's message, "" for none
	}{
		{"bash", "config.sh", ""},
		{"bash", "{dotted}.sh", ""},
		{"bash", "gen/{dir}.sh", ""},
		{"bash", ".x.sh", ""},
		{"bash", ".{dir}.sh", ""},
		{"bash", "{dir}", sh},
		{"bash", "{dotted}", sh},
		{"bash", ".sh", sh},
		{"bash", "x.SH", sh},
		{"bash", "{dir}/.sh", sh},
		{"env", ".env", ""},
		{"env", ".env.production", ""},
		{"env", ".env.prod-1_a", ""},
		{"env", "gen/.env.prod", ""},
		{"env", "{dotted}.env", ""},
		{"env", "app.env", ""},
		{"env", ".app.env", ""},
		{"env", ".env.x.env", ""},
		{"env", ".env.", env},
		{"env", ".env.x/y", env},
		{"env", ".env.{dir}", env},
		{"env", "app.ENV", env},
		{"env", "{dir}", env},
		{"env", "{dotted}", env},
		{"ts", "web/{dotted}.ts", ""},
		{"ts", "{dir}", ts},
		{"go", "{dir}", ""},
	}
	for _, c := range cases {
		got := templateFindings(t, c.target, c.tpl)
		if (c.want == "") != (len(got) == 0) || len(got) > 1 || (len(got) == 1 && got[0] != c.want) {
			t.Errorf("%s template %q: findings %q, want %q", c.target, c.tpl, got, c.want)
		}
	}
}
