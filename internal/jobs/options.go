package jobs

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/DeLFuS77/NXPress/internal/dat"
	"github.com/DeLFuS77/NXPress/internal/titledb"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/nup"

	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// Options are what the command line asks for. The options of nsz work the same, so NXPress
// can take its place in scripts and in the tools that call it; a few of them have no use
// here and are accepted without effect.
type Options struct {
	Compress   bool
	Decompress bool
	Verify     bool
	Info       bool
	Convert    bool
	// with Convert, NSP and NSZ into XCI and XCZ (#127)
	ToCard     bool
	Recompress bool
	Trim       bool
	Estimate   bool
	Measure    bool
	Fat32      bool
	Template   string
	Watch      bool
	// the files in the folders inside the folders given too (the command line takes only the
	// ones of the folders given, as nsz)
	Recursive bool
	NoCache   bool
	// --rename leaves the files whose name has their title ID
	KeepNamed bool
	// --pack-games leaves out the games with these title IDs, in capitals (from the window)
	SkipGames map[string]bool
	// what -V checks: "full" (every NCA by its hashes, the default), "signature" (the header
	// of every NCA signed by Nintendo) or "both"
	VerifyLevel string
	Levels      bool
	Split       bool
	Pack        string
	PackGames   bool
	// --pack-one: the files given in one pack named by packName, next to the first file or in -o
	PackOne bool
	// --pack-nup and --pack-nx: of the NSP, NSZ, XCI and XCZ files given, a NUP (a .nx with
	// PackNx) per game for emulators and nx2-flow, with its newest update and its DLC
	PackEmu  bool
	PackName string
	// --optimize (experimental): each game given with its newest update into one NSP that takes the
	// least room installed (an NSZ with -C), see internal/optimize
	Optimize bool
	// --rebuild: each package given written again as a clean NSP (an NSZ with -C), its data as it
	// is, see internal/optimize and docs/rebuild.md
	Rebuild bool
	// --extract: the ExeFS and the RomFS of each game given, of its newest update and of its DLC
	// in a folder of its own
	Extract bool
	// --extract-only and --extract-merged: what of each game is extracted, and all of it in one
	// folder
	ExtractParts ExtractParts
	// --nup: each dump folder given (base, updates and dlc, as OunceCake writes them) packed into
	// a NUP, next to it or in -o
	Nup bool
	// --to-nx: each dump folder or NUP given packed into a .nx, next to it or in -o
	ToNx bool
	// Combine in the window: the dump folders and NUP files given packed into .nx files, and the
	// .nx files left as they are; without it, into NUP files, and the .nx files into NUP files too
	PackNx bool
	// --fix-nup-meta: the metadata of each NUP given whose types are counted from 0 written again
	// with them where the format puts them, for Eglantine and Lichii
	FixNupMeta bool
	// --fix-nup-icon: each NUP given without an icon given the one of its game in titledb, or the
	// image of --nup-icon
	FixNupIcon bool
	// --nup-icon: the image (PNG, JPEG, WEBP or BMP) a NUP without an icon takes, made 256×256, instead
	// of the one of titledb; --no-nup-icon: titledb not looked up, the NUP left without one
	NupIcon   string
	NoNupIcon bool
	// an image a NUP takes from the window, found in the eShop or pasted (#102), and where it comes
	// from, for the note; with ReplaceNupIcon, a NUP that carries an icon given already has it
	// changed (#103)
	NupIconImage   []byte
	NupIconFrom    string
	ReplaceNupIcon bool
	// the image chosen in Combine for each dump folder, by its path: its NUP takes it instead of
	// the one of titledb, when the folder carries no icon of its own
	NupIcons map[string]string
	// the part of the image given chosen in the window for the icon, and the one chosen in Combine
	// for each dump folder; none: the square at its middle
	NupIconCrop  nup.Crop
	NupIconCrops map[string]nup.Crop
	// the files and folders dropped or chosen in the window, the files of its list came from: a
	// pack of the files of a folder given goes next to it (#45)
	Origins []string
	Level   int
	// whether -l was given: the files of a NUP take zstd at level 3 unless it was
	LevelGiven bool
	Block      bool
	// --no-long: the zstd stream keeps the window of its level (8 MiB) instead of the long one of
	// 128 MiB, for an installer that cannot take it
	ShortWindow bool
	LowPriority bool
	Sparse      bool // experimental, NXPress only: base games in sparse storage (NCZSECT2)
	Archive     bool // experimental, NXPress only: the LZ4 blocks of Nintendo kept decompressed (NCZSECT3)
	// with -C or --recompress and without the extra compression: the update of a game in sparse
	// storage given with it is left as it is too, so the two stay together
	SkipSparseUpdates bool
	// --skip-dlc: with -C or --recompress, a file of DLC only is left as it is
	SkipDlc bool
	// --skip-modified: with -C or --recompress, a file with NCA a tool changed (they don't match
	// their names) is left as it is, told in orange (#171); without it, it is compressed and told
	SkipModified bool
	// --move-skipped: with -C or --recompress, the files left as they are (the games in sparse storage, their
	// updates with SkipSparseUpdates, the DLC with SkipDlc) are moved into this folder as their
	// turn comes in the work
	MoveSkipped string
	Threads     int
	Multi       int
	Output      string
	Overwrite   bool
	RmSource    bool
	// -m given: with TotalThreads and without it, the files at once are left to the total
	MultiGiven bool
	// --total-threads: the threads of the whole work, which NXPress shares among the files at
	// work by itself (0: each file takes Threads); Multi is then the most files at once, 0 to
	// leave them to the total (see sharing)
	TotalThreads int
	// --biggest-first: the files waiting start biggest first, so a big one does not end the work
	// alone
	BiggestFirst bool
	// --trash: the originals RmSource and RmDumps take away go to the recycle bin instead of being
	// deleted for good; where there is none they stay, or go for good with TrashDelete, which the
	// window asks for (the command line never asks)
	Trash       bool
	TrashDelete bool
	// --par2: recovery data for percent of each new file, in a .par2 next to it; --repair: Verify
	// rebuilds a damaged file with its .par2
	Par2   int
	Repair bool
	// the template the NUP of a dump folder is named by, in Combine; none: NupName
	NupTemplate string
	RmDumps     bool // with RmSource, the dump folders whose NUP is checked go too
	// what Split takes out of each NUP, by its path; a NUP not named: all of it
	SplitParts map[string]SplitParts
	// --nup-zstd-big: the files of a NUP over 256 MiB compressed too. Without it they are stored as
	// they are, as the packers of Eglantine and Lichii store them: these emulators decompress a big
	// file whole into a temporary file each time a game starts to read it
	NupZstdBig bool
	Keys       string
	Dat        string
	datFile    *dat.Dat
	Minimal    bool
	Machine    bool
	Version    bool
	Help       bool
	Files      []string
	// the options of nsz accepted without effect, told once
	Ignored []string
	// what the options given do not do together, told once
	Notes []string
	// the versions published of each game, which -i tells beside each title, when they are kept
	Versions *titledb.Versions
}

