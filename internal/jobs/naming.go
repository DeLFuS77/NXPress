package jobs

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/DeLFuS77/NXPress/internal/system"

	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// GameTitle is what a game file holds, by its main title: the game, else its update, else a
// DLC.
type GameTitle struct {
	Name    string `json:"name"`
	TitleID string `json:"titleId"`
	Version int    `json:"version"`
	Type    string `json:"type"`
	Titles  int    `json:"titles"`
	// what a name tells of the file: the version of its newest update when it holds the game
	// and its updates (its own version else), the version as the game shows it, the titles of
	// each kind it holds and its size
	Latest     int    `json:"latest"`
	VersionTxt string `json:"versionTxt"`
	Bases      int    `json:"bases"`
	Updates    int    `json:"updates"`
	Dlcs       int    `json:"dlcs"`
	// the title IDs of the DLC it holds (upper case): the window tells the DLC of a game that are
	// not in its list (#160)
	DlcIDs []string `json:"dlcIds,omitempty"`
	Size   int64    `json:"size"`
	// what the window shows of the game over its cover: who publishes it, the languages it
	// comes in (as tags like en-US), the firmware the game or its update needs, if it is a demo,
	// the game of an update or a DLC, and the version of its game a DLC needs
	Publisher string   `json:"publisher,omitempty"`
	Languages []string `json:"languages,omitempty"`
	Firmware  string   `json:"firmware,omitempty"`
	Demo      bool     `json:"demo,omitempty"`
	GameID    string   `json:"gameId,omitempty"`
	NeedsGame int      `json:"needsGame,omitempty"`
	// the icon of the game, as a data URL, when asked for
	Icon string `json:"icon,omitempty"`
	// it has NCA files not signed by Nintendo, for {modified}: told only when a rename asks
	Modified bool `json:"modified,omitempty"`
	// of a folder of Extract: Split or Merged, for {layout}
	Layout string `json:"-"`
	// of a dump folder: the icon its control data has, as a data URL (Combine shows it)
	ControlIcon string `json:"controlIcon,omitempty"`
	// the experimental formats of NXPress its NCZ files are in (NCZSECT2, NCZSECT3), which only
	// NXPress reads so far: empty for a plain NSZ or XCZ and any other file (#58)
	Format string `json:"format,omitempty"`
	// the kind of container when it is not an NSP or an XCI: NUP, which holds its games
	// decrypted and is read without keys, or DUMP, a dump folder packed into one
	Container string `json:"container,omitempty"`
	// of a dump folder: its packages, and the name of its NUP
	Pieces  []DumpPiece `json:"pieces,omitempty"`
	NupName string      `json:"nupName,omitempty"`
}

// DumpPiece is a package of a dump folder: the game, an update or a DLC.
type DumpPiece struct {
	Type    string `json:"type"`
	TitleID string `json:"titleId"`
	Version int    `json:"version"`
}

// ExperimentalFormat tells the experimental formats of NXPress the NCZ files of a file are in,
// from their headers: "NCZSECT2", "NCZSECT3", both joined by a plus, or "" for any other file.
func ExperimentalFormat(path string) string {
	if extension := strings.ToLower(filepath.Ext(path)); extension != ".nsz" && extension != ".xcz" {
		return ""
	}
	facts, err := switchfs.DescribeFile(path)
	if err != nil {
		return ""
	}
	return FormatOf(facts)
}

// FormatOf tells the experimental formats of NXPress that facts of a file count.
func FormatOf(facts switchfs.FileFacts) string {
	formats := []string{}
	if facts.Sparse > 0 {
		formats = append(formats, "NCZSECT2")
	}
	if facts.Archive > 0 {
		formats = append(formats, "NCZSECT3")
	}
	return strings.Join(formats, "+")
}

// ReadTitles reads the titles a game file holds.
func ReadTitles(path string) ([]*switchfs.ContentMetaAttributes, error) {
	if isEmpty(path) {
		return nil, ErrEmpty
	}
	read := switchfs.ReadNspMetadata
	if extension := strings.ToLower(filepath.Ext(path)); extension == ".xci" || extension == ".xcz" {
		read = switchfs.ReadXciMetadata
	}
	titles, err := read(path)
	if err != nil {
		return nil, err
	}
	if len(titles) == 0 {
		return nil, errors.New("it holds no title")
	}
	all := make([]*switchfs.ContentMetaAttributes, 0, len(titles))
	for _, title := range titles {
		all = append(all, title)
	}
	return all, nil
}

