package jobs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/dtrunk90/switch-library-manager-web/switchfs/nup"

	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// ExtractParts is what Extract takes of each game, and whether it goes in one folder (#189). With
// nothing set, all of it goes, each title in its own folder.
type ExtractParts struct {
	NoGame   bool `json:"noGame"`
	NoUpdate bool `json:"noUpdate"`
	NoDlc    bool `json:"noDlc"`
	// the DLC left out, by title ID: the ones the window has unticked
	LeftDlc []string `json:"leftDlc"`
	// the only DLC taken, by title ID, when some are named: the ones of --extract-only
	OnlyDlc []string `json:"-"`
	// the game, its update and its DLC in one folder, base
	Merged bool `json:"merged"`
}

// takes tells whether a title was chosen, by its kind (BASE, UPD or DLC) and its title ID.
func (p ExtractParts) takes(kind string, id string) bool {
	named := func(ids []string) bool {
		return slices.ContainsFunc(ids, func(one string) bool { return strings.EqualFold(one, id) })
	}
	switch kind {
	case "BASE":
		return !p.NoGame
	case "UPD":
		return !p.NoUpdate
	case "DLC":
		return !p.NoDlc && !named(p.LeftDlc) && (len(p.OnlyDlc) == 0 || named(p.OnlyDlc))
	}
	return true
}

// layout is how the folder of a game is laid out, as {layout} writes it in its name.
func (p ExtractParts) layout() string {
	if p.Merged {
		return "Merged"
	}
	return "Split"
}

func (p ExtractParts) takesTitle(title *switchfs.ContentMetaAttributes) bool {
	return p.takes(title.Type, title.TitleId)
}

func (p ExtractParts) takesPackage(pkg nup.PackedPackage) bool {
	held := nup.Package{Kind: pkg.Source.Kind, TitleID: pkg.Source.TitleID}
	return p.takes(held.KindName(), held.TitleIDText())
}

// all tells whether nothing is left out.
func (p ExtractParts) all() bool {
	return !p.NoGame && !p.NoUpdate && !p.NoDlc && len(p.LeftDlc) == 0 && len(p.OnlyDlc) == 0
}

var dlcTitleID = regexp.MustCompile(`^[0-9A-Fa-f]{16}$`)

// only reads the list of --extract-only: game, update, dlc and the title IDs of DLC, with commas.
func (p *ExtractParts) only(list string) error {
	chosen := ExtractParts{NoGame: true, NoUpdate: true, NoDlc: true, Merged: p.Merged}
	every := false
	for _, word := range strings.Split(list, ",") {
		word = strings.TrimSpace(word)
		switch strings.ToLower(word) {
		case "":
		case "game":
			chosen.NoGame = false
		case "update":
			chosen.NoUpdate = false
		case "dlc":
			chosen.NoDlc, every = false, true
		default:
			if !dlcTitleID.MatchString(word) {
				return fmt.Errorf("--extract-only takes game, update, dlc and the title IDs of DLC, separated by commas, not %q", word)
			}
			chosen.NoDlc = false
			chosen.OnlyDlc = append(chosen.OnlyDlc, strings.ToUpper(word))
		}
	}
	if chosen.NoGame && chosen.NoUpdate && chosen.NoDlc {
		return errors.New("--extract-only takes game, update, dlc and the title IDs of DLC, separated by commas")
	}
	if every {
		chosen.OnlyDlc = nil
	}
	*p = chosen
	return nil
}

// check tells a choice that extracts nothing, or that merges DLC into nothing.
func (p ExtractParts) check() error {
	if p.NoGame && p.NoUpdate && p.NoDlc {
		return errors.New("nothing to extract: choose the game, its update or its DLC")
	}
	if p.Merged && p.NoGame && p.NoUpdate {
		return errors.New("--extract-merged needs the game or its update among what is extracted: its DLC are merged into it")
	}
	return nil
}

// takesOf tells whether something of a file was chosen.
func (p ExtractParts) takesOf(file string) bool {
	titles, err := ReadTitles(file)
	return err != nil || slices.ContainsFunc(titles, p.takesTitle)
}

// extractSources are the files of a game that are read for a choice, and among them the ones whose
// data is: the one of the game always is read, for its update and its DLC are told by it, and its
// data only for itself and its update. A file nothing was chosen of is not read, so it is neither
// checked nor decompressed.
func extractSources(files []string, parts ExtractParts) (read []string, checked []string, err error) {
	if parts.all() {
		return files, files, nil
	}
	for _, file := range files {
		titles, err := ReadTitles(file)
		if err != nil {
			return nil, nil, err
		}
		game := slices.ContainsFunc(titles, func(title *switchfs.ContentMetaAttributes) bool { return title.Type == "BASE" })
		data := slices.ContainsFunc(titles, parts.takesTitle) || game && !parts.NoUpdate
		if data {
			checked = append(checked, file)
		}
		if data || game {
			read = append(read, file)
		}
	}
	return read, checked, nil
}

