package jobs

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DeLFuS77/NXPress/internal/titledb"

	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// info tells the titles a file holds, with the newest version published of each when the
// versions are kept; a file that cannot be read fails.
func info(path string, versions *titledb.Versions, out Output) (string, error) {
	read := switchfs.ReadNspMetadata
	if extension := strings.ToLower(filepath.Ext(path)); extension == ".xci" || extension == ".xcz" {
		read = switchfs.ReadXciMetadata
	}
	titles, err := read(path)
	if err != nil {
		return "", fmt.Errorf("cannot be read: %w", err)
	}
	ids := make([]string, 0, len(titles))
	for id := range titles {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	lines := []string{}
	for _, id := range ids {
		title := titles[id]
		line := fmt.Sprintf("%s %s v%d", strings.ToUpper(title.TitleId), title.Type, title.Version)
		if title.Ncap != nil {
			if name := strings.TrimSpace(title.Ncap.TitleName["AmericanEnglish"].Title); name != "" {
				line += " " + name
			}
		}
		lines = append(lines, line)
		if published := publishedLine(title, versions); published != "" {
			lines = append(lines, published)
		}
		lines = append(lines, titleDetails(title)...)
	}
	lines = append(lines, describe(path)...)
	if origin, ok := ReadOrigin(path); ok {
		lines = append(lines, "package: "+OriginLine(origin))
	}
	if npdm, ok := ReadPermissions(path); ok {
		lines = append(lines, PermissionsLine(npdm)+"; "+acidNote)
	}
	out.Say("%s:\n  %s", filepath.Base(path), strings.Join(lines, "\n  "))
	if len(titles) == 1 {
		return "1 title", nil
	}
	return fmt.Sprintf("%d titles", len(titles)), nil
}

// publishedLine tells the newest version published of a title, when the versions kept know it:
// the newest update of its game for a game or an update, its own newest version for a DLC.
func publishedLine(title *switchfs.ContentMetaAttributes, versions *titledb.Versions) string {
	id, err := strconv.ParseUint(title.TitleId, 16, 64)
	if err != nil || versions == nil {
		return ""
	}
	what := "update"
	switch title.Type {
	case "UPD":
		if id, err = switchfs.GameTitleID(title.TitleId, title.Type); err != nil {
			return ""
		}
	case "DLC":
		what = "version"
	}
	published, ok := versions.Newest(id)
	if !ok {
		return ""
	}
	line := fmt.Sprintf("  newest %s published: v%d", what, published.Version)
	if published.Date != "" {
		line += " (" + published.Date + ")"
	}
	return line
}

// shown is an error as people see it: the bytes of a damaged file quoted in it (what was read
// where a header should be) are shown as ?, not as the characters they happen to make.
func shown(err error) error {
	if err == nil {
		return nil
	}
	text := printable(err.Error())
	switch {
	case text == err.Error():
		return err
	case IsSkipped(err):
		return Skipped(text)
	case IsModified(err):
		return modified(text)
	}
	return errors.New(text)
}

// printable is text with each byte that is not a printable character as ?.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if r == utf8.RuneError || !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, text)
}

// contentOrder is the order the NCA files of a title are told in.
var contentOrder = []string{"Meta", "Program", "Control", "Data", "HtmlDocument", "LegalInformation", "DeltaFragment"}

// contentKeys are the contents of a title in the order they are told in: by kind, and in a game of
// several programs (a collection) the first program's, then each other's by its ID offset, which
// the library writes after the kind ("Program#1").
func contentKeys(title *switchfs.ContentMetaAttributes) []string {
	rank := map[string]int{}
	for i, kind := range contentOrder {
		rank[kind] = i
	}
	keys := []string{}
	for key := range title.Contents {
		if kind, _, _ := strings.Cut(key, "#"); kind != "" {
			if _, known := rank[kind]; known {
				keys = append(keys, key)
			}
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, aOffset, _ := strings.Cut(keys[i], "#")
		b, bOffset, _ := strings.Cut(keys[j], "#")
		if rank[a] != rank[b] {
			return rank[a] < rank[b]
		}
		if len(aOffset) != len(bOffset) {
			return len(aOffset) < len(bOffset)
		}
		return aOffset < bOffset
	})
	return keys
}

// contentName is a content as it is told: its kind, and the program it is of past the first.
func contentName(key string) string {
	kind, offset, ok := strings.Cut(key, "#")
	if !ok {
		return kind
	}
	return kind + " (program " + offset + ")"
}

