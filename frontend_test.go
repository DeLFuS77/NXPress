package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// frontendChecks runs in node over the folder of the page: it loads the texts as the page does
// and prints one line for each problem it finds.
const frontendChecks = `
"use strict";
const fs = require("fs"), path = require("path"), vm = require("vm");
const dir = process.argv[1];
const problems = [];
const say = text => problems.push(text);

// the texts, loaded in the order of the page, with stand-ins for the sizes and times it formats
const order = ["base", "en", "es", "fr", "de", "it", "pt", "nl", "ru", "ja", "ko", "zh"];
const context = { size: bytes => bytes + " B", time: seconds => seconds + " s" };
vm.createContext(context);
let source = "";
for (const name of order) source += fs.readFileSync(path.join(dir, "i18n", name + ".js"), "utf8") + "\n;\n";
vm.runInContext(source + "this.texts = texts; this.noteRules = noteRules; this.languages = languages;", context);
const { texts, noteRules, languages } = context;
const en = texts.en;
const codes = order.slice(1);
const others = codes.filter(code => code !== "en");

// every language of the menu, with the same texts as English, of the same kind and arguments
if (languages.map(language => language[0]).join() !== codes.join()) say("the menu of languages is " + languages.map(language => language[0]).join());
const braces = text => (text.match(/\{[A-Za-z_]+\}/g) || []).sort().join(" ");
for (const code of codes) {
  const table = texts[code];
  if (!table) { say(code + ": no texts"); continue; }
  for (const key of Object.keys(en)) {
    if (!(key in table)) { say(code + ": no text " + key); continue; }
    if (typeof table[key] !== typeof en[key]) say(code + "." + key + " is a " + typeof table[key] + ", in English a " + typeof en[key]);
    else if (typeof en[key] === "function" && table[key].length !== en[key].length) say(code + "." + key + " takes " + table[key].length + " arguments, in English " + en[key].length);
    else if (typeof en[key] === "string" && braces(table[key]) !== braces(en[key])) say(code + "." + key + " has the fields " + braces(table[key]) + ", in English " + braces(en[key]));
  }
  for (const key of Object.keys(table)) if (!(key in en)) say(code + ": text " + key + " is not in English");
}

// every function answers with text for the arguments the page gives it
const calls = {
  keys: [[""], ["C:\\keys\\prod.keys"]],
  start: ["compress", "decompress", "recompress", "trim", "verify", "convert", "split", "extract", "pack", "info", "fat32", "rename"].map(mode => [mode]),
  gameKind: [["BASE"], ["UPD"], ["DLC"]],
  shutdownFailed: [[true], [false]],
};
for (const code of codes) {
  for (const [key, value] of Object.entries(texts[code])) {
    if (typeof value !== "function") continue;
    for (const args of calls[key] || [[1, 1, 1, 1], [2, 0, 1, 0], [5, 3, 2, 1], [21, 4, 21, 4]]) {
      let text;
      try { text = String(value(...args)); } catch (error) { say(code + "." + key + "(" + args.join(", ") + ") fails: " + error.message); continue; }
      if (/undefined|NaN/.test(text)) say(code + "." + key + "(" + args.join(", ") + ") gives " + text);
    }
  }
}

// plurals: [language, text, arguments, what it must say, what it must not]
const plurals = [
  ["en", "lifetime", ["S", 1], "1 file", "1 files"], ["es", "lifetime", ["S", 1], "1 archivo", "1 archivos"],
  ["fr", "lifetime", ["S", 1], "1 fichier", "1 fichiers"], ["de", "lifetime", ["S", 1], "1 Datei", "1 Dateien"],
  ["pt", "lifetime", ["S", 1], "1 arquivo", "1 arquivos"], ["nl", "lifetime", ["S", 1], "1 bestand", "1 bestanden"],
  ["ru", "lifetime", ["S", 1], "1 файле", ""], ["ru", "lifetime", ["S", 2], "2 файлах", ""], ["ru", "lifetime", ["S", 21], "21 файле", ""],
  ["ru", "popTitles", [21, 0, 0], "21 игра", ""], ["ru", "popTitles", [4, 0, 0], "4 игры", ""], ["ru", "popTitles", [11, 0, 0], "11 игр", ""],
  ["ru", "popTitles", [0, 22, 0], "22 обновления", ""], ["ru", "popTitles", [0, 25, 0], "25 обновлений", ""],
  ["ru", "measureIntro", [4, 18, false], "4 процессора", ""], ["ru", "measureIntro", [21, 18, false], "21 процессор,", ""], ["ru", "measureIntro", [8, 18, false], "8 процессоров", ""],
];
for (const [code, key, args, want, unwanted] of plurals) {
  const text = texts[code][key](...args);
  if (!text.includes(want) || unwanted && text.includes(unwanted)) say(code + "." + key + "(" + args.join(", ") + ") gives " + text + ", not " + want);
}

// the notes: each rule has a text in every language but English (which has one where its own
// differs), with the parts the rule finds and no more
const ruleKeys = noteRules.map(rule => rule[1]);
for (const key of ruleKeys.filter((key, i) => ruleKeys.indexOf(key) !== i)) say("the rule " + key + " is there twice");
for (const code of codes) {
  const notes = texts[code].notes || {};
  for (const key of Object.keys(notes)) if (!ruleKeys.includes(key)) say(code + ": note " + key + " has no rule");
  for (const [pattern, key] of noteRules) {
    if (!(key in notes)) { if (code !== "en") say(code + ": no note " + key); continue; }
    if (typeof notes[key] !== "string") continue;
    const parts = new RegExp(pattern.source + "|").exec("").length - 1;
    const used = (notes[key].match(/\$\d/g) || []).map(found => +found[1]);
    for (let part = 1; part <= parts; part++) if (!used.includes(part)) say(code + ".notes." + key + " leaves out $" + part);
    for (const part of used) if (part > parts) say(code + ".notes." + key + " uses $" + part + ", the rule finds " + parts);
  }
}
// the steps of the work have their names in every language that names them
const steps = new Set(others.flatMap(code => Object.keys(texts[code].steps || {})));
for (const code of others) for (const step of steps) if (!(texts[code].steps || {})[step]) say(code + ": no step " + step);

// notes of NXPress come out in the language, as the page shows them: [note, English left in it]
function noteText(note, code) {
  const own = texts[code].notes || {}, english = en.notes || {};
  for (const [pattern, key] of noteRules) {
    const replacement = own[key] !== undefined ? own[key] : english[key];
    if (replacement !== undefined) note = note.replace(pattern, replacement);
  }
  return note;
}
const samples = [
  ["left out of the games to combine", "left out"],
  ["already combined in Game [0100000000010000][v0] (1G+1U).nsp (-w writes it again)", "-w"],
  ["1.0 GB -> 500.0 MB, 50.0% smaller; the original is kept: the new file could only be checked in part", "the original is kept"],
  ["the priority could not be lowered: access denied", "could not be lowered"],
  ["no file to verify among the ones given", "among the ones given"],
  ["the file is empty", "the file is empty"],
  ["cannot be read: Invalid NSP file, reason - [failed to read PFS0 header]", "cannot be read"],
  ["it would get the same name as D:\b\Game.nsp, another file of this work", "another file of this work"],
  ["it would get the same name as the new file of D:\b\Game.nsp: Game.nsz", "the new file of"],
  ["the originals are kept: the pack lacks the ticket of 0100000000010800, the Program NCA of 0100000000010800 v65536", "the ticket of"],
  ["its part Game [0100000000010000][v0].nsp would take the place of the file itself: rename the file first, or split it into another folder", "take the place"],
  ["D:\Juegos\locked cannot be read: its files are left out", "left out"],
  ["nothing in it can be compressed, it cannot be measured with: it uses sparse storage, which only the experimental format NCZSECT2 compresses", "only the experimental format"],
  ["this game uses sparse storage: to compress it with the experimental format of NXPress (NCZSECT2), turn on Extra compression under Made for, or use --extra", "use --extra"],
  ["1.0 GB -> 900.0 MB, 10.0% smaller, 1 NCA in sparse storage in the experimental format NCZSECT2: NXDock and Tinwoo install it, and for another installer decompress it with NXPress", "Tinwoo install it"],
  ["it holds a game in sparse storage, which only the extra compression (NCZSECT2) compresses: there is no NSZ of it that installers read, so it stays as it is; Decompress makes an NSP of it", "installers read"],
  ["it changes format through a decompressed copy, which needs prod.keys", "decompressed copy"],
  ["solid, 1.0 GB -> 900.0 MB, a plain NSZ again, which installers read", "plain NSZ again"],
  ["1.0 GB -> 900.0 MB, 10.0% smaller, 47606 LZ4 blocks of Nintendo kept decompressed in the experimental archive format NCZSECT3: NXDock installs it, and for another installer decompress it with NXPress", "kept decompressed"],
  ["1.0 GB -> 900.0 MB, 10.0% smaller, 1 NCA with their LZ4 blocks left as they are: their compressed storage could not be read (0123456789abcdef0123456789abcdef.nca: invalid bucket tree)", "left as they are"],
  ["works with: NXPress, NXDock and Tinwoo only, experimental format NCZSECT2 for sparse storage: decompress it with NXPress to install it with another installer", "works with"],
  ["works with: NXPress and NXDock only, experimental archive format NCZSECT3: decompress it with NXPress to install it with another installer", "works with"],
  ["not signed by Nintendo: 3 NCA rewritten by a tool, so it needs sigpatches, and some installers may not take it; Rebuild (--rebuild) makes it a clean package", "rewritten by a tool"],
  ["its CNMT lists 1 content not in the file, so installers such as Sphaira do not find it; Rebuild (--rebuild) makes it right: 0123456789abcdef0123456789abcdef", "not in the file"],
  ["about 8.0 GB -> 5.1 GB, 36.2% smaller, 1 h 5 min at level 18", " at level "],
  ["about 8.0 GB -> 5.1 GB, 36.2% smaller, 40 s at level 3", " at level "],
  ["8.0 MB -> 42.3 KB, 99.5% smaller", " -> "],
  ["this work leaves NUP files as they are: Combine (--nup) makes them of dump folders, compressed with zstd, Decompress (-D) turns them back into folders, Details (-i) shows what they hold, Verify (-V) checks them and Rename (--rename) renames them", "--rename"],
  ["167315 files in 3 packages, 31.5 GB → 29.8 GB: 2104 with the data of another file, kept once, 9870 with zstd; dlc/040074a01bf13001/0/updates left out: NUP version 1 holds no updates of DLC", "with zstd"],
  ["2 files in 1 package, 4.0 KB → 1.0 KB: 2 with zstd; the original is kept: --rm-source does not delete dump folders or NUP files", "--rm-source"],
  ["3 files in 1 package, 1.2 GB → 1.1 GB: 2 with zstd, 1 over 256 MiB stored as they are, for Eglantine and Lichii", "stored as they are"],
  ["2 files in 1 package, 4.0 KB → 1.0 KB: 2 with zstd; the dump folder is deleted: the NUP holds all its files, checked", "dump folder"],
  ["2 files in 1 package, 4.0 KB → 1.0 KB: 2 with zstd; 1 file stays in the dump folder, which the NUP does not hold as it is: the rest is deleted", "stays"],
  ["2 files in 1 package, 4.0 KB → 1.0 KB: 2 with zstd; 21 files stay in the dump folder, which the NUP does not hold as they are: the rest is deleted", "stay in"],
  ["2 files in 1 package, 4.0 KB → 1.0 KB: 2 with zstd; the dump folder is kept: the NUP cannot be read again: EOF", "read again"],
  ["2 files in 1 package, 4.0 KB → 1.0 KB: 2 with zstd; the dump folder is kept: the NUP does not hold the packages of the folder", "packages"],
  ["2 files in 1 package, 4.0 KB → 1.0 KB: 2 with zstd; the dump folder is kept: none of its files is in the NUP as it is now", "none of"],
  ["1232 files, 39.5 GB, checked by their SHA-256 as they were written", "checked by"],
  ["Kirby Air Riders [040077201BE50000] is already there: move or rename it to unpack the NUP again", "already there"],
  ["D:/Games/.Kirby.nxpress, left by a work that stopped, is in the way: remove it first", "in the way"],
  ["the new NUP does not read back whole: 3 files are not what was packed", "read back"],
  ["cannot be read: the folder holds no game, update or DLC to pack: no exefs or romfs with files in it", "no game"],
  ["cannot be read: it holds 2 programs (0, 1): NUP version 1 holds one", "programs"],
  ["NUP holds a file or folder whose name cannot be written here: romfs/../x", "cannot be written"],
  ["D:/Games/x.bin: its data gives 5 bytes instead of 9", "gives"],
  ["308 files checked by their SHA-256 (2 in no folder of any package); a NUP holds no signatures of Nintendo; not compared with the DAT, which lists no NUP files", "checked by"],
  ["checked on 2026-11-05, not changed since; 1 file checked by its SHA-256", "checked by"],
  ["308 files checked by their SHA-256; it meets what Eglantine and Lichii ask of a NUP", "Eglantine and Lichii ask"],
  ["3 files checked by their SHA-256; Eglantine and Lichii do not open it: package 2 is of kind 3, which the format keeps for later; package 0 has the flags 0x2, and only the first is known; the names or icons by language of package 1 run past their record", "do not open it"],
  ["Eglantine and Lichii do not open it: 1 file has codec flags, which version 1 does not have; 21 files have codec flags, which version 1 does not have", "codec flags"],
  ["Eglantine and Lichii do not open it: 1 file of 0 bytes with a place for data, which must be 0 and 0; 4 files of 0 bytes with a place for data, which must be 0 and 0", "a place for data"],
  ["Eglantine and Lichii do not open it: its folders mark their files with the high bit, as a build of the packer of the format did; the folder \"romfs\" is inside itself; its folders go more than 128 deep", "high bit"],
  ["3 files checked by their SHA-256; Eglantine and Lichii cannot start it: the ExeFS of the update v131072 lacks: main.npdm", "cannot start"],
  ["Eglantine and Lichii cannot start it: the ExeFS of the game v0 lacks: main, main.npdm", "lacks"],
  ["Eglantine and Lichii cannot start it: no game or update in it has an ExeFS", "no game or update"],
  ["Eglantine and Lichii cannot start it: its update is for the program 0400486024DEC001, not for its game 0400486024DEC000", "not for its game"],
  ["Eglantine and Lichii cannot start it: it holds no game or update, and they do not load DLC from NUP files yet", "DLC from NUP"],
  ["cannot be read: NUP flags 0x1 are not supported; Eglantine and Lichii do not open it either", "do not open it either"],
  ["3 files checked by their SHA-256; Eglantine and Lichii show its name, version and icon wrong: the types of its metadata are counted from 0, as a build of the packer of the format wrote them", "counted from 0"],
  ["its metadata is counted from 1 now, as Eglantine and Lichii read it: 1 package written again, the files of the game as they were", "written again"],
  ["its metadata is counted from 1 now, as Eglantine and Lichii read it: 2 packages written again, the files of the game as they were", "written again"],
  ["its metadata is counted from 1 already: nothing to write again", "nothing to write"],
  ["D:/Games/Game.nup.nxpress-meta is a copy of the metadata of another NUP: remove it to go on", "another NUP"],
  ["the copy of its metadata cannot be written beside it: access denied", "beside it"],
  ["the NUP does not read the same with its metadata written again, so it is put back as it was: package 0 reads otherwise", "put back"],
  ["3 of 372587 files are damaged: game v65536: romfs/a.bin (its SHA-256 does not match); update v131072: romfs/b.bin (its zstd data cannot be decompressed (bad magic)); and 1 more", "damaged"],
  ["x.bin (in no folder) (its data decompresses to 5 bytes instead of 9); y.bin (its data cannot be read (I/O error)); z.bin (its data decompresses to more than its 9 bytes)", "its data"],
  ["Game.nup: damaged files:\n  game v0: romfs/a.bin: its SHA-256 does not match\n  and 3 more", "damaged files"],
  ["the NUP file is cut short: 1000 of 5000 bytes, a copy or a download that stopped before its end", "cut short"],
  ["cannot be read: NUP table of contents is damaged (its hash does not match)", "table of contents"],
  ["works with: programs that read NUP files; NXPress makes it of a dump folder (Combine, --nup) and turns it back into one (Decompress, -D)", "--nup"],
  ["Game.nup:\n  0400486024DEC000 BASE v65536 Game\n    version 1.0.2\n    publisher: Nobody\n    605 files: 19.6 GB, 19.5 GB as stored\n  NUP: 38.9 GB, 39.5 GB of files uncompressed, 38.9 GB as stored", "as stored"],
  ["Game.nup:\n  0400486024DEC000 BASE v65536\n    1 file: 4.0 KB, 1.0 KB as stored", "as stored"],
  ["Game.nup:\n  0400486024DEC000 BASE v65536\n    publisher: Nobody", "publisher"],
  ["3 code modules (NSO) checked by their headers; the other files of a dump folder have no hashes to be checked by; a dump folder holds no signatures of Nintendo; not compared with the DAT, which lists no dump folders", "code modules"],
  ["3 code modules (NSO) checked by their headers; the other files of a dump folder have no hashes to be checked by; a dump folder holds no signatures of Nintendo; not compared with the DAT, which lists no dump folders", "no hashes"],
  ["3 code modules (NSO) checked by their headers; the other files of a dump folder have no hashes to be checked by; a dump folder holds no signatures of Nintendo; not compared with the DAT, which lists no dump folders", "no signatures"],
  ["3 code modules (NSO) checked by their headers; the other files of a dump folder have no hashes to be checked by; a dump folder holds no signatures of Nintendo; not compared with the DAT, which lists no dump folders", "lists no dump folders"],
  ["checked on 2026-11-05, not changed since; 312 files checked by their SHA-256; 1 code module (NSO) checked by its header", "code module"],
  ["the code of the game is damaged in this dump folder: dump the game again (game v0: exefs/main: it is 989 bytes shorter than its header says; update v655360: exefs/sdk: the SHA-256 of its text segment does not match its header; and 2 more); the NUP was made all the same, as the dump is", "dump the game again"],
  ["the code of the game is damaged in this dump folder: dump the game again (game v0: exefs/main: it is 989 bytes shorter than its header says; update v655360: exefs/sdk: the SHA-256 of its text segment does not match its header; and 2 more); the NUP was made all the same, as the dump is", "bytes shorter"],
  ["the code of the game is damaged in this dump folder: dump the game again (game v0: exefs/main: it is 989 bytes shorter than its header says; update v655360: exefs/sdk: the SHA-256 of its text segment does not match its header; and 2 more); the NUP was made all the same, as the dump is", "does not match its header"],
  ["the code of the game is damaged in this dump folder: dump the game again (game v0: exefs/main: it is 989 bytes shorter than its header says; update v655360: exefs/sdk: the SHA-256 of its text segment does not match its header; and 2 more); the NUP was made all the same, as the dump is", "and 2 more"],
  ["the code of the game is damaged in this dump folder: dump the game again (game v0: exefs/main: it is 989 bytes shorter than its header says; update v655360: exefs/sdk: the SHA-256 of its text segment does not match its header; and 2 more); the NUP was made all the same, as the dump is", "made all the same"],
  ["the code of the game is damaged in the dump this NUP was made of: dump the game again (update v655360: exefs/main: its text segment does not decompress to the 29190 bytes its header says (LZ4))", "does not decompress"],
  ["the code of the game is damaged in the dump this NUP was made of: dump the game again (update v655360: exefs/main: its text segment does not decompress to the 29190 bytes its header says (LZ4))", "this NUP was made of"],
  ["the code of the game is damaged in the dump this NUP was made of: dump the game again (game v0: exefs/rtld: it ends in its header (128 of 256 bytes); game v0: exefs/sdk: its data segment cannot decompress to the 536870912 bytes its header says)", "ends in its header"],
  ["the code of the game is damaged in the dump this NUP was made of: dump the game again (game v0: exefs/rtld: it ends in its header (128 of 256 bytes); game v0: exefs/sdk: its data segment cannot decompress to the 536870912 bytes its header says)", "cannot decompress"],
  ["it holds no code module (NSO) to check, and the other files of a dump folder have no hashes to be checked by", "no code module"],
  ["a DLC: DLC are left as they are", "DLC are left"],
  ["a DLC: DLC are left as they are; moved to D:\Switch\Left", "moved to"],
  ["this game uses sparse storage: to compress it with the experimental format of NXPress (NCZSECT2), turn on Extra compression under Made for, or use --extra; moved to D:\Left", "use --extra"],
  ["its game uses sparse storage and is left as it is: the update is left with it; moved to D:\Left", "the update is left"],
  ["a DLC: DLC are left as they are; it stays where it is: a file of its name is there already", "stays where"],
  ["a DLC: DLC are left as they are; it stays where it is: a file of its name is there already", "there already"],
  ["a DLC: DLC are left as they are; it stays where it is: it was copied, but the original could not be deleted: access denied", "was copied"],
  ["a DLC: DLC are left as they are; it stays where it is: its copy did not read back the same", "read back"],
  ["files left as they are moved to D:\Switch\Left: 3", "files left"],
  // Extract: what the folder of a game holds, and why one was not written
  ["left out of the games to extract", "left out"],
  ["extracted into Game [0100000000010000][v65536]", "extracted"],
  ["the game, its update v65536, 1 DLC: 15 files, 327.9 KB", "the game"],
  ["the game, its update v65536, 1 DLC: 15 files, 327.9 KB", "its update"],
  ["the game, its update v65536, 1 DLC: 15 files, 327.9 KB", " files, "],
  ["the game, 12 DLC: 15 files, 1.2 GB; the game uses sparse storage: its update holds the whole game, as it plays it", "the game"],
  ["the game: 2104 files, 7.2 GB; 2 older updates left out: the folder holds the newest", "left out"],
  ["the game, its update v65536: 15 files, 327.9 KB; 1 older update left out: the folder holds the newest; 3 NCA changed by a tool: the folder holds the game as the tool left it", "the folder holds"],
  // a choice of what is extracted, and one folder with all of it (#189)
  ["its update v65536: 7 files, 160.4 KB", "its update"],
  ["its update v65536, 3 DLC: 13 files, 1.2 GB; merged into one folder", "its update"],
  ["its update v65536, 3 DLC: 13 files, 1.2 GB; merged into one folder", " files, "],
  ["3 DLC: 13 files, 1.2 GB", " files, "],
  ["the game, its update v65536, 3 DLC: 13 files, 1.2 GB; merged into one folder; 1 DLC in a folder of its own: it holds a file of the same name as a merged one, with other data", "merged into"],
  ["the game, its update v65536, 3 DLC: 13 files, 1.2 GB; merged into one folder; 1 DLC in a folder of its own: it holds a file of the same name as a merged one, with other data", "of its own"],
  ["the game, 3 DLC: 13 files, 1.2 GB; merged into one folder; 2 DLC in folders of their own: they hold files of the same name as a merged one, with other data", "of their own"],
  ["1 DLC: 2 files, 24.0 KB; not merged: the game has no update here to merge its DLC into", "not merged"],
  ["nothing of it was chosen to extract", "chosen"],
  ["nothing of what was chosen to extract is in this game", "chosen"],
  ["the game uses sparse storage: its files are in its update, so extract its update too", "extract its"],
  ["Game [0100000000010000][v0] is already there: move or rename it to extract the game again", "already there"],
  ["Game [0100000000010000][v0] appeared while the game was extracted: move or rename it and extract the game again", "appeared"],
  ["the game itself is not among the files given: its update and its DLC are extracted with it", "among the files"],
  ["a game of more than one program is not extracted", "more than one"],
  ["the game uses sparse storage: it holds only what its update reads, so give its update too", "sparse storage: it"],
  ["the game, its update v65536: 8 files in 2 versions, 7.2 GB → 4.1 GB, checked whole; 1 DLC without files left out: a .nx holds only files", "left out"],
  ["made into Game.nx; the original is kept: the .nx lacks a DLC of the game", "the original is kept"],
  ["the game could not be read: runtime error", "could not be read"],
  ["the game holds a file whose name cannot be written here: \"romfs/a?b\"", "cannot be written"],
  ["the game holds two files, or a file and a folder, that would be written to the same place: base/romfs/A", "same place"],
  ["this build of NXPress cannot extract a game: it needs the C++ code built in (cgo)", "cannot extract"],
  // where the originals went with the recycle bin, and why one stayed
  ["8.0 GB -> 5.1 GB, 36.2% smaller; the original is in the recycle bin", "recycle bin"],
  ["the originals are in the recycle bin", "recycle bin"],
  ["Game.nsp: the original is kept: its drive has no recycle bin; 2 originals are in the recycle bin", "recycle bin"],
  ["combined into Game.nsp; the original is deleted for good: it is too big for the recycle bin of its drive", "for good"],
  ["the original is kept: its path is too long for the recycle bin", "too long"],
  ["2 files in 1 package, 4.0 KB → 1.0 KB: 2 with zstd; the dump folder is in the recycle bin: the NUP holds all its files, checked", "recycle bin"],
  ["2 files in 1 package, 4.0 KB → 1.0 KB: 2 with zstd; the dump folder is kept: some of its files are not in the NUP as they are, and it goes to the recycle bin only whole", "only whole"],
  ["2 files in 1 package, 4.0 KB → 1.0 KB: 2 with zstd; the dump folder is kept: it could not go to the recycle bin: access is denied", "could not go"],
  ["2 files in 1 package, 4.0 KB → 1.0 KB: 2 with zstd; the dump folder is deleted for good: its drive has no recycle bin", "for good"],
];
// in English too: what the window says in its own words
const ownEnglish = ["-w", " -> ", "-V", "--rm-source", "--nup"];
for (const [note, english] of samples) {
  for (const code of codes) {
    const text = noteText(note, code);
    if (/\$\d/.test(text)) say(code + ": " + note + " gives " + text);
    if ((code !== "en" || ownEnglish.includes(english)) && text.includes(english)) say(code + ": " + note + " keeps " + english + ": " + text);
  }
}
// the decimal mark of the language, as the page writes its own sizes
for (const code of ["es", "fr", "de", "it", "pt", "nl", "ru"]) {
  const text = noteText("8.0 MB -> 42.3 KB, 99.5% smaller", code);
  if (!text.includes("8,0 MB") || !text.includes("42,3 KB") || !text.includes("99,5%")) say(code + ": the figures of a note keep their point: " + text);
}

// the texts the page asks for by name are there
const page = fs.readdirSync(path.join(dir, "js")).filter(name => name.endsWith(".js")).sort().map(name => fs.readFileSync(require("path").join(path.join(dir, "js"), name), "utf8")).join("\n") + fs.readFileSync(path.join(dir, "index.html"), "utf8");
for (const found of page.matchAll(/\bt\("([A-Za-z0-9]+)"\)|data-t(?:-title|-label|-placeholder)?="([A-Za-z0-9]+)"/g)) {
  const key = found[1] || found[2];
  if (!(key in en)) say("the page asks for " + key + ", which has no text");
}

console.log(problems.join("\n"));
`