// extractPlaces are the files and the folders a plan writes, so no two go to the same place.
type extractPlaces struct {
	files   map[string]nup.PackedFile
	folders map[string]bool
	// the path a file has, by its key: two names that differ only in case have one key where the
	// system takes them for one
	paths map[string]string
}

func newExtractPlaces() *extractPlaces {
	return &extractPlaces{files: map[string]nup.PackedFile{}, folders: map[string]bool{}, paths: map[string]string{}}
}

// taken tells whether a file cannot go to a path: something is there, or a file where one of its
// folders goes. at is the path in the way.
func (p *extractPlaces) taken(path string) (at string, taken bool) {
	if key := placeKey(path); p.paths[key] != "" || p.folders[key] {
		return path, true
	}
	for end := strings.LastIndexByte(path, '/'); end > 0; end = strings.LastIndexByte(path[:end], '/') {
		parent := placeKey(path[:end])
		if p.paths[parent] != "" {
			return path[:end], true
		}
		if p.folders[parent] {
			break
		}
	}
	return "", false
}

// put takes the place of a file, or tells that it is taken.
func (p *extractPlaces) put(path string, file nup.PackedFile) error {
	if at, taken := p.taken(path); taken {
		return fmt.Errorf("the game holds two files, or a file and a folder, that would be written to the same place: %s", at)
	}
	p.files[placeKey(path)], p.paths[placeKey(path)] = file, path
	for end := strings.LastIndexByte(path, '/'); end > 0; end = strings.LastIndexByte(path[:end], '/') {
		parent := placeKey(path[:end])
		if p.folders[parent] {
			break
		}
		p.folders[parent] = true
	}
	return nil
}

// mergedFolder is the folder of a game merged: the one of the game in a dump folder.
const mergedFolder = "base"

// notMergedFolder holds, by DLC, the files that could not be merged. It is not a folder of a dump, so
// Combine does not make a DLC of them, which would lack the rest of its files.
const notMergedFolder = "not_merged"

// apartFolder is the folder of the files of a DLC that could not be merged.
func (title extractedTitle) apartFolder() string {
	return notMergedFolder + "/" + strings.ToLower(title.id)
}

// planMerged tells where each file of a game goes with everything in one folder: the files of its
// update, whose RomFS holds the ones of the game too, or the ones of the game without an update
// among the packages; then the RomFS of each DLC over them. A file of a DLC that goes where there is
// another with other data is not written over it: it goes in the folder of what is not merged of
// that DLC, and its title tells it (apart). The same file in two of them is written once. progress
// tells the bytes compared.
func planMerged(ctx context.Context, packages []nup.PackedPackage, progress func(done int64, total int64)) ([]plannedFile, []extractedTitle, error) {
	main := -1
	for i, pkg := range packages {
		if pkg.Source.Kind == nup.KindUpdate || pkg.Source.Kind == nup.KindBase && main < 0 {
			main = i
		}
	}
	places := newExtractPlaces()
	planned, titles := []plannedFile{}, []extractedTitle{}
	for i, pkg := range packages {
		// each title is planned alone first: what fails in its own folder fails merged too
		alone, own, err := planExtract([]nup.PackedPackage{pkg})
		if err != nil {
			return nil, nil, err
		}
		title := own[0]
		alonePath, repeated, clashes := title.folder+"/", map[string]bool{}, map[string]bool{}
		switch {
		case i == main:
			title.folder = mergedFolder
		case pkg.Source.Kind != nup.KindAddon:
			// the game, whose files its update holds as it leaves them
			title.folder, title.within = mergedFolder, true
			titles = append(titles, title)
			continue
		default:
			if repeated, clashes, err = mergeDlc(ctx, places, alone, alonePath, progress); err != nil {
				return nil, nil, err
			}
			title.folder = mergedFolder
		}
		for _, file := range alone {
			name := strings.TrimPrefix(file.path, alonePath)
			file.path = mergedFolder + "/" + name
			if repeated[name] {
				continue
			}
			if clashes[name] {
				title.apart = append(title.apart, name)
				file.path = title.apartFolder() + "/" + name
			}
			if err := places.put(file.path, file.file); err != nil {
				return nil, nil, err
			}
			planned = append(planned, file)
		}
		titles = append(titles, title)
	}
	return planned, titles, nil
}