// Cover is the icon ReadTitle adds to the title of a game file.
type Cover int

const (
	// NoCover adds none
	NoCover Cover = iota
	// GameCover adds the icon of the game, else the one of its update
	GameCover
	// UpdateCover adds the icon of the newest update of a file that holds a game and its update,
	// as a pack of both, which the console shows once the update is installed (#158); the one of
	// the game when the file holds no update or its update has none. A NUP gives the icon it
	// carries and a dump folder the one of its control data, as with GameCover: the updates a NUP
	// is made of by NXPress carry no icon.
	UpdateCover
)

// ReadTitle reads the main title of a game file, with the icon cover asks for.
func ReadTitle(path string, cover Cover) (GameTitle, error) {
	withIcon := cover != NoCover
	if isNup(path) {
		if isEmpty(path) {
			return GameTitle{}, ErrEmpty
		}
		return nupTitle(path, withIcon)
	}
	if isNx(path) {
		if isEmpty(path) {
			return GameTitle{}, ErrEmpty
		}
		return nxTitle(path, withIcon)
	}
	if IsDumpFolder(path) {
		return dumpTitleWith(path, withIcon)
	}
	all, err := ReadTitles(path)
	if err != nil {
		return GameTitle{}, err
	}
	result := describeTitles(all)
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		result.Size = info.Size()
	}
	result.Format = ExperimentalFormat(path)
	if withIcon {
		extract := switchfs.ExtractIcon
		if cover == UpdateCover {
			extract = switchfs.ExtractUpdateIcon
		}
		if icon, err := extract(path); err == nil && len(icon) > 0 {
			result.Icon = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(icon)
		}
	}
	return result, nil
}

// describeTitles tells what titles tell together: the main one (the game, else its update,
// else a DLC), its name, its versions and how many of each kind there are.
func describeTitles(all []*switchfs.ContentMetaAttributes) GameTitle {
	order := map[string]int{"BASE": 0, "UPD": 1, "DLC": 2}
	sort.Slice(all, func(i, j int) bool {
		if order[all[i].Type] != order[all[j].Type] {
			return order[all[i].Type] < order[all[j].Type]
		}
		return all[i].TitleId < all[j].TitleId
	})
	main := all[0]
	result := GameTitle{TitleID: strings.ToUpper(main.TitleId), Version: main.Version, Type: main.Type, Titles: len(all), Latest: main.Version}
	// the version a name tells: the newest update of the game when the file holds it, else
	// the version of the main title; as the game shows it, from its control data (a DLC has
	// none: 1.0.0 for its first version)
	shown := main
	for _, title := range all {
		switch title.Type {
		case "BASE":
			result.Bases++
		case "UPD":
			result.Updates++
			if main.Type == "BASE" && title.Version > result.Latest {
				result.Latest, shown = title.Version, title
			}
		case "DLC":
			result.Dlcs++
			result.DlcIDs = append(result.DlcIDs, strings.ToUpper(title.TitleId))
		}
	}
	if shown.Ncap != nil {
		result.VersionTxt = strings.TrimSpace(shown.Ncap.DisplayVersion)
	}
	if shown.Type != "DLC" && shown.RequiredTitleVersion > 0 {
		result.Firmware = firmware(uint32(shown.RequiredTitleVersion))
	}
	// an update or a DLC tells its game, and a DLC the version of its game it needs
	if main.Type != "BASE" {
		if game, err := switchfs.GameTitleID(main.TitleId, main.Type); err == nil {
			result.GameID = fmt.Sprintf("%016X", game)
		}
	}
	if main.Type == "DLC" {
		result.NeedsGame = main.RequiredTitleVersion
	}
	if result.VersionTxt == "" && main.Type == "DLC" && main.Version == 0 {
		result.VersionTxt = "1.0.0"
	}
	// the name of the game: the main title, else another title of the file that has one
	for _, title := range all {
		if title.Ncap == nil {
			continue
		}
		for _, language := range []string{"AmericanEnglish", "BritishEnglish", "Spanish", "French", "German", "Italian", "Japanese"} {
			if name := strings.TrimSpace(title.Ncap.TitleName[language].Title); name != "" {
				result.Name = name
				result.Publisher = strings.TrimSpace(title.Ncap.TitleName[language].Publisher)
				break
			}
		}
		if result.Name == "" {
			for _, entry := range title.Ncap.TitleName {
				if name := strings.TrimSpace(entry.Title); name != "" {
					result.Name = name
					result.Publisher = strings.TrimSpace(entry.Publisher)
					break
				}
			}
		}
		if result.Name != "" {
			// bit n of the flag is the language n of the control data
			for language := switchfs.Language(0); language < 16; language++ {
				if title.Ncap.SupportedLanguageFlag&(1<<uint(language)) != 0 {
					result.Languages = append(result.Languages, language.ToLanguageTag())
				}
			}
			result.Demo = title.Ncap.Demo
			break
		}
	}
	return result
}