const (
	DefaultLevel = 18
	MaxLevel     = 19
)

// optionName is an option of the command line: its name (--verify, or -C for the two that
// have only a letter), its letter (0 for none), whether it takes a value, and whether nsz has
// it too.
type optionName struct {
	name   string
	letter byte
	value  bool
	nsz    bool
}

// every option: what each does is in flag and set
var optionNames = []optionName{
	{"-C", 'C', false, true}, {"-D", 'D', false, true},
	{"--verify", 'V', false, true}, {"--quick-verify", 'Q', false, true}, {"--verify-level", 0, true, false},
	{"--no-cache", 0, false, false}, {"--dat", 0, true, false},
	{"--level", 'l', true, true}, {"--block", 'B', false, true}, {"--solid", 'S', false, true},
	{"--extra", 0, false, false}, {"--sparse", 0, false, false}, {"--archive", 0, false, false},
	{"--skip-sparse-updates", 0, false, false}, {"--skip-dlc", 0, false, false}, {"--skip-modified", 0, false, false}, {"--move-skipped", 0, true, false},
	{"--no-long", 0, false, false},
	{"--threads", 't', true, true}, {"--low-priority", 0, false, false}, {"--multi", 'm', true, true},
	{"--total-threads", 0, true, false}, {"--biggest-first", 0, false, false},
	{"--output", 'o', true, true}, {"--watch", 0, false, false}, {"--recursive", 0, false, false},
	{"--overwrite", 'w', false, true},
	{"--rm-source", 0, false, true}, {"--trash", 0, false, false}, {"--par2", 0, true, false}, {"--repair", 0, false, false}, {"--rm-dumps", 0, false, false}, {"--nup-zstd-big", 0, false, false}, {"--info", 'i', false, true}, {"--estimate", 0, false, false},
	{"--levels", 0, false, false}, {"--measure", 0, false, false}, {"--keys", 0, true, true},
	{"--minimal-output", 0, false, true}, {"--machine-readable", 0, false, true},
	{"--version", 0, false, false}, {"--help", 'h', false, true},
	{"--convert", 0, false, false}, {"--to-xci", 0, false, false}, {"--recompress", 0, false, false}, {"--trim", 0, false, false},
	{"--fat32", 0, false, false}, {"--rename", 0, true, false}, {"--keep-named", 0, false, false},
	{"--split", 0, false, false}, {"--pack", 0, true, false}, {"--pack-games", 0, false, false},
	{"--pack-one", 0, false, false}, {"--pack-nup", 0, false, false}, {"--pack-nx", 0, false, false}, {"--optimize", 0, false, false}, {"--rebuild", 0, false, false}, {"--extract", 0, false, false}, {"--extract-only", 0, true, false}, {"--extract-merged", 0, false, false}, {"--pack-name", 0, true, false}, {"--nup", 0, false, false}, {"--to-nx", 0, false, false}, {"--fix-nup-meta", 0, false, false},
	{"--fix-nup-icon", 0, false, false}, {"--nup-icon", 0, true, false}, {"--no-nup-icon", 0, false, false},
	// the ones of nsz that NXPress accepts and has no use for
	{"--long", 'L', false, true}, {"--keep", 'K', false, true}, {"--fix-padding", 'F', false, true},
	{"--alwaysParseCnmt", 'P', false, true}, {"--rm-old-version", 'r', false, true},
	{"--bs", 's', true, true}, {"--depth", 0, true, true},
}

// the options of nsz that NXPress accepts and has no use for
var noEffect = map[string]bool{
	"--keep": true, "--fix-padding": true, "--alwaysParseCnmt": true, "--rm-old-version": true, "--bs": true, "--depth": true,
}