// mergeDlc tells how the files of a DLC, planned in its own folder (alonePath), go into the merged
// one: the ones that are there already with the same data (repeated), and the ones that cannot go
// there (clashes), by the path they have in the DLC.
func mergeDlc(ctx context.Context, places *extractPlaces, files []plannedFile, alonePath string, progress func(done int64, total int64)) (repeated map[string]bool, clashes map[string]bool, err error) {
	repeated, clashes = map[string]bool{}, map[string]bool{}
	alike, total := []plannedFile{}, int64(0)
	for _, file := range files {
		name := strings.TrimPrefix(file.path, alonePath)
		path := mergedFolder + "/" + name
		if _, taken := places.taken(path); !taken {
			continue
		}
		// only the same name, case included, can be the same file
		if there := places.files[placeKey(path)]; places.paths[placeKey(path)] != path || there.Size != file.file.Size {
			clashes[name] = true
			continue
		}
		alike, total = append(alike, file), total+file.file.Size
	}
	done := int64(0)
	for _, file := range alike {
		name, start := strings.TrimPrefix(file.path, alonePath), done
		same, err := sameData(ctx, places.files[placeKey(mergedFolder+"/"+name)], file.file, func(size int64) {
			done += size
			progress(done, total)
		})
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", file.path, err)
		}
		if same {
			repeated[name] = true
			continue
		}
		// the rest of a file that differs is not read
		clashes[name] = true
		done = start + file.file.Size
		progress(done, total)
	}
	return repeated, clashes, nil
}

// sameData tells whether two files of the same size hold the same data.
func sameData(ctx context.Context, one nup.PackedFile, other nup.PackedFile, read func(size int64)) (bool, error) {
	first, err := one.Open()
	if err != nil {
		return false, err
	}
	defer first.Close()
	second, err := other.Open()
	if err != nil {
		return false, err
	}
	defer second.Close()
	most := min(one.Size, 1<<20)
	a, b := make([]byte, most), make([]byte, most)
	for left := one.Size; left > 0; {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		size := min(left, most)
		if _, err := io.ReadFull(first, a[:size]); err != nil {
			return false, err
		}
		if _, err := io.ReadFull(second, b[:size]); err != nil {
			return false, err
		}
		if !bytes.Equal(a[:size], b[:size]) {
			return false, nil
		}
		left -= size
		read(size)
	}
	return true, ctx.Err()
}

// withLeftOut adds to the titles extracted the ones of the files that were not chosen, for the
// info.txt: the game, its newest update and its DLC, in the order it tells them.
func withLeftOut(titles []extractedTitle, read []*switchfs.ContentMetaAttributes, parts ExtractParts) []extractedTitle {
	if parts.all() {
		return titles
	}
	newest := map[string]*switchfs.ContentMetaAttributes{}
	for _, title := range read {
		id := strings.ToUpper(title.TitleId)
		if old := newest[id]; !parts.takesTitle(title) && (old == nil || title.Version > old.Version) {
			newest[id] = title
		}
	}
	kinds := map[string]byte{"BASE": nup.KindBase, "UPD": nup.KindUpdate, "DLC": nup.KindAddon}
	for id, title := range newest {
		if kind, ok := kinds[title.Type]; ok {
			titles = append(titles, extractedTitle{kind: kind, id: id, version: uint32(title.Version), left: true})
		}
	}
	order := func(title extractedTitle) int {
		return slices.Index([]byte{nup.KindBase, nup.KindUpdate, nup.KindAddon}, title.kind)
	}
	sort.SliceStable(titles, func(i, j int) bool {
		if order(titles[i]) != order(titles[j]) {
			return order(titles[i]) < order(titles[j])
		}
		return titles[i].id < titles[j].id
	})
	return titles
}

// ExtractWeight tells how many times the data of each file of a game is written at most, for the
// room Extract needs: the files of the game go with it and, whole, in the RomFS of its update,
// and only there merged with it. nil when nothing chosen is in them.
func ExtractWeight(files []string, parts ExtractParts) []int {
	times, any := make([]int, len(files)), false
	for i, file := range files {
		if parts.takesOf(file) {
			times[i], any = 1, true
		}
	}
	if !any {
		return nil
	}
	if update, _, _ := EmuContents(files); update > 0 && !parts.NoUpdate {
		// the game is the first of its files
		times[0] = 1
		if !parts.NoGame && !parts.Merged {
			times[0] = 2
		}
	}
	return times
}

// GameDlc are the title IDs of the DLC among the files of a game, each once and in order: an empty
// list without them, not nil, which the page would get as null.
func GameDlc(files []string) []string {
	found := map[string]bool{}
	for _, file := range files {
		titles, _ := ReadTitles(file)
		for _, title := range titles {
			if title.Type == "DLC" {
				found[strings.ToUpper(title.TitleId)] = true
			}
		}
	}
	return append([]string{}, slices.Sorted(maps.Keys(found))...)
}
