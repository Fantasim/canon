package main

import (
	"embed"
	"os"
)

// The profile of Resource's largest table, `items` (ADR-0028 §10.1, §10.4 Decision 2).
const (
	rows1x                 = 7696
	fieldCount             = 90
	optionalCount          = 81
	nonePermille           = 665
	defaultPermille        = 87
	permille               = 1000
	intShortPermille       = 780
	intMediumPermille      = 120
	stringDistinctPermille = 333
	textRefTarget          = 21287
	seed                   = 1
)

// The draws of an Int's magnitude count the default cells (7, one byte): per row, 9.492 drawn Int cells and 1.218
// default ones, so one byte is drawn at (0.78 × 10.71 − 1.218) / 9.492, two bytes at 0.12 × 10.71 / 9.492.
const (
	intShortDrawPermille  = 752
	intMediumDrawPermille = 135
)

// The fields of the record by type, the real Item's shape (ADR-0028 §10.4 Decision 2): 28 Int32, 3 dependent, 33 enum, 4 ref, 6 string, 4 Float, 5 Duration, 5 Bool, 1 flag list, 1 nested record; 21 optional ones declare a default.
const (
	plainIntFields    = 28
	depFields         = 3
	kindFields        = 3
	smallEnumFields   = 20
	bigEnumFields     = 10
	ownRefFields      = 2
	textRefFields     = 2
	stringFields      = 6
	floatFields       = 4
	durationFields    = 5
	boolFields        = 5
	requiredInts      = 2
	requiredFloats    = 1
	requiredDurations = 1
	armMembers        = 4
	requiredStrings   = 1
	requiredBools     = 1
	flagMembers       = 8
	flagsMax          = 4
	intShortLimit     = 64
	intMediumLimit    = 8192
	intLongLimit      = 1 << 27
	durationSeconds   = 3600
	durationMillis    = 100000
	floatWhole        = 1000
	floatFraction     = 100
	stringMinLen      = 6
	stringMaxLen      = 24
	nestedFields      = 3
	defaultInts       = 14
	defaultFloats     = 2
	defaultDurations  = 3
	defaultBools      = 2
)

// discMembers are the members of the discriminants' enum, one per arm of Arm.
var discMembers = [...]string{"a", "b", "c"}

// smallEnumSizes are the member counts of the twenty small enums (at most 256), bigEnumSizes of the ten big ones (up to 12,000).
var (
	smallEnumSizes = [smallEnumFields]int{2, 3, 4, 5, 6, 8, 10, 12, 16, 20, 24, 32, 40, 50, 64, 100, 128, 200, 250, 256}
	bigEnumSizes   = [bigEnumFields]int{12000, 9000, 7000, 5000, 3500, 2500, 1800, 1200, 800, 500}
)

// The variants of the project: which emits it carries.
const (
	variantFull  = "full"
	variantTypes = "types"
)

// Names of the declarations the generator writes.
const (
	pkgName      = "items"
	tableName    = "items"
	discEnum     = "Kind"
	flagEnum     = "Flag"
	flagPrefix   = "f"
	memberPrefix = "m"
	itemKeyFmt   = "ITEM_%06d"
	textKeyFmt   = "x%06d"
	smallEnumFmt = "Small%d"
	bigEnumFmt   = "Big%d"
	keyFieldFmt  = "itemCategoryKind%d"
	depFieldFmt  = "dependentParameterValue%d"
	intFieldFmt  = "equipmentStatBonusValue%d"
	smallFmt     = "itemClassification%d"
	bigFmt       = "catalogReferenceIdentifier%d"
	ownRefFmt    = "relatedItemReference%d"
	textRefFmt   = "descriptionTextReference%d"
	stringFmt    = "localizedDisplayLabel%d"
	floatFmt     = "damageScalingFactor%d"
	durationFmt  = "abilityCooldownDuration%d"
	boolFmt      = "isFeatureEnabledFlag%d"
	flagsField   = "equipmentFlagSet"
	nestedField  = "extraAttributeBlock"
	nestedType   = "Inner"
	rootDir      = "items"
	canonFile    = "items.canon"
	fileDir      = "itemfile"
	fileCanon    = "itemfile.canon"
)

// Value literal formats.
const (
	intFmt         = "%d"
	floatLitFmt    = "%d.%02d"
	secondsFmt     = "%ds"
	millisFmt      = "%dms"
	stringLitFmt   = "%q"
	fieldFmt       = "%s: %s"
	listSep        = ", "
	noneLit        = "none"
	flagListFmt    = "[%s]"
	nestedFmt      = "{ %s }"
	stringAlphabet = "abcdefghijklmnopqrstuvwxyz 0123456789"
	enumLitFmt     = "%s%d"
	optionalMark   = "?"
	enumDeclFmt    = "\n/// An enum.\nenum %s { %s }\n"
	fieldDeclFmt   = "  /// The field %s.\n  %s: %s\n"
	defaultFmt     = " = %s"
	entryIndent    = "  "
	entryFmt       = "%s { %s }"
	textBodyFmt    = "text: \"text %d\""
	nestedA        = "bonusNumber"
	nestedB        = "bonusLabel"
	nestedC        = "bonusActive"
	boolChoices    = 2
	refOwnType     = "ref items"
	refTextType    = "ref texts"
	depTypeFmt     = "Arm(%s)"
)

// Default literals of the optional fields that declare one.
const (
	defaultInt      = "7"
	defaultBool     = "false"
	defaultFloat    = "0.50"
	defaultDuration = "1s"
)

const (
	filePerm os.FileMode = 0o600
	dirPerm  os.FileMode = 0o750
)

// The flags of the command and the usage of each.
const (
	flagVariant = "variant"
	flagRows    = "rows"
	usageVar    = "the emits of the project: full, types (a 0.4.0 project), typesbin or typesjson (B8's two builds)"
	usageRows   = "the number of rows of the table"
	exitOK      = 0
	exitFail    = 1
	exitUsage   = 2
	fmtFail     = "datagen: %v\n"
)

//go:embed text/*.txt
var texts embed.FS

// The texts of the project: its head and the emits of each variant.
const (
	textProject  = "text/project.txt"
	textSchema   = "text/schema.txt"
	textItemFile = "text/itemfile.txt"
)

// emitTexts are the emit lines of each variant, by their text files, in order.
var emitTexts = map[string][]string{
	variantFull:      {textEmitFull, textEmitType},
	variantTypes:     {textEmitType},
	variantTypesBin:  {textEmitBin, textEmitType},
	variantTypesJSON: {textEmitJSON, textEmitType},
}

// The type families of a field.
const (
	kindInt kind = iota
	kindEnum
	kindRef
	kindString
	kindFloat
	kindDuration
	kindBool
	kindFlags
	kindNested
	kindDep
)

// The variants that carry emit bin or emit json, and the texts of the emits.
const (
	variantTypesBin  = "typesbin"
	variantTypesJSON = "typesjson"
	textEmitFull     = "text/emit_full.txt"
	textEmitType     = "text/emit_types.txt"
	textEmitBin      = "text/emit_bin.txt"
	textEmitJSON     = "text/emit_json.txt"
)