// trailingTags are the tags at the end of a name the templates write, so a name taken from the
// file does not get them twice: [0100...][v0][US], (v65536), (v1.0.5), (1G+1U+2D), 2.7GB, 600MB
var trailingTags = regexp.MustCompile(`(\s*(\[[^\]]*\]|\(v[0-9.]*\)|\([0-9]+[GUD](\+[0-9]+[GUD])*\)|[0-9]+(\.[0-9])?[GM]B))+$`)

// ModifiedText is what {modified} writes for a file with NCA files not signed by Nintendo: in
// English, as Switch Library Manager Web writes it.
const ModifiedText = "Modified"

// AsksModified tells whether a template has {modified}: only then the signatures are read.
func AsksModified(template string) bool {
	return strings.Contains(strings.ToLower(template), "{modified}")
}

// DefaultTemplate is the name a file gets when no template is given.
const DefaultTemplate = "{name} [{id}][v{version}]"

// emptyPairs are brackets left with nothing in them, a field that had no value
var emptyPairs = regexp.MustCompile(`\(\s*\)|\[\s*\]|<\s*>|\{\s*\}`)

// NewName is the name of a file by a template. Its fields, in lower case or as Switch Library
// Manager writes them: {name} {TITLE_NAME}, {id} {TITLE_ID}, {version} {VERSION} (of the newest
// update for a game with its updates), {version_txt} {VERSION_TXT} (as the game shows it,
// 1.0.5), {type} {TYPE}, {titles}, {contents} {PACKAGE_CONTENTS} (1G+1U+2D), {size_gb}
// {SIZE_GB}, {size_mb} {SIZE_MB}, {dlc_number} {DLC_NUMBER} (1 for the first DLC of its
// game, empty for other files), {experimental} (the experimental formats of NXPress the file
// is in, NCZSECT2 or NCZSECT3, empty for any other file), {language} {LANGUAGE} (the languages
// of the game as No-Intro writes them, En,Ja,Fr) and {region} {REGION} (the region they tell, as
// No-Intro names it: World, Japan, Korea, China or Asia), both empty for a file without the
// control data of its game, as a DLC, and {modified} {MODIFIED} (Modified for a file with NCA
// files not signed by Nintendo, as Switch Library Manager Web writes it, empty else; #178).
// {layout} is of the folders of Extract: Split or Merged (#189), empty else. {DLC_NAME}, which Switch Library Manager takes from its
// database of titles, is left empty, as brackets left with nothing, and a field it does not know
// is left out (#119). Its extension is kept, and it fits the 255 bytes
// of a file name.
func NewName(path string, title GameTitle, template string) string {
	if template == "" {
		template = DefaultTemplate
	}
	name := title.Name
	if name == "" {
		// the name of the file, without the [title ID][version] tags the template adds again
		name = strings.TrimSpace(trailingTags.ReplaceAllString(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), ""))
	}
	sizeGB, sizeMB := switchfs.SizeGB(title.Size), switchfs.SizeMB(title.Size)
	values := func(name string) []string {
		fields := []string{
			"{name}", name, "{id}", title.TitleID, "{version}", fmt.Sprint(max(title.Latest, title.Version)), "{version_txt}", title.VersionTxt,
			"{type}", title.Type, "{titles}", fmt.Sprint(title.Titles), "{contents}", switchfs.PackageContents(title.Bases, title.Updates, title.Dlcs),
			"{size_gb}", sizeGB, "{size_mb}", sizeMB, "{experimental}", title.Format, "{layout}", title.Layout,
			"{language}", languageCodes(title.Languages), "{region}", regionOf(title.Languages), "{modified}", "", "{dlc_number}", "",
		}
		if title.Modified {
			fields[len(fields)-3] = ModifiedText
		}
		if title.Type == "DLC" && title.Titles == 1 {
			fields[len(fields)-1] = dlcNumber(title.TitleID)
		}
		// the same fields as Switch Library Manager writes them, added after the ones above
		lower := len(fields)
		for i := 0; i < lower; i += 2 {
			upper := map[string]string{"{name}": "{TITLE_NAME}", "{id}": "{TITLE_ID}", "{contents}": "{PACKAGE_CONTENTS}"}[fields[i]]
			if upper == "" {
				upper = strings.ToUpper(fields[i])
			}
			// Switch Library Manager has no fields for these
			if upper != "{TITLES}" && upper != "{EXPERIMENTAL}" && upper != "{LAYOUT}" {
				fields = append(fields, upper, fields[i+1])
			}
		}
		return append(fields, "{DLC_NAME}", "", "{dlc_name}", "")
	}
	// a field no template knows ({titel}) is left out, not written as it is
	known := map[string]bool{}
	for fields, i := values(""), 0; i < len(fields); i += 2 {
		known[fields[i]] = true
	}
	template = templateField.ReplaceAllStringFunc(template, func(field string) string {
		if known[field] {
			return field
		}
		return ""
	})
	render := func(name string) string {
		return cleanName(strings.NewReplacer(values(name)...).Replace(template))
	}
	extension := filepath.Ext(path)
	result := render(name)
	if over := len(result) + len(extension) - maxNameBytes; over > 0 {
		// too long for a file system: the name of the game gives way first, so the tags stay
		result = render(cutBytes(name, len(name)-over))
		if len(result)+len(extension) > maxNameBytes {
			result = strings.TrimRight(cutBytes(result, maxNameBytes-len(extension)), ". ")
		}
	}
	if result == "" {
		result = title.TitleID
	}
	return result + extension
}