// ParseOptions reads the command line as argparse reads the one of nsz: letters together
// (-CV), a value after its option, after "=" or right after its letter (-l18, -oDIR), and a
// long option by the start of its name when only one begins so (--lev).
func ParseOptions(args []string) (Options, error) {
	o := Options{Level: DefaultLevel, Threads: 0, Multi: 1}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			o.Files = append(o.Files, args[i+1:]...)
			break
		}
		if !isOption(arg) {
			o.Files = append(o.Files, arg)
			continue
		}
		// the value of an option given apart: the next argument, unless it is an option itself
		next := func() (string, bool) {
			if i+1 < len(args) && !isOption(args[i+1]) {
				i++
				return args[i], true
			}
			return "", false
		}
		if strings.HasPrefix(arg, "--") {
			typed, value, hasValue := strings.Cut(arg, "=")
			option, err := longOption(typed)
			if err != nil {
				return o, err
			}
			if !option.value {
				if hasValue {
					return o, fmt.Errorf("%s takes no value", option.name)
				}
				o.flag(option)
				continue
			}
			if !hasValue {
				value, hasValue = next()
			}
			if err := o.set(option, option.name, value, hasValue); err != nil {
				return o, err
			}
			continue
		}
		// letters together; one that takes a value takes the rest of the argument, or the next
		for j := 1; j < len(arg); j++ {
			option, ok := letterOption(arg[j])
			if !ok {
				if j == 1 {
					return o, fmt.Errorf("unknown option %s (see nxpress --help)", arg)
				}
				letter, _ := utf8.DecodeRuneInString(arg[j:])
				return o, fmt.Errorf("unknown option -%c (see nxpress --help)", letter)
			}
			told := "-" + arg[j:j+1]
			if !option.value {
				if j+1 < len(arg) && arg[j+1] == '=' {
					return o, fmt.Errorf("%s takes no value", told)
				}
				o.flag(option)
				continue
			}
			value, hasValue := strings.TrimPrefix(arg[j+1:], "="), j+1 < len(arg)
			if !hasValue {
				value, hasValue = next()
			}
			if err := o.set(option, told, value, hasValue); err != nil {
				return o, err
			}
			break
		}
	}
	return o, nil
}

