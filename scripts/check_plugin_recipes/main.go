package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"

	"block/internal/plugins"
	"block/internal/plugins/wasmrt"
)

type recipeTarget struct {
	Locale string `json:"locale"`
	Key    string `json:"key"`
	Dir    string `json:"dir"`
}

type checkError struct {
	Locale  string `json:"locale"`
	Key     string `json:"key"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type checkResult struct {
	Checked int          `json:"checked"`
	Errors  []checkError `json:"errors"`
}

func main() {
	var targets []recipeTarget
	if err := json.NewDecoder(os.Stdin).Decode(&targets); err != nil {
		fmt.Fprintf(os.Stderr, "check_plugin_recipes: decode stdin: %v\n", err)
		os.Exit(2)
	}

	res := checkResult{
		Checked: len(targets),
		Errors:  make([]checkError, 0),
	}

	for _, t := range targets {
		res.Errors = append(res.Errors, validateRecipeDir(t)...)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(res); err != nil {
		fmt.Fprintf(os.Stderr, "check_plugin_recipes: encode stdout: %v\n", err)
		os.Exit(2)
	}
}

func validateRecipeDir(t recipeTarget) []checkError {
	var errs []checkError
	addErr := func(rule, msg string) {
		errs = append(errs, checkError{
			Locale:  t.Locale,
			Key:     t.Key,
			Rule:    rule,
			Message: msg,
		})
	}

	m, err := plugins.LoadManifest(t.Dir)
	if err != nil {
		addErr("manifest", err.Error())
		return errs
	}

	if !hasContributesKey(m.Contributes, t.Key) {
		addErr("contributes-key", fmt.Sprintf("manifest.json must declare a non-empty contributes.%s", t.Key))
	}

	if m.Entry.JS != "" {
		if err := wasmrt.ValidateEntryFile(t.Dir, m.Entry.JS, 0, ".js", ".mjs"); err != nil {
			addErr("entry-js", err.Error())
		}
	}
	if m.Entry.Wasm != "" {
		if err := wasmrt.ValidateEntryFile(t.Dir, m.Entry.Wasm, wasmrt.MaxWasmEntryBytes, ".wasm"); err != nil {
			addErr("entry-wasm", err.Error())
		}
	}

	if m.Contributes != nil {
		for _, item := range m.Contributes.MenubarItems {
			for _, entry := range item.Menu {
				if entry.Input == "clipboard" && !m.HasPermission(plugins.PermClipboardRead) {
					addErr("menubar-clipboard", fmt.Sprintf("contributes.menubar_items %q menu %q uses input \"clipboard\" without declaring %q", item.ID, entry.ID, plugins.PermClipboardRead))
				}
			}
		}
		if len(m.Contributes.Languages) > 0 {
			if err := plugins.ValidatePluginLanguages(t.Dir, m); err != nil {
				addErr("languages", err.Error())
			}
		}
		if len(m.Contributes.FileIcons) > 0 {
			if err := plugins.ValidatePluginFileIcons(t.Dir, m); err != nil {
				addErr("file_icons", err.Error())
			}
		}
		if len(m.Contributes.Themes) > 0 {
			if err := plugins.ValidatePluginThemes(t.Dir, m); err != nil {
				addErr("themes", err.Error())
			}
		}
		if len(m.Contributes.Stages) > 0 || len(m.Contributes.InlineViews) > 0 {
			if err := plugins.ValidatePluginStages(t.Dir, m); err != nil {
				addErr("stages", err.Error())
			}
		}
		if len(m.Contributes.FileViewers) > 0 {
			if err := plugins.ValidatePluginFileViewers(t.Dir, m); err != nil {
				addErr("file_viewers", err.Error())
			}
		}
	}

	return errs
}

func hasContributesKey(c *plugins.Contributes, targetKey string) bool {
	if c == nil || targetKey == "" {
		return false
	}
	v := reflect.ValueOf(*c)
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		tag := t.Field(i).Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		key := strings.Split(tag, ",")[0]
		if key != targetKey {
			continue
		}
		fv := v.Field(i)
		switch fv.Kind() {
		case reflect.Slice, reflect.Array, reflect.Map, reflect.String:
			return fv.Len() > 0
		default:
			return !fv.IsZero()
		}
	}
	return false
}
