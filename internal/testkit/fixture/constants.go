package fixture

import "regexp"

// The directory the copy leaves behind and the modes it writes with.
const (
	skippedDir = "expected"
	dirMode    = 0o750
	fileMode   = 0o600
)

// What listModule asks go list, every kind of file a build of a package may read among it, and the file beside go.mod that inputs adds.
const (
	listCommand    = "list"
	modulePackages = "github.com/fantasim/canonlang/..."
	listFields     = "-json=ImportPath,Dir,Deps,TestImports,XTestImports,Module," + builtFields + "," + testedFields
	builtFields    = "GoFiles,IgnoredGoFiles,InvalidGoFiles,CgoFiles,CFiles,HFiles,SFiles,SysoFiles,IgnoredOtherFiles,EmbedFiles"
	testedFields   = "TestGoFiles,XTestGoFiles,TestEmbedFiles,XTestEmbedFiles"
	goSumName      = "go.sum"
)

// renamesProject is the project file of a temporary copy of examples/features/renames: its
// packages, the studio vocabulary its view imports and what that imports, every root inside.
const renamesProject = `project renames {
  canon: "0.2"

  roots {
    source: "out/source"
    generated: "out/generated"
  }

  languages: [en, fr]
  studio: studio
}
`

// renamesSources are the example trees the copy takes, by directory under examples/.
var renamesSources = []string{"features/renames", "studio", "sovcommon/time"}

// tiersBlock matches the `tiers { ... }` entry of examples/project.canon with its doc comment.
var tiersBlock = regexp.MustCompile(`(?m)(^  ///.*\n)*^  tiers \{\n(?s:.*?)^  \}\n`)
