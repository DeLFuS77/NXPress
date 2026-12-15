package jobs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DeLFuS77/NXPress/internal/titledb"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/nup"
)

// A NUP made from a dump folder without control data carries no icon: it gets the one of its game
// in titledb, found by its title ID (the one of the game for an update or a DLC), or an image of
// one's own (--nup-icon), made a JPEG of 256×256. A NUP made already without one gets it the same
// way (--fix-nup-icon, and the card of the NUP in the window). With no connection, or a game
// titledb does not know, the NUP is made all the same, without an icon, and the note tells why.

// IconLookup finds the icon of the game of a title ID, as an image of any size.
type IconLookup func(ctx context.Context, id uint64) ([]byte, error)

// ErrNoIcon is told when titledb has no icon of a game.
var ErrNoIcon = errors.New("titledb has no icon of its game")

// errNoLookup is told when titledb is not looked up: the window looks it up when its setting of
// the versions published is on, and the command line then too.
var errNoLookup = errors.New("titledb is not looked up for its icon: turn on “Warn of updates you do not have” in the settings of the window")

var iconLookup atomic.Pointer[IconLookup]

// UseIconLookup gives how the icons of the NUP without one are found, nil for not at all.
func UseIconLookup(lookup IconLookup) {
	if lookup == nil {
		iconLookup.Store(nil)
		return
	}
	iconLookup.Store(&lookup)
}

// lookupIcon finds the icon of a game, by the lookup in use.
func lookupIcon(ctx context.Context, id uint64) ([]byte, error) {
	lookup := iconLookup.Load()
	if lookup == nil {
		return nil, errNoLookup
	}
	return (*lookup)(ctx, id)
}

// OnlineIcons finds the icons in titledb: the list of the icons, kept in folder and downloaded
// again once a week at most (see titledb.RefreshIcons), read once, then each icon downloaded.
func OnlineIcons(folder string, client *http.Client) IconLookup {
	var mutex sync.Mutex
	var icons *titledb.Icons
	var checked time.Time
	return func(ctx context.Context, id uint64) ([]byte, error) {
		mutex.Lock()
		if icons == nil || time.Since(checked) > time.Hour {
			found, err := titledb.RefreshIcons(ctx, folder, client, time.Now())
			if found != nil {
				icons, checked = found, time.Now()
			} else if err != nil {
				mutex.Unlock()
				return nil, fmt.Errorf("titledb cannot be read: %w", err)
			}
		}
		address, ok := icons.URL(id)
		mutex.Unlock()
		if !ok {
			return nil, ErrNoIcon
		}
		data, err := titledb.DownloadIcon(ctx, client, address)
		if err != nil {
			return nil, fmt.Errorf("its icon cannot be downloaded from titledb: %w", err)
		}
		return data, nil
	}
}

// iconOf is the icon a NUP without one takes: the image given (--nup-icon), else the one of its
// game in titledb; made 256×256. It tells where it comes from, and of an image given, its size and
// what was done with it.
func iconOf(ctx context.Context, o Options, id uint64) ([]byte, string, string, error) {
	if o.NoNupIcon {
		return nil, "", "", errors.New("--no-nup-icon was given")
	}
	from := "the icon of its game in titledb"
	var data []byte
	var err error
	given := o.NupIcon != "" || len(o.NupIconImage) > 0
	switch {
	case len(o.NupIconImage) > 0:
		from = o.NupIconFrom
		if from == "" {
			from = "the image given"
		}
		data = o.NupIconImage
	case o.NupIcon != "":
		from = "the image given"
		data, err = readIconFile(o.NupIcon)
	default:
		data, err = lookupIcon(ctx, id)
	}
	if err != nil {
		return nil, "", "", err
	}
	crop := nup.Crop{}
	if given {
		crop = o.NupIconCrop
	}
	icon, err := nup.MakeIconCrop(data, crop)
	if err != nil {
		return nil, "", "", err
	}
	blurry := ""
	if given {
		var size string
		size, blurry = imageSizeNote(data, crop)
		from += size
	}
	return icon, from, blurry, nil
}

// imageSizeNote tells the size of an image given and what was done with it: its square at its
// middle taken, or the part chosen, or the whole of it; and made bigger when what was taken is
// smaller than an icon.
func imageSizeNote(data []byte, crop nup.Crop) (string, string) {
	width, height, err := nup.ImageSize(data)
	if err != nil {
		return "", ""
	}
	switch {
	case crop.Fit:
		size := fmt.Sprintf(" (%d×%d, whole)", width, height)
		if max(width, height) < nup.IconSize {
			return size, "; " + imageSmall
		}
		return size, ""
	case crop.Size >= 1:
		side := min(int(crop.Size+0.5), width, height)
		size := fmt.Sprintf(" (%d×%d, the part of %d×%d chosen)", width, height, side, side)
		if side < nup.IconSize {
			return size, "; " + imageSmall
		}
		return size, ""
	}
	side := min(width, height)
	size := fmt.Sprintf(" (%d×%d, square already)", width, height)
	if width != height {
		size = fmt.Sprintf(" (%d×%d, its square of %d×%d at its middle)", width, height, side, side)
	}
	if side < nup.IconSize {
		return size, "; " + imageSmall
	}
	return size, ""
}