// noIntroLanguages are the languages of the control data of a game, by their tags, as No-Intro
// writes them: one code for the variants of a language (en-US and en-GB are En), in its order.
var noIntroLanguages = []struct {
	code string
	tags []string
}{
	{"En", []string{"en-US", "en-GB"}},
	{"Ja", []string{"ja"}},
	{"Fr", []string{"fr", "fr-CA"}},
	{"De", []string{"de"}},
	{"Es", []string{"es", "es-419"}},
	{"It", []string{"it"}},
	{"Nl", []string{"nl"}},
	{"Pt", []string{"pt", "pt-BR"}},
	{"Ru", []string{"ru"}},
	{"Zh", []string{"zh-Hans", "zh-Hant"}},
	{"Ko", []string{"ko"}},
}

// languageCodes are the languages of a game, by the tags of its control data, as No-Intro
// writes them: En,Ja,Fr,De; "" when it has none.
func languageCodes(tags []string) string {
	has := map[string]bool{}
	for _, tag := range tags {
		has[tag] = true
	}
	var codes []string
	for _, language := range noIntroLanguages {
		for _, tag := range language.tags {
			if has[tag] {
				codes = append(codes, language.code)
				break
			}
		}
	}
	return strings.Join(codes, ",")
}

// regionOf is the region the languages of a game tell, as No-Intro names it. Games of the
// Switch play on any console, and their files say no region: a game only in Japanese is of
// Japan, only in Korean of Korea, only in Chinese of China, in more than one of these and no
// other of Asia, and any other one of the World. "" when it has no languages.
func regionOf(tags []string) string {
	codes := languageCodes(tags)
	switch codes {
	case "":
		return ""
	case "Ja":
		return "Japan"
	case "Ko":
		return "Korea"
	case "Zh":
		return "China"
	}
	for _, code := range strings.Split(codes, ",") {
		if code != "Ja" && code != "Ko" && code != "Zh" {
			return "World"
		}
	}
	return "Asia"
}