// longOption is the option a long name stands for: the one of that name, or the only one whose
// name begins so. When several do, the one of nsz is taken if only one of them is, so a script
// written for nsz works the same: --lev is --level there, and here too beside --levels.
func longOption(typed string) (optionName, error) {
	found := []optionName{}
	for _, option := range optionNames {
		if option.name == typed {
			return option, nil
		}
		if strings.HasPrefix(option.name, "--") && strings.HasPrefix(option.name, typed) {
			found = append(found, option)
		}
	}
	if len(found) > 1 {
		names := []string{}
		ofNsz := []optionName{}
		for _, option := range found {
			names = append(names, option.name)
			if option.nsz {
				ofNsz = append(ofNsz, option)
			}
		}
		if len(ofNsz) == 1 {
			return ofNsz[0], nil
		}
		return optionName{}, fmt.Errorf("ambiguous option %s: it could be %s", typed, strings.Join(names, ", "))
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return optionName{}, fmt.Errorf("unknown option %s (see nxpress --help)", typed)
}

// letterOption is the option of a letter: -V is --verify.
func letterOption(letter byte) (optionName, bool) {
	for _, option := range optionNames {
		if option.letter == letter {
			return option, true
		}
	}
	return optionName{}, false
}

// negativeNumber finds what argparse takes for a negative number, a value and not an option:
// -1, -.5
var negativeNumber = regexp.MustCompile(`^-\d+$|^-\d*\.\d+$`)

// isOption tells whether an argument is an option, which cannot be the value of the one before
// it: "-" alone is a file, and a negative number a value (-t -1).
func isOption(arg string) bool {
	return strings.HasPrefix(arg, "-") && arg != "-" && !negativeNumber.MatchString(arg)
}

// flag turns on an option without a value.
func (o *Options) flag(option optionName) {
	switch option.name {
	case "-C":
		o.Compress = true
	case "-D":
		o.Decompress = true
	case "--verify", "--quick-verify":
		o.Verify = true
	case "--block":
		o.Block = true
	case "--extra":
		o.Sparse, o.Archive = true, true
	case "--no-long":
		o.ShortWindow = true
	case "--long":
		// nsz's long distance mode: NXPress compresses so by default
		o.ShortWindow = false
	case "--sparse":
		o.Sparse = true
	case "--skip-sparse-updates":
		o.SkipSparseUpdates = true
	case "--skip-dlc":
		o.SkipDlc = true
	case "--skip-modified":
		o.SkipModified = true
	case "--archive":
		o.Archive = true
	case "--low-priority":
		o.LowPriority = true
	case "--biggest-first":
		o.BiggestFirst = true
	case "--solid":
		o.Block = false
	case "--overwrite":
		o.Overwrite = true
	case "--rm-source":
		o.RmSource = true
	case "--trash":
		o.Trash = true
	case "--repair":
		o.Repair = true
	case "--rm-dumps":
		o.RmDumps = true
	case "--nup-zstd-big":
		o.NupZstdBig = true
	case "--info":
		o.Info = true
	case "--convert":
		o.Convert = true
	case "--to-xci":
		o.ToCard = true
	case "--recompress":
		o.Recompress = true
	case "--trim":
		o.Trim = true
	case "--estimate":
		o.Estimate = true
	case "--measure":
		o.Measure = true
	case "--fat32":
		o.Fat32 = true
	case "--watch":
		o.Watch = true
	case "--recursive":
		o.Recursive = true
	case "--no-cache":
		o.NoCache = true
	case "--keep-named":
		o.KeepNamed = true
	case "--levels":
		o.Levels = true
	case "--split":
		o.Split = true
	case "--pack-games":
		o.PackGames = true
	case "--pack-one":
		o.PackOne = true
	case "--pack-nup":
		o.PackEmu = true
	case "--pack-nx":
		o.PackEmu, o.PackNx = true, true
	case "--optimize":
		o.Optimize = true
	case "--rebuild":
		o.Rebuild = true
	case "--extract":
		o.Extract = true
	case "--extract-merged":
		o.ExtractParts.Merged = true
	case "--nup":
		o.Nup = true
	case "--to-nx":
		o.ToNx = true
	case "--fix-nup-meta":
		o.FixNupMeta = true
	case "--fix-nup-icon":
		o.FixNupIcon = true
	case "--no-nup-icon":
		o.NoNupIcon = true
	case "--minimal-output":
		o.Minimal = true
	case "--machine-readable":
		o.Machine = true
	case "--version":
		o.Version = true
	case "--help":
		o.Help = true
	default:
		if noEffect[option.name] {
			o.Ignored = append(o.Ignored, option.name)
		}
	}
}

// set gives an option its value; told is the option as it was given. Without one, -o puts the
// new files next to their originals, as in nsz, and the other options need theirs.
func (o *Options) set(option optionName, told string, value string, hasValue bool) error {
	if !hasValue {
		if option.name == "--output" {
			o.Output = ""
			return nil
		}
		return fmt.Errorf("%s needs a value", told)
	}
	number := func(min int) (int, error) {
		n, err := strconv.Atoi(value)
		if err != nil || n < min {
			return 0, fmt.Errorf("%s needs a number, not %q", told, value)
		}
		return n, nil
	}
	var err error
	switch option.name {
	case "--level":
		o.Level, err = number(1)
		o.LevelGiven = true
	case "--threads":
		// nsz takes a number below 1 as "choose for me"
		if n, convErr := strconv.Atoi(value); convErr == nil && n < 1 {
			o.Threads = 0
			return nil
		}
		o.Threads, err = number(1)
	case "--multi":
		o.Multi, err = number(1)
		o.MultiGiven = true
	case "--total-threads":
		o.TotalThreads, err = number(0)
	case "--output":
		o.Output = value
	case "--keys":
		o.Keys = value
	case "--move-skipped":
		o.MoveSkipped = value
	case "--par2":
		o.Par2, err = number(1)
		if err == nil && o.Par2 > 100 {
			err = fmt.Errorf("%s takes a percentage from 1 to 100", told)
		}
	case "--dat":
		o.Dat = value
	case "--rename":
		o.Template = value
	case "--pack":
		o.Pack = value
	case "--extract-only":
		return o.ExtractParts.only(value)
	case "--pack-name":
		o.PackName = value
	case "--nup-icon":
		o.NupIcon = value
	case "--verify-level":
		// hash was named full before 1.4.0, which scripts may still give (#42)
		if value == "hash" {
			value = "full"
		}
		if value != "full" && value != "signature" && value != "both" {
			return errors.New("--verify-level is hash, signature or both")
		}
		o.VerifyLevel = value
	default:
		if noEffect[option.name] {
			o.Ignored = append(o.Ignored, option.name)
		}
	}
	return err
}

// DefaultThreads are the threads of each file when none are asked: the usable processors,
// shared among the files worked on at once. The zstd library in C compresses one file on all
// of them (24 threads compressed 38 % faster than 12 on a processor of 24); the memory sets
// fewer when it is short (switchfs.LimitThreads).
func DefaultThreads(files int) int {
	return max(1, switchfs.UsableProcessors()/max(1, files))
}

// lz4Threads are the threads each file takes for the LZ4 blocks of the extra compression, checked
// while it is compressed and made again when it is decompressed or verified: its threads, and
// never more than its share of the usable processors among the files worked on at once. In the
// window the threads of each file are not shared among the files at once by themselves, and two
// files at once, each with every processor for its LZ4 blocks besides the threads of zstd, left
// the computer slow to answer (#70).
func lz4Threads(o Options) int {
	share := DefaultThreads(o.Multi)
	if o.Threads >= 1 && o.Threads < share {
		return o.Threads
	}
	return share
}

// ErrOutputModes is told when both outputs for other programs are asked, as nsz tells it.
var ErrOutputModes = errors.New("--minimal-output and --machine-readable cannot be used together")

// Check tells an impossible request, and settles the values left to choose.
func (o *Options) Check() error {
	if o.Minimal && o.Machine {
		return ErrOutputModes
	}
	actions := 0
	// -C with --optimize or --rebuild makes its files NSZ: one action
	for _, on := range []bool{o.Compress && !o.Optimize && !o.Rebuild, o.Optimize, o.Rebuild, o.Extract, o.Decompress, o.Convert, o.Recompress, o.Trim, o.Estimate, o.Measure, o.Fat32, o.Template != "", o.Split, o.Pack != "", o.PackGames, o.PackOne, o.PackEmu, o.Info, o.Nup, o.ToNx, o.FixNupMeta, o.FixNupIcon} {
		if on {
			actions++
		}
	}
	if actions > 1 {
		return errors.New("choose one of -C, -D, -i, --convert, --recompress, --trim, --estimate, --measure, --fat32, --rename, --split, --pack, --pack-one, --pack-games, --pack-nup, --pack-nx, --optimize, --rebuild, --extract, --nup, --to-nx, --fix-nup-meta and --fix-nup-icon")
	}
	// a watch would look for new files a pack does not take, without end
	if o.Watch && (o.Pack != "" || o.PackGames || o.PackOne || o.PackEmu || o.Nup || o.ToNx || o.Optimize || o.Extract) {
		return errors.New("--watch does not go with --pack, --pack-one, --pack-games, --pack-nup, --pack-nx, --optimize, --extract, --nup or --to-nx: they take the files given at once")
	}
	// the files of a game do not make its NSP or XCI again
	if o.Extract && o.RmSource {
		return errors.New("--rm-source does not go with --extract: the folder of a game does not make its NSP or XCI again")
	}
	if o.Extract {
		if err := o.ExtractParts.check(); err != nil {
			return err
		}
	}
	// the originals are what a game is optimized again from, with a newer update
	if o.Optimize && o.RmSource {
		return errors.New("--rm-source does not go with --optimize: keep the game and its update, an optimized game is optimized again from them when a newer update comes")
	}
	// the original is kept until the rebuilt package is known to install
	if o.Rebuild && o.RmSource {
		return errors.New("--rm-source does not go with --rebuild: keep the original until the rebuilt package installs")
	}
	if o.Rebuild && (o.Sparse || o.Archive) {
		return errors.New("--extra does not go with --rebuild: the data of a rebuilt package stays as it is")
	}
	if o.Optimize && (o.Sparse || o.Archive) {
		return errors.New("--extra does not go with --optimize: installers read an optimized NSZ as it is")
	}
	if o.Dat != "" && actions > 0 {
		return errors.New("--dat goes with -V: it tells whether the files checked are dumps a DAT lists")
	}
	if o.Dat != "" {
		o.Verify = true
	}
	if actions == 0 && !o.Verify {
		return errors.New("nothing to do: use -C to compress, -D to decompress or -V to check (see nxpress --help)")
	}
	if len(o.Files) == 0 {
		return errors.New("no file or folder given")
	}
	if o.Level > MaxLevel {
		o.Notes = append(o.Notes, fmt.Sprintf("-l %d: levels above %d make a zstd window larger than the 8 MiB installers decompress with, so %d is used", o.Level, MaxLevel, MaxLevel))
		o.Level = MaxLevel
	}
	// an option that does nothing with the others is told, not passed over
	if o.Levels && !o.Estimate {
		o.Notes = append(o.Notes, "--levels has no effect without --estimate")
	}
	if o.KeepNamed && o.Template == "" {
		o.Notes = append(o.Notes, "--keep-named has no effect without --rename")
	}
	if o.PackName != "" && !o.PackGames && !o.PackOne && !o.PackEmu && !o.Optimize && !o.Extract {
		o.Notes = append(o.Notes, "--pack-name has no effect without --pack-games, --pack-one, --pack-nup, --pack-nx, --optimize or --extract")
	}
	if !o.ExtractParts.all() && !o.Extract {
		o.Notes = append(o.Notes, "--extract-only has no effect without --extract")
	}
	if o.ExtractParts.Merged && !o.Extract {
		o.Notes = append(o.Notes, "--extract-merged has no effect without --extract")
	}
	if o.Par2 > 0 && !recoveryActions[o.Action()] {
		o.Notes = append(o.Notes, "--par2 has no effect without a work that writes new files")
	}
	if o.Repair && o.Action() != "verify" {
		o.Notes = append(o.Notes, "--repair has no effect without -V")
	}
	if o.RmDumps && !o.RmSource {
		o.Notes = append(o.Notes, "--rm-dumps has no effect without --rm-source")
	}
	if o.Trash && !o.RmSource {
		o.Notes = append(o.Notes, "--trash has no effect without --rm-source")
	}
	if o.ToCard && !o.Convert {
		o.Notes = append(o.Notes, "--to-xci has no effect without --convert")
	}
	if o.RmDumps && !o.Nup && o.Pack == "" && !o.PackGames && !o.PackOne {
		o.Notes = append(o.Notes, "--rm-dumps has no effect without --nup")
	}
	if o.NupZstdBig && !o.Nup && !o.PackEmu {
		o.Notes = append(o.Notes, "--nup-zstd-big has no effect without --nup")
	}
	if (o.NupIcon != "" || o.NoNupIcon) && !o.Nup && !o.FixNupIcon {
		o.Notes = append(o.Notes, "--nup-icon and --no-nup-icon have no effect without --nup or --fix-nup-icon")
	}
	if o.NupIcon != "" && o.NoNupIcon {
		return errors.New("--nup-icon and --no-nup-icon cannot be used together")
	}
	// what is left as it is is told before a compression starts; an optimized game leaves its DLC
	// as they are already
	if o.SkipDlc && ((!o.Compress && !o.Recompress) || o.Optimize || o.Rebuild) {
		o.Notes = append(o.Notes, "--skip-dlc has no effect without -C or --recompress, nor with --optimize or --rebuild")
	}
	if o.SkipModified && ((!o.Compress && !o.Recompress) || o.Optimize || o.Rebuild) {
		o.Notes = append(o.Notes, "--skip-modified has no effect without -C or --recompress, nor with --optimize or --rebuild")
	}
	if o.MoveSkipped != "" && ((!o.Compress && !o.Recompress) || o.Optimize || o.Rebuild) {
		o.Notes = append(o.Notes, "--move-skipped has no effect without -C or --recompress, nor with --optimize or --rebuild")
	}
	if (o.Sparse || o.Archive) && !o.Optimize && !o.Compress && !o.Recompress && !o.Estimate {
		o.Notes = append(o.Notes, "--extra, --sparse and --archive have no effect without -C or --recompress")
	}
	// these write no file
	for _, action := range []struct {
		on   bool
		name string
	}{{o.Template != "", "--rename"}, {o.Info, "-i"}, {o.Estimate, "--estimate"}, {actions == 0, "-V"}} {
		if o.Output != "" && action.on {
			o.Notes = append(o.Notes, "-o has no effect with "+action.name)
		}
	}
	// with a total of threads, the files at once are the most at work, left to the total
	// without -m, and each file takes its share instead of -t
	if o.TotalThreads > 0 {
		if !o.MultiGiven {
			o.Multi = 0
		}
		if o.Threads > 0 {
			o.Notes = append(o.Notes, "-t has no effect with --total-threads: each file takes its share of the total")
		}
		if o.Measure {
			o.Notes = append(o.Notes, "--total-threads has no effect with --measure")
		}
	}
	if o.Threads == 0 {
		o.Threads = DefaultThreads(o.Multi)
	}
	return nil
}

const Usage = `NXPress %s, compresses and decompresses Nintendo Switch NSP and XCI files (NSZ and XCZ)

Usage: nxpress [options] file or folder...

  -C                  compress NSP and XCI files to NSZ and XCZ
  -D                  decompress NSZ and XCZ files to NSP and XCI, and turn NUP files into
                      folders
  -V, --verify        check files: with -C or -D it is always done, alone it checks the
                      files given (NSP, NSZ, XCI, XCZ, and NUP: the SHA-256 of each of its
                      files, without keys) and the dump folders given; the code modules of
                      a NUP or a dump folder are read by their headers, which tell a dump
                      that lost bytes of its code
  -Q, --quick-verify  the same as -V
  --verify-level L    what -V checks: hash (every NCA by its hashes, the default; full is
                      the same), signature (the header of every NCA signed by Nintendo, in
                      seconds: a tool that rewrote an NCA leaves it unsigned, and the file
                      is told MODIFIED, not FAILED) or both
  --no-cache          with -V, check every file again, also the ones checked before and not
                      changed since (NXPress remembers them, and every file it writes)
  --dat FILE          with -V, tell whether each file is a dump the DAT lists (the XML of
                      Logiqx, as No-Intro publishes them), by its size and hashes
  -l, --level N       compression level, 1 to 19 (default 18)
  -B, --block         block compression (always for XCZ): emulators that read NSZ run it
                      as it is; every installer takes it but Awoo
  -S, --solid         solid compression (the default for NSZ): the smallest, and every
                      installer takes it
  --no-long           solid compression with the window of the level (8 MiB) instead of the
                      long window of 128 MiB with long distance matching, the default, which
                      makes some games 5 to 17 %% smaller (tried with DBI)
  --extra             experimental, extra compression that only NXPress reads: base games
                      in sparse storage (NCZSECT2, docs/ncz-sparse.md) and the LZ4 blocks
                      Nintendo compressed inside games and updates, kept decompressed and
                      made again byte for byte (NCZSECT3, docs/lz4-archive.md). Each file
                      gets what it needs; one that needs neither stays a plain NSZ. Installers
                      do not read the rest yet: decompress such a file with NXPress to install
                      it. --sparse and --archive turn on one half each
  --skip-sparse-updates  with -C or --recompress and without --extra, a base game in sparse
                      storage is left as it is, and so is its update among the files
                      given: the two stay together
  --skip-dlc          with -C or --recompress, leave the DLC as they are (a file that
                      holds DLC only)
  --skip-modified     with -C or --recompress, leave as it is a file with NCA a tool
                      changed (they don't match their names; installers that check them
                      report them as damaged). Without it, it is compressed and told MODIFIED
  --move-skipped DIR  with -C or --recompress, move what is left as it is into DIR as its
                      turn comes: the base games in sparse storage (without --extra), their
                      updates with --skip-sparse-updates and the DLC with --skip-dlc. A file
                      keeps its name and never replaces one there (it stays where it is
                      then); on another drive it is copied, read back and compared before
                      the original goes
  -t, --threads N     threads per file (default: every processor but an eighth, shared among
                      the files of -m; fewer when the memory is short; --measure tells the
                      fastest)
  --low-priority      run below the normal priority of the processor, so the computer stays
                      responsive while NXPress works
  -m, --multi N       files at once (default 1)
  --total-threads N   the threads of the whole work, which NXPress shares among the files
                      at work by itself instead of giving each the same: a file that starts
                      takes a share of the threads free by its size, never more than its
                      compression keeps busy, and the threads of a file that ends go to the
                      files that start next. -m is then the most files at once (without it,
                      one for every 3 threads) and -t has no effect; fewer threads when the
                      memory is short
  --biggest-first     start the biggest files first, so a big one is not left to end the
                      work alone
  -o, --output [DIR]  folder of the new files (default, and -o alone: next to each file)
  --recursive         take the files in the folders inside the folders given too, and in
                      theirs (without it, only the files of the folders given, as nsz)
  --watch             keep looking at the folders given and work on each new file once it
                      is copied, until Ctrl+C
  -w, --overwrite     replace a file that is already there
  --rm-source         delete each original once its new file is checked
  --trash             with --rm-source, send the originals to the recycle bin instead of
                      deleting them (and the dump folders of --rm-dumps, each one whole);
                      where there is none (a network folder, some USB drives), or one does
                      not fit in it, the original stays and a note says why
  --par2 PERCENT      write recovery data next to each new file, "<name>.par2" (PAR 2.0):
                      it rebuilds damaged parts of the file up to PERCENT of it
  --repair            with -V, rebuild a damaged file with its .par2, then check it again
  --rm-dumps          with --rm-source, delete each dump folder too once its NUP is read
                      back and checked: the files the NUP holds, then the folders left
                      empty; a file it does not hold, or one changed since, stays
  -i, --info          show the titles a file holds; of a NUP, each package (game, update,
                      DLC) with its files and their size, without keys
  --fix-nup-meta      write again the metadata of each NUP given whose types are counted
                      from 0, as a build of the packer of the format wrote them, with them
                      where the format puts them, as Eglantine and Lichii read them: only
                      those numbers change, in the NUP itself, checked after
  --nup               pack each dump folder given (base, updates and dlc, or exefs and
                      romfs, as OunceCake writes them) into a NUP, next to it or in -o:
                      each file with zstd (level 3, or -l) or as it is when zstd does not
                      make it smaller, files with the same data kept once, the NUP checked
                      whole before it gets its name; no keys needed. -D turns a NUP back
                      into a folder, each file checked by its SHA-256. A .nx given is
                      packed into a NUP too
  --to-nx             pack each dump folder or NUP given into a .nx (NXFormat), next to it or
                      in -o: each update complete, files cut in blocks stored once, zstd
                      (level 3, or -l) where it saves a quarter, the .nx checked whole before
                      it gets its name; no keys needed. -D turns a .nx into a folder, -V
                      checks it, -i shows what it holds
  --fix-nup-icon      give each NUP given that carries no icon the one of its game in
                      titledb, found by its title ID (the one of the game for an update or
                      a DLC), or the image of --nup-icon, made a JPEG of 256×256: the
                      metadata of the game is written again after the end of the NUP, the
                      files and what it carried as they were, checked after
  --nup-icon FILE     with --nup or --fix-nup-icon, the image (PNG, JPEG, WEBP or BMP) a NUP
                      without an icon takes, cut square at its middle and made 256×256,
                      instead of the one of titledb. Without it, a dump folder without
                      control data gives its NUP the icon of titledb, when “Warn of updates
                      you do not have” is on in the settings of the window; with no
                      connection, or a game titledb does not know, the NUP is made without
                      one, and the note tells why
  --no-nup-icon       with --nup, do not look up titledb: a dump folder without control data
                      gives a NUP without an icon
  --nup-zstd-big      with --nup, compress the files over 256 MiB too. Without it they are
                      stored as they are, as the packers of Eglantine and Lichii store them:
                      these emulators decompress such a file whole into a temporary file
                      each time a game starts to read it
  --estimate          tell the size and the time a compression would give, with -l, -t
                      and -B, from samples of each NSP and XCI: nothing is written
  --levels            with --estimate, at the levels 3, 9, 12, 15, 18 and 19, to choose one
  --measure           try threads and files at once on a few seconds of the first NSP or
                      XCI, at the level of -l (and -B), and tell the fastest for -t and -m
  --keys PATH         prod.keys or keys.txt, or a folder holding one (default: the folder
                      of NXPress, then ~/.switch)
  --minimal-output    print the progress on one line written over, "<percentage>%% <step>",
                      and "100%% Done" at the end, as nsz does
  --machine-readable  print one JSON object per line, as nsz does: progress, complete, error,
                      info, warning, heartbeat and, at the end, summary
  --version           show the version

  --convert           turn XCI and XCZ files into NSP and NSZ
  --to-xci            with --convert, the other way round: NSP and NSZ files into XCI and
                      XCZ, with a header of their own (not signed by Nintendo)
  --recompress        write NSZ and XCZ files again, solid (-S) or in blocks (-B), at the
                      level of -l: no NSP in between and no keys needed; a file is replaced
                      once its new copy is checked, unless -o gives another folder. With
                      --extra it gets the extra compression, and without it a file with the
                      one of NCZSECT3 becomes a plain NSZ again: such a file goes through an
                      NSP checked by its hashes, which needs the keys and room for it; a game
                      in sparse storage (NCZSECT2) has no plain NSZ and stays as it is
  --trim              take away what installers do not use: the padding after the data
                      of XCI files, as game cards are dumped, and the delta fragments of
                      updates in NSP and NSZ files; in place, or into the folder of -o
  --fat32             files bigger than FAT32 holds (4 GiB) to a folder of parts with the
                      archive bit, which the console reads as one file; and files in parts
                      (such a folder, or name.ns0, name.ns1...) back to one file
  --rename TEMPLATE   rename files by what they hold: {name}, {id}, {version} (of the newest
                      update, for a game with its updates), {version_txt} (as the game
                      shows it: 1.0.5), {type}, {titles}, {contents} (1G+1U+2D),
                      {size_gb} and {size_mb}; the fields of Switch Library Manager
                      ({TITLE_NAME}, {VERSION_TXT}, {PACKAGE_CONTENTS}...) work too. For
                      example "{name} [{id}][v{version}]"; {dlc_number} is the number of a
                      DLC (1, 2...), for names like "{name} [DLC {dlc_number}] [{id}]";
                      {experimental} is the experimental format of NXPress a file is in
                      (NCZSECT2, NCZSECT3), empty for any other file; {language} the
                      languages of the game as No-Intro writes them (En,Ja,Fr),
                      {region} the region they tell (World, Japan, Korea, China, Asia) and
                      {modified} Modified for a file with NCA files not signed by
                      Nintendo, empty else, for names like "{name} [{id}] [{modified}]"
  --keep-named        with --rename, leave the files whose name has their title ID in
                      brackets, as you named them
  --split             split multi-title files (SuperNSP) into one file per title
  --pack FILE         merge the files given into one multi-title file (SuperNSP): an
                      NSP when they are all NSP, an NSZ when one of them is an NSZ; of a
                      title given twice, the newest version is kept (a SuperNSP and a
                      newer update of its game give the SuperNSP with the new update);
                      with an XCI or XCZ among them, its updates and DLC go into the game
                      card, and the pack is an XCI (or an XCZ)
  --pack-games        pack the files given by game: each game with its updates and DLC in a
                      SuperNSP of its own, next to its files (or in -o); a game with one
                      file only is left as it is
  --pack-one          merge the files given into one multi-title file as --pack does,
                      named by --pack-name, next to the first file of the first game (or
                      in -o)
                      Given a folder, the pack of the files of each folder goes next to
                      it, not inside it: a game in a folder of its own (with its updates
                      and DLC in folders inside) gets its SuperNSP next to that folder
  --pack-nup          of the NSP, NSZ, XCI and XCZ files given, one NUP per game for
                      emulators and nx2-flow: the game, its newest update and all its DLC,
                      decrypted with prod.keys. Each NCA is checked by its hashes first, and
                      the NUP is read back whole before it gets its name (the originals go
                      with --rm-source only then). Named by --pack-name (default
                      "{name} [{id}][v{version}]")
  --pack-nx           the same, into a .nx per game
  --pack-name T       the name of each pack of --pack-games and --pack-one, by the fields
                      of --rename
                      (default "{name} [{id}][v{version}] ({contents})")

  --optimize          experimental, Optimize for install: each game given with its newest
                      update into one NSP that takes the least room once installed, next to
                      its files or in -o (an NSZ with -C): one Application of the version of
                      the update, its program merged with the update and its RomFS packed with
                      the LZ4 of the NCA (LZ4 HC level 9, what is held twice stored once, of
                      each block the smaller), checked whole before it gets its name. A game
                      that holds its update already (merged by this or by another tool) is
                      made again alone, its sections from 0x4000 as Nintendo lays them out,
                      so its NSZ reads in every emulator. Install
                      it with NXDock or DBI, with sigpatches (firmware 12.0.0 or newer),
                      after deleting the update of the game from the console: left there, it
                      is read over the optimized game and the game closes with an error. Do
                      not install official updates over it: keep the game and its update, and
                      optimize them again with the newer update. DLC files are left as they
                      are; the DLC inside the file of a game are kept in it as they were.
                      Named by --pack-name (default "{name} [{id}][v{version}] (optimized)").
                      docs/optimize-install.md tells the format
  --rebuild           each package given (a game, an update or a DLC; NSP, NSZ, XCI or XCZ)
                      written again as a clean NSP, next to it or in -o (an NSZ with -C), for
                      a package a tool left that some installers do not take: the headers of
                      its NCA made right, standard crypto with no ticket, a new CNMT with the
                      IDs, hashes and sizes of its contents, a new PFS0 with the NCA only. Its
                      data stays as it is: no compression, no LZ4. Checked whole before it gets
                      its name. Its NCA are not signed by Nintendo, so it needs sigpatches.
                      docs/rebuild.md tells what is made right
  --extract           the files of each game given (NSP, NSZ, XCI or XCZ) in a folder of its
                      own, next to its files or in -o: the ExeFS and the RomFS of the game in
                      base, the ones of its newest update in updates/<version> (its RomFS
                      whole, not only what it changes) and the RomFS of each DLC in
                      dlc/<title ID>/<version>/base, with an info.txt that tells the title
                      IDs, the versions and the build IDs. Each NCA is checked by its hashes
                      first. --nup makes a NUP of the folder again. A folder there already is
                      left as it is. Named by --pack-name (default
                      "{name} [{id}][v{version}]")
  --extract-only L    with --extract, only what the list names, separated by commas: game,
                      update, dlc, or the title ID of a DLC to take that one alone (as in
                      update,0100000000011001). The update holds the files of the game too,
                      so update alone is enough to have the game as it plays. What is left
                      out is not read, but the game has to be among the files given
  --extract-merged    with --extract, everything in one folder, base: the game as its update
                      leaves it, written once, with the files of its DLC. A file of a DLC
                      with the name of one there and other data goes apart, in not_merged,
                      and the info.txt lists it. --nup cannot tell the game, its update and
                      its DLC apart again in that folder, and leaves not_merged out
                      With --extract, {layout} in --pack-name writes Merged, or Split without
                      this option, as in "{name} [{id}][v{version}] ({contents}) [{layout}]"

Multi-title files (SuperNSP) compress like any other file. --long, the long distance
mode of nsz, is the default. Its options --keep, --fix-padding, --alwaysParseCnmt,
--rm-old-version, --bs and --depth are accepted and have no effect.
`

func (o Options) Action() string {
	switch {
	case o.Optimize:
		return "optimize"
	case o.Rebuild:
		return "rebuild"
	case o.Extract:
		return "extract"
	case o.Compress:
		return "compress"
	case o.Decompress:
		return "decompress"
	case o.Convert && o.ToCard:
		return "tocard"
	case o.Convert:
		return "convert"
	case o.Recompress:
		return "recompress"
	case o.Trim:
		return "trim"
	case o.Estimate:
		return "estimate"
	case o.Measure:
		return "measure"
	case o.Fat32:
		return "fat32"
	case o.Template != "":
		return "rename"
	case o.Split:
		return "split"
	case o.Info:
		return "info"
	case o.Pack != "" || o.PackGames || o.PackOne || o.PackEmu:
		return "pack"
	case o.Nup:
		return "nup"
	case o.ToNx:
		return "tonx"
	case o.FixNupMeta:
		return "fixmeta"
	case o.FixNupIcon:
		return "fixicon"
	}
	return "verify"
}
