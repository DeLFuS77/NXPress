package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DeLFuS77/NXPress/internal/jobs"
	"github.com/DeLFuS77/NXPress/internal/testgame"
	"github.com/DeLFuS77/NXPress/internal/testkit"

	"github.com/dtrunk90/switch-library-manager-web/settings"
	"github.com/dtrunk90/switch-library-manager-web/switchfs"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/optimize"
)

// The games Extract would write a folder of: what each holds, and the folder there already under
// the name it would get, next to the files or in Save to.
func TestExtractPlan(t *testing.T) {
	testkit.Isolate(t)
	folder, output := t.TempDir(), t.TempDir()
	testkit.Game(t, folder)
	app := &App{}
	plan := app.ExtractPlan([]string{folder}, nil, "", "{id}", jobs.ExtractParts{})
	if len(plan) != 1 || plan[0].Update != 65536 || plan[0].Dlcs != 1 || plan[0].Titles != 3 || plan[0].Packed != "" {
		t.Fatalf("plan %+v", plan)
	}
	if err := os.Mkdir(filepath.Join(output, plan[0].ID), 0o755); err != nil {
		t.Fatal(err)
	}
	if plan := app.ExtractPlan([]string{folder}, nil, output, "{id}", jobs.ExtractParts{}); len(plan) != 1 || !strings.EqualFold(plan[0].Packed, plan[0].ID) {
		t.Errorf("the folder there is not told: %+v", plan)
	}
	if plan := app.ExtractPlan([]string{folder}, nil, "", "{id}", jobs.ExtractParts{}); len(plan) != 1 || plan[0].Packed != "" {
		t.Errorf("a folder elsewhere is told: %+v", plan)
	}
	// the DLC to choose from, and the folder of what is chosen: without its update, the one of v0
	if len(plan[0].DlcIDs) != 1 || plan[0].DlcIDs[0] != strings.ToUpper(plan[0].DlcIDs[0]) || !strings.HasPrefix(plan[0].DlcIDs[0], plan[0].ID[:12]) {
		t.Errorf("the DLC: %v", plan[0].DlcIDs)
	}
	// a game without DLC tells an empty list to the page, never null
	alone := t.TempDir()
	base, _, _ := testkit.Game(t, alone)
	told, err := json.Marshal(app.ExtractPlan([]string{base}, nil, "", "{id}", jobs.ExtractParts{}))
	if err != nil || !strings.Contains(string(told), `"dlcIds":[]`) {
		t.Errorf("a game alone: %s, %v", told, err)
	}
	if err := os.Mkdir(filepath.Join(output, plan[0].ID+" v0"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, parts := range []jobs.ExtractParts{{}, {NoUpdate: true}} {
		plan := app.ExtractPlan([]string{folder}, nil, output, "{id} v{version}", parts)
		if len(plan) != 1 || parts.NoUpdate == (plan[0].Packed == "") {
			t.Errorf("%+v: %+v", parts, plan)
		}
	}
}

// What was chosen for the other sections does not reach Extract: the originals stay, nothing is
// replaced, and there is no recovery data nor watch.
func TestRequestOfExtract(t *testing.T) {
	asked := Request{Mode: "extract", Files: []string{"a.nsp"}, Multi: 1, ExtractTemplate: "{name}", PackTemplate: "{id}", Origins: []string{"games"},
		SkipGames: []string{"0100aaaabbbb0000"}, RemoveSource: true, RemoveDumps: true, Trash: true, Overwrite: true, Par2: 5, Watch: true, PackNx: true, Archive: true, Sparse: true}
	o := (&App{}).requestOptions(asked)
	if err := o.Check(); err != nil {
		t.Fatal(err)
	}
	if o.Action() != "extract" || o.PackName != "{name}" || len(o.Origins) != 1 || !o.SkipGames["0100AAAABBBB0000"] {
		t.Errorf("options %+v", o)
	}
	if !reflect.DeepEqual(o.ExtractParts, jobs.ExtractParts{}) {
		t.Errorf("something is left out by itself: %+v", o.ExtractParts)
	}
	// what the page sends of the choice, which another section does not take
	var chosen Request
	if err := json.Unmarshal([]byte(`{"mode":"extract","files":["a.nsp"],"multi":1,"extractParts":{"noGame":true,"noUpdate":false,"noDlc":false,"leftDlc":["0100000000011002"],"merged":true}}`), &chosen); err != nil {
		t.Fatal(err)
	}
	want := jobs.ExtractParts{NoGame: true, LeftDlc: []string{"0100000000011002"}, Merged: true}
	if got := (&App{}).requestOptions(chosen); !reflect.DeepEqual(got.ExtractParts, want) || got.Check() != nil {
		t.Errorf("chosen: %+v, %v", got.ExtractParts, got.Check())
	}
	chosen.Mode = "verify"
	if got := (&App{}).requestOptions(chosen); !reflect.DeepEqual(got.ExtractParts, jobs.ExtractParts{}) {
		t.Errorf("Verify takes %+v", got.ExtractParts)
	}
	if o.RmSource || o.RmDumps || o.Overwrite || o.Par2 != 0 || o.Watch || o.PackNx {
		t.Errorf("a choice of another section reached it: %+v", o)
	}
}

// The room Extract needs: the files of the game, its RomFS once more with an update, and what
// is decompressed of an NSZ or XCZ to read it, one game at a time.
func TestSpaceOfExtract(t *testing.T) {
	testkit.Isolate(t)
	folder := t.TempDir()
	base, update, dlc := testkit.Game(t, folder)
	size := func(path string) int64 {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	free := func(string) (int64, error) { return 0, nil }
	need := func(request Request) int64 {
		request.Mode = "extract"
		short := spaceShort(request, free)
		if len(short) == 0 {
			return 0
		}
		return short[0].Need
	}
	if got, want := need(Request{Files: []string{base}}), size(base); got != want {
		t.Errorf("the game alone: %d, want %d", got, want)
	}
	if got, want := need(Request{Files: []string{dlc, update, base}}), 2*size(base)+size(update)+size(dlc); got != want {
		t.Errorf("with its update and its DLC: %d, want %d", got, want)
	}
	// what is left out takes no room; merged, the files of the game are written once
	for _, one := range []struct {
		parts jobs.ExtractParts
		want  int64
	}{
		{jobs.ExtractParts{NoUpdate: true, NoDlc: true}, size(base)},
		{jobs.ExtractParts{NoGame: true, NoDlc: true}, size(base) + size(update)},
		{jobs.ExtractParts{NoGame: true, NoUpdate: true}, size(dlc)},
		{jobs.ExtractParts{NoUpdate: true}, size(base) + size(dlc)},
		{jobs.ExtractParts{LeftDlc: jobs.GameDlc([]string{dlc})}, 2*size(base) + size(update)},
		{jobs.ExtractParts{Merged: true}, size(base) + size(update) + size(dlc)},
		{jobs.ExtractParts{NoUpdate: true, Merged: true}, size(base) + size(dlc)},
	} {
		if got := need(Request{Files: []string{dlc, update, base}, ExtractParts: one.parts}); got != one.want {
			t.Errorf("%+v: %d, want %d", one.parts, got, one.want)
		}
	}
	if got := need(Request{Files: []string{base}, ExtractParts: jobs.ExtractParts{NoGame: true}}); got != 0 {
		t.Errorf("nothing chosen of the game: %d", got)
	}
	// a game card is read where it is; what an XCZ holds is written beside the new folder first
	xci := filepath.Join(folder, "game.xci")
	if err := switchfs.ConvertNspToXci(context.Background(), base, xci, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := need(Request{Files: []string{xci}}), size(xci); got != want {
		t.Errorf("a game card: %d, want %d", got, want)
	}
	xcz := filepath.Join(folder, "game.xcz")
	if _, err := switchfs.CompressGame(context.Background(), xci, xcz, switchfs.CompressOptions{}); err != nil {
		t.Fatal(err)
	}
	if got, least := need(Request{Files: []string{xcz}}), 2*size(base); got < least {
		t.Errorf("an XCZ: %d, want %d at least", got, least)
	}
	// the originals stay, whatever was chosen for the other sections
	if got, want := need(Request{Files: []string{base}, RemoveSource: true}), size(base); got != want {
		t.Errorf("with Delete originals on: %d, want %d", got, want)
	}
	plan := (&App{}).ExtractPlan([]string{base}, nil, "", "", jobs.ExtractParts{})
	if got := need(Request{Files: []string{base}, SkipGames: []string{plan[0].ID}}); got != 0 {
		t.Errorf("a game left out: %d", got)
	}
}

// A game extracted from the window: the page is told the new folder, with no size, as a folder
// saves no space.
func TestExtractFromTheWindow(t *testing.T) {
	if !optimize.Built {
		t.Skip("reading a game needs cgo")
	}
	testkit.Isolate(t)
	events := catchEvents(t)
	folder, output := t.TempDir(), t.TempDir()
	game := testgame.Build(t, folder)
	testgame.BuildDlc(t, folder)
	keys := game.Keys.Write(t, t.TempDir())
	if err := settings.UseSwitchKeys(keys); err != nil {
		t.Fatal(err)
	}
	app := &App{ctx: context.Background(), keys: keys}
	files := []string{}
	for _, item := range app.Expand([]string{folder}, "extract") {
		files = append(files, item.Path)
	}
	if len(files) != 3 {
		t.Fatalf("the list takes %v", files)
	}
	request := Request{Mode: "extract", Files: files, Origins: []string{folder}, Output: output, ExtractTemplate: app.DefaultExtractTemplate(), Multi: 1, Threads: 2, RemoveSource: true}
	if err := app.Start(request); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(time.Minute); events.count("finished") == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the work does not end")
		}
	}
	made := testkit.List(output)
	if len(made) != 1 || !testkit.Exists(filepath.Join(output, made[0], "info.txt")) {
		t.Fatalf("Save to holds %v", made)
	}
	if left := testkit.List(folder); len(left) != 3 {
		t.Errorf("the originals: %v", left)
	}
	if plan := app.ExtractPlan(files, []string{folder}, output, "", jobs.ExtractParts{}); len(plan) != 1 || plan[0].Packed != made[0] {
		t.Errorf("the plan after it: %+v", plan)
	}
}

// resultsOf are the results of the files told to the page, in their order.
func resultsOf(events *pageEvents) []map[string]any {
	events.mutex.Lock()
	defer events.mutex.Unlock()
	results := []map[string]any{}
	for i, name := range events.events {
		if data, ok := events.data[i].([]any); ok && name == "done" && len(data) == 1 {
			results = append(results, data[0].(map[string]any))
		}
	}
	return results
}

// A new folder has no size to add up as space saved.
func TestWindowTellsNoSizeOfAFolder(t *testing.T) {
	events := catchEvents(t)
	folder := t.TempDir()
	file := filepath.Join(folder, "a.nsp")
	if err := os.WriteFile(file, make([]byte, 10), 0o644); err != nil {
		t.Fatal(err)
	}
	w := &window{ctx: context.Background()}
	w.Done("a", folder, "", nil)
	w.Done("b", file, "", nil)
	if events.count("done") != 2 {
		t.Fatalf("%d results", events.count("done"))
	}
	sizes := resultsOf(events)
	if _, told := sizes[0]["size"]; told {
		t.Errorf("a folder: %v", sizes[0])
	}
	if sizes[1]["size"] != int64(10) {
		t.Errorf("a file: %v", sizes[1])
	}
}