// The page and its texts: every script of it reads, the 11 languages have the same texts with
// the same arguments and fields, the plurals agree, each note rule has its text with the parts it
// finds, the notes of NXPress come out translated, and the texts the page asks for are there.
func TestFrontendTexts(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	scripts, _ := filepath.Glob(filepath.Join("frontend", "js", "*.js"))
	texts, _ := filepath.Glob(filepath.Join("frontend", "i18n", "*.js"))
	for _, script := range append(scripts, texts...) {
		if out, err := exec.Command(node, "--check", script).CombinedOutput(); err != nil {
			t.Errorf("%s does not read: %s", script, out)
		}
	}
	out, err := exec.Command(node, "-e", frontendChecks, "frontend").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, problem := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if problem != "" {
			t.Error(problem)
		}
	}
}

// dropChecks runs watchDrops of the page in node, on a window and a runtime of its own, and
// prints one line for each problem it finds.
const dropChecks = `
"use strict";
const fs = require("fs"), vm = require("vm");
const source = fs.readdirSync(process.argv[1]).filter(name => name.endsWith(".js")).sort().map(name => fs.readFileSync(require("path").join(process.argv[1], name), "utf8")).join("\n").replace(/\r\n/g, "\n");
const start = source.indexOf("function watchDrops(");
const code = source.slice(start, source.indexOf("\n}\n", start) + 3);
const context = {};
vm.createContext(context);
vm.runInContext(code + "this.watchDrops = watchDrops;", context);
const from = source.indexOf("function takeDrops(");
vm.runInContext(from < 0 ? "" : source.slice(from, source.indexOf("\n}\n", from) + 3) + "this.takeDrops = takeDrops;", context);

const problems = [];
const listeners = () => {
  const on = {};
  return { addEventListener: (name, fn) => (on[name] = on[name] || []).push(fn), fire: (name, event) => (on[name] || []).forEach(fn => fn(event || {})) };
};
const files = { dataTransfer: { types: ["Files"], items: [1, 2] } };
function setup(busy, linux) {
  const target = listeners(), layer = listeners(), events = {};
  const runtime = { EventsOn: (name, fn) => { events[name] = fn; } };
  const seen = { shown: false, count: 0 };
  context.watchDrops(target, runtime, layer, () => busy, (show, count) => { seen.shown = show; if (show) seen.count = count; }, () => !!linux);
  return { target, layer, seen, drop: () => events["wails:file-drop"](10, 10, ["a.nsp"]) };
}
const want = (what, got, expected) => { if (got !== expected) problems.push(what + ": " + got + ", not " + expected); };

// over the window and into an element of it, then out of both: the layer goes only at the end
let w = setup(false);
w.target.fire("dragenter", files);
w.target.fire("dragenter", files);
want("dragged over", w.seen.shown, true);
want("how many files", w.seen.count, 2);
w.target.fire("dragleave");
want("out of the element only", w.seen.shown, true);
w.target.fire("dragleave");
want("out of the window", w.seen.shown, false);

// dropped on the page (Windows)
w.target.fire("dragenter", files);
w.target.fire("drop");
want("dropped on the page", w.seen.shown, false);

// dropped where the system takes it (macOS): no drop and no leave for the page, the files only
w = setup(false);
w.target.fire("dragenter", files);
w.target.fire("dragenter", files);
w.drop();
want("files handed over by the system", w.seen.shown, false);
// the drags after it start from nothing: one leave ends the layer again
w.target.fire("dragenter", files);
w.target.fire("dragleave");
want("the next drag, out of the window", w.seen.shown, false);

// the mouse moving on the layer: no drag is going on
w.target.fire("dragenter", files);
w.layer.fire("mousemove");
want("the mouse moving on the layer", w.seen.shown, false);

// no layer while NXPress works, nor for what is not files
w = setup(true);
w.target.fire("dragenter", files);
want("while working", w.seen.shown, false);
w = setup(false);
w.target.fire("dragenter", { dataTransfer: { types: ["text/plain"] } });
want("text dragged", w.seen.shown, false);

// the browser of the window on Linux tells of files as a list of addresses, with no way to count
// them; what is dragged from the page itself is no file, and on the other systems a link is not
const addresses = { dataTransfer: { types: ["text/uri-list", "text/html"], items: [1, 2] } };
w = setup(false, true);
w.target.fire("dragenter", addresses);
want("files dragged on Linux", w.seen.shown, true);
want("how many files on Linux", w.seen.count, 0);
w.drop();
want("files dropped on Linux", w.seen.shown, false);
w.target.fire("dragstart");
w.target.fire("dragenter", addresses);
want("a link of the page dragged on Linux", w.seen.shown, false);
w.target.fire("dragleave");
w.target.fire("dragend");
w.target.fire("dragenter", addresses);
want("files dragged on Linux after a link of the page", w.seen.shown, true);
w = setup(false);
w.target.fire("dragenter", addresses);
want("a link dragged on Windows or macOS", w.seen.shown, false);

// nothing dragged over the window or dropped on it is taken by its browser, files or not (#120)
for (const types of [["Files"], ["text/uri-list"], ["text/plain"], []]) {
  for (const name of ["dragover", "drop"]) {
    let kept = false;
    w.target.fire(name, { dataTransfer: { types }, preventDefault: () => { kept = true; } });
    want(name + " of " + (types.join() || "nothing") + " kept from the browser", kept, true);
  }
}

// the files are taken wherever they are dropped, as the layer says, which is gone by then; not
// while the window takes none
{
  let taken = null, open = true, given = null;
  const runtime = { OnFileDrop: (fn, target) => { given = { fn, target }; } };
  if (!context.takeDrops) problems.push("no takeDrops");
  else {
    context.takeDrops(runtime, () => open, paths => { taken = paths; });
    want("only over a part of the window", given.target, false);
    given.fn(10, 10, ["a.nsp"]);
    want("files taken", String(taken), "a.nsp");
    taken = null; open = false;
    given.fn(10, 10, ["b.nsp"]);
    want("files taken while the window takes none", taken, null);
  }
}

console.log(problems.join("\n"));
`

