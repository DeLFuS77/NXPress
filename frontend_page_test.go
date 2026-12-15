package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// pageScript is the script of the window as the page loads it: the parts of frontend/js, in
// their order.
func pageScript() (string, error) {
	names, err := filepath.Glob(filepath.Join("frontend", "js", "*.js"))
	if err != nil {
		return "", err
	}
	sort.Strings(names)
	var all strings.Builder
	for _, name := range names {
		part, err := os.ReadFile(name)
		if err != nil {
			return "", err
		}
		all.Write(part)
		all.WriteString("\n")
	}
	return all.String(), nil
}
