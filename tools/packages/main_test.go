package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/blake2b"

	"github.com/DeLFuS77/NXPress/internal/selfupdate"
)

const sums = "aa11111111111111111111111111111111111111111111111111111111111111  nxpress-1.7.45-windows-x64-setup.exe\n" +
	"bb22222222222222222222222222222222222222222222222222222222222222  nxpress-1.7.45-macos-apple-silicon.dmg\n" +
	"cc33333333333333333333333333333333333333333333333333333333333333  nxpress-1.7.45-macos-intel.dmg\n"

// release gives the files of a release signed with a key of the test, and the key.
func release(t *testing.T, listed string, published string) (func(string) ([]byte, error), []selfupdate.PublicKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := [8]byte{1, 2, 3, 4, 5, 6, 7, 8}
	hash := blake2b.Sum512([]byte(listed))
	file := ed25519.Sign(private, hash[:])
	comment := "NXPress 1.7.45"
	global := ed25519.Sign(private, append(append([]byte{}, file...), comment...))
	head := append(append([]byte("ED"), id[:]...), file...)
	signature := "untrusted comment: test\n" + base64.StdEncoding.EncodeToString(head) + "\ntrusted comment: " + comment + "\n" +
		base64.StdEncoding.EncodeToString(global) + "\n"
	files := map[string]string{
		downloads + "1.7.45/SHA256SUMS.txt":         listed,
		downloads + "1.7.45/SHA256SUMS.txt.minisig": signature,
		releases + "1.7.45":                         published,
	}
	return func(url string) ([]byte, error) {
		if text, ok := files[url]; ok {
			return []byte(text), nil
		}
		return nil, errors.New("not found: " + url)
	}, []selfupdate.PublicKey{{ID: id, Key: public}}
}

func TestPackagesOfAVersion(t *testing.T) {
	get, keys := release(t, sums, `{"published_at":"2026-12-28T10:00:00Z"}`)
	files, err := packagesOf("1.7.45", get, keys)
	if err != nil {
		t.Fatal(err)
	}
	folder := "winget/manifests/d/DeLFuS77/NXPress/1.7.45/DeLFuS77.NXPress"
	for path, want := range map[string][]string{
		folder + ".yaml":              {"PackageVersion: 1.7.45", "ManifestType: version"},
		folder + ".installer.yaml":    {"InstallerSha256: AA11", "/download/1.7.45/nxpress-1.7.45-windows-x64-setup.exe", "ReleaseDate: 2026-12-28"},
		folder + ".locale.en-US.yaml": {"/tag/1.7.45", "License: AGPL-3.0"},
		"homebrew/Casks/nxpress.rb":   {`version "1.7.45"`, `sha256 "bb22`, `sha256 "cc33`, `nxpress-#{version}-macos-#{arch}.dmg`},
	} {
		for _, text := range want {
			if !strings.Contains(files[path], text) {
				t.Errorf("%s has no %q:\n%s", path, text, files[path])
			}
		}
	}
	if len(files) != 4 {
		t.Errorf("%d files", len(files))
	}
}

// No files for a version without a good signature, not published, or without one of the files.
func TestPackagesRefused(t *testing.T) {
	published := `{"published_at":"2026-12-28T10:00:00Z"}`
	get, keys := release(t, sums, published)
	_, others := release(t, sums, published)
	draft, draftKeys := release(t, sums, `{"published_at":null}`)
	short, shortKeys := release(t, strings.SplitAfter(sums, "\n")[0], published)
	for name, c := range map[string]struct {
		version string
		get     func(string) ([]byte, error)
		keys    []selfupdate.PublicKey
	}{
		"another key":   {"1.7.45", get, others},
		"a draft":       {"1.7.45", draft, draftKeys},
		"without a dmg": {"1.7.45", short, shortKeys},
		"no version":    {"latest", get, keys},
		"not there":     {"1.7.46", get, keys},
	} {
		if files, err := packagesOf(c.version, c.get, c.keys); err == nil {
			t.Errorf("%s: %d files", name, len(files))
		}
	}
}