// maxNameBytes is the longest name a new file gets, in bytes of UTF-8: the 255 of file systems,
// less the dot and the suffix of the hidden name a file is written under.
const maxNameBytes = 255 - len(".") - len(".nxpress")

// templateField is a field of a template, known or not.
var templateField = regexp.MustCompile(`\{[^{}]*\}`)

// separators are the slashes and colons of a name, which no file system takes in one: they part
// its words ("Fate/EXTELLA: Link" is "Fate - EXTELLA - Link").
var separators = regexp.MustCompile(`\s*[/:]+\s*`)

// reservedName is a name Windows keeps for a device, alone or before the first dot of a name.
var reservedName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³])$`)

// cleanName is a name as file systems take it: the brackets a field with no value left empty
// go, slashes and colons part words, the characters no file system takes go, and so do the
// dots and spaces at its ends (a dot first hides a file); a name Windows keeps gets "_" first.
func cleanName(name string) string {
	name = emptyPairs.ReplaceAllString(name, "")
	name = separators.ReplaceAllString(name, " - ")
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>"\|?*`, r) || r < 32 {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(strings.Join(strings.Fields(name), " "), ". ")
	if stem, _, _ := strings.Cut(name, "."); reservedName.MatchString(strings.TrimRight(stem, " ")) {
		name = "_" + name
	}
	return name
}

// cutBytes is text cut to size bytes at most, between two characters.
func cutBytes(text string, size int) string {
	if size <= 0 {
		return ""
	}
	if len(text) <= size {
		return text
	}
	for size > 0 && !utf8.RuneStart(text[size]) {
		size--
	}
	return text[:size]
}

// dlcNumber is the number of a DLC among the ones of its game: its title ID is the one of the
// game with 0x1000 added and the number, 1 for the first. "" when id is not one.
func dlcNumber(id string) string {
	value, err := strconv.ParseUint(id, 16, 64)
	if err != nil || value&0x1000 == 0 || value&0xFFF == 0 {
		return ""
	}
	return strconv.FormatUint(value&0xFFF, 10)
}

// KeepsName tells whether a file keeps its name with --keep-named: it has its title ID in
// brackets, in any case.
func KeepsName(path string, id string) bool {
	return id != "" && strings.Contains(strings.ToUpper(filepath.Base(path)), "["+strings.ToUpper(id)+"]")
}

// rename gives a file the name of its template, in its folder.
func rename(ctx context.Context, path string, o Options, out Output) (string, string, error) {
	title, err := ReadTitle(path, NoCover)
	if err != nil {
		return "", "", err
	}
	if o.KeepNamed && KeepsName(path, title.TitleID) {
		return "", "its name has its title ID, it is kept", nil
	}
	if AsksModified(o.Template) {
		title.Modified = UnsignedNcas(path) > 0
	}
	name := filepath.Join(filepath.Dir(path), NewName(path, title, o.Template))
	if name == path {
		return "", "the name is already that one", nil
	}
	// held for this file in the work: two files never get the same name
	if err := claim(ctx, path, name); err != nil {
		return "", "", err
	}
	// the same file under another case is renamed; another file there is replaced only with -w,
	// and without it the rename itself fails when a file takes the name meanwhile
	same := SameFile(name, path)
	if !same {
		if err := free(o, name); err != nil {
			return "", "", err
		}
	}
	if same || o.Overwrite {
		err = os.Rename(path, name)
	} else if err = system.RenameNew(path, name); errors.Is(err, fs.ErrExist) {
		if there := free(o, name); there != nil {
			err = there
		}
	}
	if err != nil {
		return "", "", err
	}
	moveRecovery(path, name)
	return name, "renamed to " + filepath.Base(name), nil
}

// UndoRename gives a file renamed back its name from before: the file must still be at to, and
// no other file may have taken from meanwhile, which is never replaced. A change of case alone
// goes back the same way.
func UndoRename(from string, to string) error {
	if !exists(to) {
		return fmt.Errorf("%s is no longer there", filepath.Base(to))
	}
	same := SameFile(from, to)
	var err error
	if same {
		err = os.Rename(to, from)
	} else {
		err = system.RenameNew(to, from)
	}
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("another file is named %s now", filepath.Base(from))
	}
	if err != nil {
		return err
	}
	moveRecovery(to, from)
	return nil
}
