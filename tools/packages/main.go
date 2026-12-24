// Command packages writes what winget and Homebrew need to install a published version of
// NXPress: the three manifests of winget and the cask of Homebrew. It publishes nothing.
//
//	go run ./tools/packages 1.7.45
//
// The checksums come from SHA256SUMS.txt of the release, taken only with the signature of the
// maintainer (see tools/releasesign), so a version not signed yet gives none. They are written
// to out/packages, in the folders the repositories of winget and of the tap have.
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
	"time"

	"github.com/DeLFuS77/NXPress/internal/selfupdate"
)

const (
	downloads = "https://github.com/DeLFuS77/NXPress/releases/download/"
	releases  = "https://api.github.com/repos/DeLFuS77/NXPress/releases/tags/"
)

var versionTag = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

//go:embed templates
var templates embed.FS

func main() {
	out := flag.String("out", filepath.Join("out", "packages"), "the folder to write them in")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/packages [-out folder] <version>")
		os.Exit(2)
	}
	files, err := packagesOf(flag.Arg(0), get, selfupdate.Keys())
	if err == nil {
		err = write(*out, files)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "packages:", err)
		os.Exit(1)
	}
}

// packagesOf gives the files of a version, by their paths.
func packagesOf(version string, get func(url string) ([]byte, error), keys []selfupdate.PublicKey) (map[string]string, error) {
	if !versionTag.MatchString(version) {
		return nil, fmt.Errorf("%q is not the number of a version, as 1.7.45", version)
	}
	base := downloads + version + "/"
	sums, err := get(base + selfupdate.SumsName)
	if err != nil {
		return nil, err
	}
	signature, err := get(base + selfupdate.SignatureName)
	if err != nil {
		return nil, err
	}
	if _, err := selfupdate.Verify(sums, signature, keys); err != nil {
		return nil, err
	}
	release, err := get(releases + version)
	if err != nil {
		return nil, err
	}
	var published struct {
		At time.Time `json:"published_at"`
	}
	if err := json.Unmarshal(release, &published); err != nil {
		return nil, err
	}
	if published.At.IsZero() {
		return nil, fmt.Errorf("%s is not published", version)
	}
	listed := selfupdate.ParseSums(sums)
	data := struct{ Version, Base, Date, Setup, Apple, Intel string }{
		Version: version, Base: base, Date: published.At.UTC().Format(time.DateOnly),
		Setup: "nxpress-" + version + "-windows-x64-setup.exe",
		Apple: "nxpress-" + version + "-macos-apple-silicon.dmg",
		Intel: "nxpress-" + version + "-macos-intel.dmg",
	}
	functions := template.FuncMap{
		"upper": strings.ToUpper,
		"sum": func(name string) (string, error) {
			if listed[name] == "" {
				return "", fmt.Errorf("the release has no %s", name)
			}
			return listed[name], nil
		},
	}
	winget := "winget/manifests/d/DeLFuS77/NXPress/" + version + "/DeLFuS77.NXPress"
	files := map[string]string{}
	for name, path := range map[string]string{
		"version.yaml":   winget + ".yaml",
		"installer.yaml": winget + ".installer.yaml",
		"locale.yaml":    winget + ".locale.en-US.yaml",
		"nxpress.rb":     "homebrew/Casks/nxpress.rb",
	} {
		page, err := template.New(name).Funcs(functions).ParseFS(templates, "templates/"+name)
		if err != nil {
			return nil, err
		}
		text := strings.Builder{}
		if err := page.Execute(&text, data); err != nil {
			return nil, err
		}
		files[path] = strings.ReplaceAll(text.String(), "\r\n", "\n")
	}
	return files, nil
}

func write(folder string, files map[string]string) error {
	for path, text := range files {
		path = filepath.Join(folder, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}
		fmt.Println(path)
	}
	return nil
}

func get(url string) ([]byte, error) {
	client := http.Client{Timeout: time.Minute}
	response, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, response.Status)
	}
	return io.ReadAll(io.LimitReader(response.Body, 4<<20))
}