// imageSmall is said of an image given smaller than an icon.
const imageSmall = "it is smaller than 256×256, so it was made bigger and may look blurry"

// readIconFile reads an image of one's own, of the size an icon can be made from.
func readIconFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > nup.MaxIconFile {
		return nil, errors.New("the image is too big to be an icon")
	}
	return os.ReadFile(path)
}

// packIcon is the icon a dump folder without one gives its NUP, or the image chosen for it in
// Combine, which replaces its own (cover), and the note that tells of it.
func packIcon(ctx context.Context, dir string, o Options) (icon []byte, cover bool, note string) {
	summary, err := readDump(dir)
	if err != nil {
		return nil, false, ""
	}
	main := summary.sources[appSource(summary.sources)]
	if o.NoNupIcon {
		return nil, false, ""
	}
	chosen := chosenIcon(o.NupIcons, dir)
	// an image chosen in Combine is used even where the folder has an icon of its own, which it
	// replaces (the caller makes it the cover); else the icon of the folder stays
	own := nup.ControlIcon(main.Control) != nil
	if chosen == "" && own {
		return nil, false, ""
	}
	if chosen != "" {
		o.NupIcon, o.NupIconImage, o.NupIconCrop = chosen, nil, chosenCrop(o.NupIconCrops, dir)
	}
	icon, from, blurry, err := iconOf(ctx, o, main.TitleID)
	if err != nil {
		return nil, false, noIconNote(err)
	}
	if own {
		return icon, true, "it carries " + from + " instead of the icon of its folder, 256×256" + blurry
	}
	return icon, chosen != "", "its folder has no icon: it carries " + from + ", 256×256" + blurry
}

// chosenIcon is the image chosen in Combine for a dump folder, found by its path as the window
// gives it or cleaned, "" when none was chosen for it.
func chosenIcon(chosen map[string]string, dir string) string {
	if image := chosen[dir]; image != "" {
		return image
	}
	clean := filepath.Clean(dir)
	for folder, image := range chosen {
		if filepath.Clean(folder) == clean {
			return image
		}
	}
	return ""
}

// chosenCrop is the part of its image chosen in Combine for a dump folder, found as chosenIcon
// finds the image; none: the square at its middle.
func chosenCrop(crops map[string]nup.Crop, dir string) nup.Crop {
	if crop, ok := crops[dir]; ok {
		return crop
	}
	clean := filepath.Clean(dir)
	for folder, crop := range crops {
		if filepath.Clean(folder) == clean {
			return crop
		}
	}
	return nup.Crop{}
}

// appSource is the package of a dump folder that carries the icon of the game, as nup.Pack picks
// it: the game, else the first.
func appSource(sources []nup.Source) int {
	for i, source := range sources {
		if source.Kind == nup.KindBase {
			return i
		}
	}
	return 0
}

// noIconNote tells why a NUP has no icon.
func noIconNote(err error) string {
	return "it has no icon: " + err.Error() + "; one can be given with --nup-icon, or from its card in the window"
}

// FixNupIcon gives a NUP without an icon the one of its game in titledb, or the image given
// (--nup-icon); a NUP that carries one is skipped.
func FixNupIcon(ctx context.Context, path string, o Options) (string, error) {
	container, err := nup.Open(path)
	if err != nil {
		return "", err
	}
	if container.Icon() != nil && !o.ReplaceNupIcon {
		return "", Skipped(hasIcon)
	}
	if o.ReplaceNupIcon && container.GameIcons() {
		return "", nup.ErrGameIcons
	}
	pkg := container.Packages[container.IconPackage()]
	icon, from, blurry, err := iconOf(ctx, o, pkg.TitleID)
	if err != nil {
		return "", err
	}
	setIcon := nup.SetIcon
	if o.ReplaceNupIcon {
		setIcon = nup.ReplaceIcon
	}
	set, err := setIcon(path, icon)
	switch {
	case err != nil:
		return "", err
	case !set:
		return "", Skipped(hasIcon)
	}
	return "it carries " + from + " now, 256×256: the files of the game as they were" + blurry, nil
}

// hasIcon is why --fix-nup-icon leaves a NUP as it is.
const hasIcon = "it carries an icon already: it is kept"