// The layer of a drop goes once the files are dropped, also when the system takes the drop and
// the page gets neither a drop nor a leave, as on macOS (#46): it covered the window, and nothing
// could be clicked.
func TestDropLayerEnds(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	out, err := exec.Command(node, "-e", dropChecks, "frontend/js").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, problem := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if problem != "" {
			t.Error(problem)
		}
	}
}

// The right click opens a menu only in the fields that hold text: in a checkbox, or in any other
// place, it would be the one of a web page, with Reload and Print (#189).
func TestRightClickMenu(t *testing.T) {
	style, err := os.ReadFile(filepath.Join("frontend", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(style), ":root { --default-contextmenu: hide; }") {
		t.Error("the menu is not hidden out of the fields")
	}
	rule := regexp.MustCompile(`textarea, input:not\(([^)]*)\) \{ --default-contextmenu: auto; \}`).FindStringSubmatch(string(style))
	if rule == nil {
		t.Fatal("the text fields have no menu")
	}
	scripts, _ := filepath.Glob(filepath.Join("frontend", "js", "*.js"))
	kinds := 0
	for _, name := range append(scripts, filepath.Join("frontend", "index.html")) {
		page, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range regexp.MustCompile(`<input[^>]*? type="([a-z]+)"`).FindAllStringSubmatch(string(page), -1) {
			kinds++
			text := slices.Contains([]string{"text", "search", "number"}, field[1])
			if left := strings.Contains(rule[1], `[type="`+field[1]+`"]`); left == text {
				t.Errorf("%s: a field of type %s, menu %t", name, field[1], !left)
			}
		}
	}
	if kinds == 0 {
		t.Error("no field found")
	}
}
