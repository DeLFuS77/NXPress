package jobs

import (
	"testing"

	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

func TestNewName(t *testing.T) {
	title := GameTitle{Name: "Some: Game?", TitleID: "0100000000010000", Version: 65536, Type: "BASE", Titles: 2}
	for template, want := range map[string]string{
		"":                                  "Some - Game [0100000000010000][v65536].nsz",
		"{name} ({titles} titles)":          "Some - Game (2 titles).nsz",
		"{id} {type}":                       "0100000000010000 BASE.nsz",
		"{name} [{id}][v{version}] / copy.": "Some - Game [0100000000010000][v65536] - copy.nsz",
	} {
		if got := NewName("C:/games/x.nsz", title, template); got != want {
			t.Fatalf("%q: %q, want %q", template, got, want)
		}
	}
	// without a name, the name of the file without its tags
	if got := NewName("C:/games/Game (Pack)[0100000000011001][v65536].nsp", GameTitle{TitleID: "0100000000011001", Version: 65536}, ""); got != "Game (Pack) [0100000000011001][v65536].nsp" {
		t.Fatal(got)
	}
	// without a name, the name of the file
	if got := NewName("C:/games/old name.nsp", GameTitle{TitleID: "0100000000010800", Version: 1}, "{name} [{id}]"); got != "old name [0100000000010800].nsp" {
		t.Fatal(got)
	}
}

// The fields of Switch Library Manager work as written there; a field with no value leaves no
// empty brackets behind.
func TestNewNameFields(t *testing.T) {
	pack := GameTitle{Name: "Hollow Knight", TitleID: "0100633007D48000", Version: 0, Latest: 65536, VersionTxt: "1.5.12183",
		Type: "BASE", Titles: 3, Bases: 1, Updates: 1, Dlcs: 1, Size: 2_650_000_000}
	for template, want := range map[string]string{
		"{name} [{id}][v{version}] ({contents})":                                       "Hollow Knight [0100633007D48000][v65536] (1G+1U+1D).nsp",
		"{TITLE_NAME} [{TITLE_ID}] (v{VERSION}) (v{VERSION_TXT}) ({PACKAGE_CONTENTS})": "Hollow Knight [0100633007D48000] (v65536) (v1.5.12183) (1G+1U+1D).nsp",
		"{name} {size_gb} {SIZE_MB}":                                                   "Hollow Knight 2.7GB 2650MB.nsp",
		"{TITLE_NAME} ({DLC_NAME})[{REGION}][{TYPE}]":                                  "Hollow Knight [BASE].nsp",
	} {
		if got := NewName("C:/games/x.nsp", pack, template); got != want {
			t.Errorf("%q: %q, want %q", template, got, want)
		}
	}
	update := GameTitle{Name: "Capcom Fighting Collection 2", TitleID: "010044901C5C2800", Version: 262144, Latest: 262144, VersionTxt: "1.0.5", Type: "UPD", Titles: 1, Updates: 1}
	if got := NewName("C:/games/x.nsp", update, "{name} [{id}][v{version_txt}] ({contents})"); got != "Capcom Fighting Collection 2 [010044901C5C2800][v1.0.5] (1U).nsp" {
		t.Error(got)
	}
	// a name taken from the file leaves out the tags the templates write, not the name of a DLC
	dlc := GameTitle{TitleID: "0100B6400CA57088", Version: 0, VersionTxt: "1.0.0", Type: "DLC", Titles: 2, Dlcs: 2, Size: 242064}
	if got := NewName("C:/games/DAEMON X MACHINA (Arsenal Decal Eagle) [0100B6400CA57088] (v0) (v1.0.0) (2D) 0.0GB.nsp", dlc, "{name} [{id}] (v{version}) ({contents}) {size_mb}"); got != "DAEMON X MACHINA (Arsenal Decal Eagle) [0100B6400CA57088] (v0) (2D) 0MB.nsp" {
		t.Error(got)
	}
	// a version shown that is not known leaves nothing
	if got := NewName("C:/games/x.nsp", GameTitle{Name: "Game", TitleID: "0100000000010000", Type: "BASE"}, "{name} (v{version_txt}) [{id}]"); got != "Game (v) [0100000000010000].nsp" {
		t.Error(got)
	}
}

// {dlc_number} names a DLC by its number, and --keep-named leaves a name with its title ID.
func TestDlcNumberAndKeptNames(t *testing.T) {
	dlc := GameTitle{Name: "Game", TitleID: "0100000000011002", Type: "DLC", Titles: 1}
	if got := NewName("x.nsp", dlc, "{name} [DLC {dlc_number}] [{id}]"); got != "Game [DLC 2] [0100000000011002].nsp" {
		t.Errorf("a DLC: %q", got)
	}
	game := GameTitle{Name: "Game", TitleID: "0100000000010000", Type: "BASE", Titles: 1}
	if got := NewName("x.nsp", game, "{name} [DLC {DLC_NUMBER}] [{id}]"); got != "Game [DLC ] [0100000000010000].nsp" && got != "Game [DLC] [0100000000010000].nsp" {
		t.Errorf("a game: %q", got)
	}
	if !KeepsName(`C:\games\My name [0100000000011002].nsp`, "0100000000011002") || KeepsName("My name [0100000000011003].nsp", "0100000000011002") {
		t.Error("keepsName")
	}
	if dlcNumber("0100000000010800") != "" || dlcNumber("010022900D3ED01C") != "28" {
		t.Error("dlcNumber")
	}
}

// over its cover a game tells its publisher, its languages, the firmware of its newest update
// and if it is a demo; a DLC tells its game and the version of it it needs
func TestDescribeTitlesForTheHover(t *testing.T) {
	base := &switchfs.ContentMetaAttributes{TitleId: "0100BFC002B4E000", Type: "BASE", RequiredTitleVersion: 0x30100000, Ncap: &switchfs.Nacp{
		TitleName:             map[string]switchfs.NacpTitle{"AmericanEnglish": {Title: "Game", Publisher: " Studio "}},
		SupportedLanguageFlag: 1<<0 | 1<<2 | 1<<6,
		Demo:                  true,
	}}
	update := &switchfs.ContentMetaAttributes{TitleId: "0100BFC002B4E800", Type: "UPD", Version: 65536, RequiredTitleVersion: 0x48000000}
	got := describeTitles([]*switchfs.ContentMetaAttributes{update, base})
	if got.Publisher != "Studio" || !got.Demo || got.Firmware != "18.0.0" {
		t.Errorf("publisher %q, demo %v, firmware %q", got.Publisher, got.Demo, got.Firmware)
	}
	if got.GameID != "" || got.NeedsGame != 0 {
		t.Errorf("a game tells a game of its own: %q %d", got.GameID, got.NeedsGame)
	}
	dlc := describeTitles([]*switchfs.ContentMetaAttributes{{TitleId: "0100BFC002B4F001", Type: "DLC", RequiredTitleVersion: 131072}})
	if dlc.GameID != "0100BFC002B4E000" || dlc.NeedsGame != 131072 || dlc.Firmware != "" {
		t.Errorf("DLC: game %q, needs %d, firmware %q", dlc.GameID, dlc.NeedsGame, dlc.Firmware)
	}
	if len(got.Languages) != 3 || got.Languages[0] != "en-US" || got.Languages[1] != "ja" || got.Languages[2] != "es" {
		t.Errorf("languages %v", got.Languages)
	}
}

// The experimental formats of NXPress a file is in go into its name with {experimental}, and the
// brackets left empty go away for any other file (#58).
func TestExperimentalField(t *testing.T) {
	title := GameTitle{Name: "Game", TitleID: "0100000000010000", Type: "BASE", Titles: 1}
	if got := NewName("a.nsz", title, "{name} [{experimental}]"); got != "Game.nsz" {
		t.Errorf("a plain NSZ: %q", got)
	}
	for facts, want := range map[switchfs.FileFacts]string{{Sparse: 1}: "NCZSECT2", {Archive: 3}: "NCZSECT3", {Sparse: 1, Archive: 2}: "NCZSECT2+NCZSECT3", {Solid: 4}: ""} {
		if got := FormatOf(facts); got != want {
			t.Errorf("%+v: %q, want %q", facts, got, want)
		}
	}
	title.Format = "NCZSECT2"
	if got := NewName("a.nsz", title, "{name} [{experimental}]"); got != "Game [NCZSECT2].nsz" {
		t.Errorf("an NSZ in NCZSECT2: %q", got)
	}
	if got := ExperimentalFormat("a.nsp"); got != "" {
		t.Errorf("an NSP is never experimental: %q", got)
	}
}

// {layout} is of the folders of Extract alone (#189): a file, or a pack, has none, and the brackets
// left empty go away.
func TestLayoutField(t *testing.T) {
	title := GameTitle{Name: "Game", TitleID: "0100000000010000", Type: "BASE", Titles: 1}
	if got := NewName("a.nsp", title, "{name} [{layout}]"); got != "Game.nsp" {
		t.Errorf("a file: %q", got)
	}
	title.Layout = "Merged"
	if got := NewName("a", title, "{name} [{layout}]"); got != "Game [Merged]" {
		t.Errorf("a folder: %q", got)
	}
}

// The languages of a game as No-Intro writes them, and the region they tell (#119); both are
// empty for a file without the control data of its game, and leave no brackets.
func TestNewNameLanguageAndRegion(t *testing.T) {
	game := GameTitle{Name: "Game", TitleID: "0100000000010000", Type: "BASE"}
	for _, test := range []struct {
		tags   []string
		name   string
		region string
	}{
		{[]string{"en-US", "en-GB", "ja", "fr", "fr-CA", "de", "es-419", "es", "it", "nl", "pt-BR", "ru", "ko", "zh-Hans", "zh-Hant"}, "Game (World) (En,Ja,Fr,De,Es,It,Nl,Pt,Ru,Zh,Ko).nsp", "World"},
		{[]string{"ja"}, "Game (Japan) (Ja).nsp", "Japan"},
		{[]string{"ko"}, "Game (Korea) (Ko).nsp", "Korea"},
		{[]string{"zh-Hant"}, "Game (China) (Zh).nsp", "China"},
		{[]string{"zh-Hans", "zh-Hant", "ko", "ja"}, "Game (Asia) (Ja,Zh,Ko).nsp", "Asia"},
		{[]string{"ja", "en-US"}, "Game (World) (En,Ja).nsp", "World"},
		{nil, "Game.nsp", ""},
	} {
		game.Languages = test.tags
		if got := NewName("C:/games/x.nsp", game, "{name} ({region}) ({language})"); got != test.name {
			t.Errorf("%v: %q, want %q", test.tags, got, test.name)
		}
		if got := NewName("C:/games/x.nsp", game, "{REGION}"); test.region != "" && got != test.region+".nsp" {
			t.Errorf("%v: {REGION} gives %q", test.tags, got)
		}
	}
	game.Languages = []string{"fr"}
	if got := NewName("C:/games/x.nsp", game, "{TITLE_NAME} [{LANGUAGE}]"); got != "Game [Fr].nsp" {
		t.Error(got)
	}
}

// {modified} writes Modified for a file with NCA files not signed by Nintendo, as Switch Library
// Manager Web does, and nothing for the others: its brackets go too (#178).
func TestNewNameModified(t *testing.T) {
	game := GameTitle{Name: "Game", TitleID: "0100000000010000", Type: "BASE"}
	if got := NewName("C:/games/x.nsp", game, "{name} [{id}] [{modified}]"); got != "Game [0100000000010000].nsp" {
		t.Errorf("signed: %q", got)
	}
	game.Modified = true
	if got := NewName("C:/games/x.nsp", game, "{name} [{id}] [{MODIFIED}]"); got != "Game [0100000000010000] [Modified].nsp" {
		t.Errorf("modified: %q", got)
	}
	if !AsksModified("{name} [{MODIFIED}]") || AsksModified("{name} [{id}]") {
		t.Error("only a template with {modified} reads the signatures")
	}
}