// titleDetails tells what a title needs, the firmware of the console for a game or an update
// and the version of its game for a DLC, and the NCA files it is made of (#20).
func titleDetails(title *switchfs.ContentMetaAttributes) []string {
	lines := []string{}
	switch {
	case title.RequiredTitleVersion > 0 && title.Type == "DLC":
		lines = append(lines, fmt.Sprintf("  needs version %d of its game", title.RequiredTitleVersion))
	case title.RequiredTitleVersion > 0:
		lines = append(lines, "  needs firmware "+firmware(uint32(title.RequiredTitleVersion)))
	}
	for _, key := range contentKeys(title) {
		if content := title.Contents[key]; content.ID != "" {
			lines = append(lines, fmt.Sprintf("  %s NCA %s", contentName(key), content.ID))
		}
	}
	return lines
}

// firmware is a version of the system as the console shows it: 12.1.0 for 0x30100000.
func firmware(version uint32) string {
	return fmt.Sprintf("%d.%d.%d", version>>26, version>>20&0x3F, version>>16&0xF)
}

// describe tells how a file is stored, what it works with, and what trimming takes away.
func describe(path string) []string {
	facts, err := switchfs.DescribeFile(path)
	if err != nil {
		return nil
	}
	lines := []string{}
	switch {
	case facts.Solid > 0 && facts.Blocks > 0:
		lines = append(lines, fmt.Sprintf("%s, solid and in blocks: %s, %s uncompressed (%s smaller)", facts.Kind, size(facts.Size), size(facts.DecompressedSize), percent(facts.DecompressedSize-facts.Size, facts.DecompressedSize)))
	case facts.Solid > 0:
		lines = append(lines, fmt.Sprintf("%s, solid: %s, %s uncompressed (%s smaller)", facts.Kind, size(facts.Size), size(facts.DecompressedSize), percent(facts.DecompressedSize-facts.Size, facts.DecompressedSize)))
	case facts.Blocks > 0:
		lines = append(lines, fmt.Sprintf("%s, in blocks: %s, %s uncompressed (%s smaller)", facts.Kind, size(facts.Size), size(facts.DecompressedSize), percent(facts.DecompressedSize-facts.Size, facts.DecompressedSize)))
	default:
		lines = append(lines, fmt.Sprintf("%s, uncompressed: %s", facts.Kind, size(facts.Size)))
	}
	switch {
	case facts.Archive > 0:
		lines = append(lines, "works with: NXPress and NXDock only, experimental archive format NCZSECT3: decompress it with NXPress to install it with another installer")
	case facts.Sparse > 0:
		lines = append(lines, "works with: NXPress, NXDock and Tinwoo only, experimental format NCZSECT2 for sparse storage: decompress it with NXPress to install it with another installer")
	case facts.Solid > 0:
		lines = append(lines, "works with: every installer (NXDock, DBI, Tinfoil, Awoo, CyberFoil, Sphaira); emulators need it decompressed")
	case facts.Blocks > 0:
		lines = append(lines, "works with: every installer but Awoo; emulators that read NSZ run it as it is")
	default:
		lines = append(lines, "works with: every installer and emulator")
	}
	if unsigned := UnsignedNcas(path); unsigned > 0 {
		lines = append(lines, UnsignedNote(unsigned))
	}
	if PersonalTicket(path) {
		lines = append(lines, PersonalNote)
	}
	if facts.Padding > 0 {
		lines = append(lines, fmt.Sprintf("padding: %s that trimming takes away", size(facts.Padding)))
	}
	if facts.DeltaFragments > 0 {
		lines = append(lines, fmt.Sprintf("delta fragments: %s that trimming takes away", size(facts.DeltaFragments)))
	}
	return lines
}

// PersonalNote is what a file with a personalized ticket needs to know.
const PersonalNote = "personal ticket: made for the console the game was dumped from, so the game may not start on another one"

// PersonalTicket tells whether an NSP or NSZ brings a personalized ticket, one made for the
// console it was dumped from, with no common ticket for the same content.
func PersonalTicket(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".nsp", ".nsz":
	default:
		return false
	}
	ids, err := switchfs.PersonalTickets(path)
	return err == nil && len(ids) > 0
}

// UnsignedNcas tells how many NCA files of a file are not signed by Nintendo (rewritten by a
// tool), 0 when all of them are or the keys cannot tell.
func UnsignedNcas(path string) int {
	check, err := switchfs.CheckSignatures(path)
	if err != nil {
		return 0
	}
	return len(check.Unsigned)
}

// UnsignedNote is what a file with NCA files not signed by Nintendo needs: sigpatches, and an
// installer that takes it; Rebuild makes such a package clean.
func UnsignedNote(unsigned int) string {
	return fmt.Sprintf("not signed by Nintendo: %d NCA rewritten by a tool, so it needs sigpatches, and some installers may not take it; Rebuild (--rebuild) makes it a clean package", unsigned)
}
