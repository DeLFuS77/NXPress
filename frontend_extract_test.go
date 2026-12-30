package main

import (
	"os/exec"
	"strings"
	"testing"
)

// extractChecks runs the choice of Extract (#189) in node, on elements of its own and with the
// English texts of the page, and prints one line for each problem it finds.
const extractChecks = `
"use strict";
const fs = require("fs"), path = require("path"), vm = require("vm");
const dir = process.argv[1];
const read = name => fs.readFileSync(path.join(dir, name), "utf8").replace(/\r\n/g, "\n");
const source = fs.readdirSync(path.join(dir, "js")).filter(name => name.endsWith(".js")).sort().map(name => read("js/" + name)).join("\n");
const part = (from, to) => { const start = source.indexOf(from); return source.slice(start, source.indexOf(to, start)) + "\n"; };
const element = () => {
  const classes = new Set();
  return { checked: true, hidden: false, disabled: false, textContent: "", dataset: {}, attributes: {}, setAttribute(name, value) { this.attributes[name] = value; },
    classList: { toggle(name, on) { if (on) classes.add(name); else classes.delete(name); }, has: name => classes.has(name) } };
};
const elements = {}, buttons = ["no", "yes"].map(merged => Object.assign(element(), { dataset: { extractMerged: merged } }));
const context = { $: id => elements[id] ||= element(), document: { querySelectorAll: () => buttons } };
vm.createContext(context);
vm.runInContext(read("i18n/base.js") + "\n;\n" + read("i18n/en.js") + "\n;\n" +
  "const state = { extractMerged: false, leftDlc: new Set(), extractGames: [], dlcOpen: '' };\nconst t = key => texts.en[key];\n" +
  part("function splitClash(", "\n}\n") + "}\n" + part("function extractParts(", "\n// a box for each DLC of a game") +
  "Object.assign(this, { state, texts, extractParts, paintExtract, extractPills, splitClash });", context);
const problems = [];
const want = (what, got, expected) => { if (JSON.stringify(got) !== JSON.stringify(expected)) problems.push(what + ": " + JSON.stringify(got) + ", not " + JSON.stringify(expected)); };
const { state, extractParts, paintExtract, extractPills, splitClash } = context, en = context.texts.en;
const tick = (game, update, dlc) => { context.$("extract-game").checked = game; context.$("extract-update").checked = update; context.$("extract-dlc").checked = dlc; paintExtract(); };
const shown = () => [context.$("extract-none").hidden, context.$("extract-folders-hint").textContent, context.$("extract-combine-warning").hidden ? "" : context.$("extract-combine-warning").textContent, buttons.map(button => button.classList.has("on")), buttons[1].disabled];

// everything ticked at first, each in its folder, with nothing to warn of
tick(true, true, true);
want("at first", extractParts(), { noGame: false, noUpdate: false, noDlc: false, leftDlc: [], merged: false });
want("at first, shown", shown(), [true, en.extractSeparateHint, "", [true, false], false]);
// something left out, or one folder: what Combine makes of it is told
tick(false, true, true);
want("without the game", shown(), [true, en.extractSeparateHint, en.extractPartsWarning, [true, false], false]);
state.extractMerged = true;
tick(true, true, true);
want("one folder", shown(), [true, en.extractMergedHint, en.extractMergedWarning, [false, true], false]);
want("one folder, asked", extractParts().merged, true);
// the DLC alone have nothing to go with; the choice of one folder is kept for when they do
tick(false, false, true);
want("the DLC alone", shown(), [true, en.extractMergedNeeds, en.extractPartsWarning, [true, false], true]);
want("the DLC alone, asked", extractParts(), { noGame: true, noUpdate: true, noDlc: false, leftDlc: [], merged: false });
tick(false, true, true);
want("with the update again", extractParts().merged, true);
tick(false, false, false);
want("nothing ticked", shown(), [false, en.extractMergedNeeds, "", [true, false], true]);

// the pills of a game: what is left out of it is crossed out, and false when nothing is taken
state.extractMerged = false;
const game = { id: "0100000000010000", update: 65536, dlcs: 3, dlcIds: ["0100000000011001", "0100000000011002", "0100000000011003"] };
const pills = (one = game) => {
  const made = [];
  const taken = extractPills(one, null, (text, kind, tag = "span") => { const pill = Object.assign(element(), { text, kind, tag }); made.push(pill); return pill; });
  return [taken, made.map(pill => (pill.classList.has("out") ? "-" : "") + pill.text + (pill.tag === "button" ? " *" : ""))];
};
tick(true, true, true);
want("the pills", pills(), [true, ["game", "update v65536", "3 DLC *"]]);
state.leftDlc.add(game.dlcIds[1]);
state.leftDlc.add("0100000000099001");
want("without a DLC", pills(), [true, ["game", "update v65536", "2 of 3 DLC *"]]);
paintExtract();
want("without a DLC of another list", context.$("extract-combine-warning").hidden, true);
state.extractGames = [game];
paintExtract();
want("without a DLC, warned", context.$("extract-combine-warning").textContent, en.extractPartsWarning);
tick(false, true, false);
want("the update alone", pills(), [true, ["-game", "update v65536", "-3 DLC"]]);
want("the update alone, of a game without it", pills({ ...game, update: 0 }), [false, ["-game", "-3 DLC"]]);
tick(false, false, true);
want("the DLC alone, pills", pills(), [true, ["-game", "-update v65536", "2 of 3 DLC *"]]);
want("the DLC alone, of a game without them", pills({ ...game, dlcs: 0, dlcIds: [] }), [false, ["-game", "-update v65536"]]);
// {layout} is told in the fields of Extract, and not in the ones of a file or a pack
vm.runInContext(part("const templateFields = [", "function fillFields(") + "this.fieldsOf = fieldsOf;", context);
const named = forExtract => context.fieldsOf(forExtract).map(([field]) => field);
want("the fields of Extract", named(true).filter(field => !named(false).includes(field)), ["{layout}"]);
want("the fields of a file", named(false).filter(field => !named(true).includes(field)), []);
want("the example of the layout", [context.fieldsOf(true).find(([field]) => field === "{layout}")].map(row => [row[3], typeof en[row[2]]]), [["Merged \u00b7 Split", "string"]]);
// a game without DLC, alone in the list, whichever empty list it comes with
for (const dlcIds of [[], null]) {
  state.extractGames = [{ ...game, dlcs: 0, dlcIds }];
  tick(true, true, true);
  want("a game without DLC, warned", context.$("extract-combine-warning").hidden, true);
  want("a game without DLC", pills(state.extractGames[0]), [true, ["game", "update v65536"]]);
}
tick(false, false, true);
for (const id of game.dlcIds) state.leftDlc.add(id);
want("every DLC left out", pills(), [false, ["-game", "-update v65536", "-0 of 3 DLC *"]]);

// the files that stayed out of the one folder go on their own line, in orange
want("a clash", splitClash("the game, 3 DLC: 13 files, 1.2 GB; merged into one folder; 1 file of the DLC in not_merged: there is another of the same name, with other data; 1 older update left out: the folder holds the newest"),
  ["the game, 3 DLC: 13 files, 1.2 GB; merged into one folder; 1 older update left out: the folder holds the newest", "1 file of the DLC in not_merged: there is another of the same name, with other data"]);
want("no clash", splitClash("the game: 13 files, 1.2 GB"), ["the game: 13 files, 1.2 GB", ""]);

console.log(problems.join("\n"));
`

// What Extract takes is chosen in its section: everything at first, each title in its folder; one
// folder needs the game or its update; what is left out of each game is seen in its row, and what
// Combine then makes of the folder is told (#189).
func TestExtractChoice(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "-e", extractChecks, "frontend").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, problem := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if problem != "" {
			t.Error(problem)
		}
	}
}
