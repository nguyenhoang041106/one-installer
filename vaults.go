package main

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

// vaults lists the vaults that Obsidian knows on this computer. The one called
// Second Brain comes first, then the one that was opened last.
func (a *App) vaults(appData string) []string {
	var known struct {
		Vaults map[string]struct {
			Path string
			Ts   int64
		}
	}
	if b, err := os.ReadFile(filepath.Join(appData, "obsidian", "obsidian.json")); err == nil {
		json.Unmarshal(b, &known)
	}
	type vault struct {
		path string
		ts   int64
	}
	usual := filepath.Join(a.places.Documents, "Second Brain")
	list := []vault{{usual, 0}}
	for _, v := range known.Vaults {
		list = append(list, vault{filepath.Clean(v.Path), v.Ts})
	}
	slices.SortFunc(list, func(x, y vault) int {
		first := func(v vault) int {
			if filepath.Base(v.path) == "Second Brain" {
				return 0
			}
			return 1
		}
		return cmp.Or(cmp.Compare(first(x), first(y)), cmp.Compare(y.ts, x.ts), cmp.Compare(x.path, y.path))
	})
	var out []string
	for _, v := range list {
		if checkVault(v.path) == nil && !slices.ContainsFunc(out, func(o string) bool { return sameFolder(o, v.path) }) {
			out = append(out, v.path)
		}
	}
	return out
}
