package plugins

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"sync"

	"block/internal/icons"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
)

const skinUIVersion = 2

// A companion keeps the original, strictly decoded skin usable on older hosts.
// Nothing in this file can register commands, event handlers or layout bounds.
type skinUIFile struct {
	Version       int                                  `json:"schema_version"`
	Icons         map[string]DuoIconSpec               `json:"icons,omitempty"`
	Illustrations map[icons.MascotState]skinImageFiles `json:"illustrations,omitempty"`
	Sidebar       *struct {
		Scene  string          `json:"scene"`
		Image  *skinImageFiles `json:"image,omitempty"`
		Motion string          `json:"motion,omitempty"`
	} `json:"sidebar,omitempty"`
	Actions []string `json:"start_actions,omitempty"`
}

type skinImageFiles struct {
	Light string `json:"light"`
	Dark  string `json:"dark,omitempty"`
}

// During installation only, validate shared illustrations once per content
// digest. Paths, formats and pixel limits are still checked for each skin.
// Bound simultaneous decodes and release the decoded bitmaps immediately.
type skinImageChecks struct {
	seen  map[[32]byte]bool
	slots chan struct{}
	wg    sync.WaitGroup
	once  sync.Once
	err   error
}

func (v *skinImageChecks) queue(name string, raw []byte) {
	key := sha256.Sum256(raw)
	if v.seen[key] {
		return
	}
	v.seen[key] = true
	v.slots <- struct{}{}
	v.wg.Go(func() {
		defer func() { <-v.slots }()
		if img, err := ui.DecodeImage(raw); err != nil || img == nil {
			v.once.Do(func() { v.err = fmt.Errorf("cannot decode theme image %s", name) })
		}
	})
}

type skinImages struct {
	checks  *skinImageChecks
	root    *os.Root
	decoded map[string]ui.ImageSource
	pixels  int64
}

func (s *skinImages) load(name string) (ui.ImageSource, error) {
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00\r\n") || len(name) > 256 {
		return nil, fmt.Errorf("invalid theme image path %q", name)
	}
	if img, ok := s.decoded[name]; ok {
		return img, nil
	}
	ext := strings.ToLower(path.Ext(name))
	if ext != ".png" && ext != ".webp" {
		return nil, fmt.Errorf("%q must be PNG or WebP", name)
	}
	raw, err := readPluginFile(s.root, name, 2<<20)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || "."+format != ext || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
		return nil, fmt.Errorf("invalid theme image or dimensions: %s", name)
	}
	s.pixels += int64(cfg.Width) * int64(cfg.Height)
	if s.pixels > 8<<20 {
		return nil, errors.New("theme images exceed 8 Mi pixels")
	}
	if s.checks != nil {
		s.checks.queue(name, raw)
		s.decoded[name] = nil
		return nil, nil
	}
	img, err := ui.DecodeImage(raw)
	if err != nil || img == nil {
		return nil, fmt.Errorf("cannot decode theme image %s", name)
	}
	s.decoded[name] = img
	return img, nil
}

func (s *skinImages) pair(files skinImageFiles) ([2]ui.ImageSource, error) {
	var pair [2]ui.ImageSource
	light, err := s.load(files.Light)
	if err != nil {
		return pair, err
	}
	pair[0], pair[1] = light, light
	if files.Dark != "" {
		pair[1], err = s.load(files.Dark)
	}
	return pair, err
}

func validProductIconKey(key string) bool {
	if rest, ok := strings.CutPrefix(key, "plugin:"); ok {
		plugin, button, found := strings.Cut(rest, "/")
		return found && pluginIDRe.MatchString(plugin) && contribIDRe.MatchString(button)
	}
	return icons.IsProductIcon(key)
}

func readSkinUI(root *os.Root, skin string, checks *skinImageChecks) (theme.SkinUI, error) {
	var out theme.SkinUI
	file := strings.TrimSuffix(skin, path.Ext(skin)) + ".ui.json"
	raw, err := readPluginFile(root, file, maxThemeSkinFileBytes)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := checkNoDuplicateJSONKeys(raw); err != nil {
		return out, fmt.Errorf("%s: %w", file, err)
	}
	var def skinUIFile
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&def); err != nil {
		return out, err
	}
	if def.Version != 1 {
		return out, errors.New("expected one UI object with schema_version 1")
	}
	if len(def.Icons) > 256 {
		return out, errors.New("icons allows at most 256 entries")
	}
	if len(def.Icons) > 0 {
		pack := make(map[string]*theme.ProductIcon, len(def.Icons))
		for id, ic := range def.Icons {
			if !validProductIconKey(id) {
				return out, fmt.Errorf("unknown product icon %q", id)
			}
			if err := validateContribIcon("icons."+id, ic); err != nil {
				return out, err
			}
			glyph, err := icons.CompileProductIcon(ic.FillPaths, ic.StrokePaths, ic.AccentPaths, ic.AccentFillPaths)
			if err != nil {
				return out, fmt.Errorf("icons.%s: %w", id, err)
			}
			pack[id] = glyph
		}
		out.Icon = func(id string) *theme.ProductIcon { return pack[id] }
	}
	images := skinImages{checks: checks, root: root, decoded: make(map[string]ui.ImageSource)}
	if len(def.Illustrations) > 0 {
		art := make(map[string][2]ui.ImageSource)
		for state, files := range def.Illustrations {
			if !icons.IsMascot(state) {
				return out, fmt.Errorf("unknown illustration %q", state)
			}
			pair, err := images.pair(files)
			if err != nil {
				return out, fmt.Errorf("illustrations.%s: %w", state, err)
			}
			art[string(state)] = pair
		}
		out.Illustration = func(key string, dark bool) ui.ImageSource {
			if dark {
				return art[key][1]
			}
			return art[key][0]
		}
	}
	if side := def.Sidebar; side != nil {
		switch side.Scene {
		case "image":
			if side.Image == nil || (side.Motion != "" && side.Motion != "still" && side.Motion != "drift") {
				return out, errors.New("sidebar image requires image and supports still or drift")
			}
			pair, err := images.pair(*side.Image)
			if err != nil {
				return out, fmt.Errorf("sidebar: %w", err)
			}
			out.Sidebar.Light, out.Sidebar.Dark = pair[0], pair[1]
			out.Sidebar.Drift = side.Motion == "drift"
		default:
			if side.Image != nil || side.Motion != "" {
				return out, errors.New("named scenes supply their own layers and motion")
			}
			out.Sidebar.Layers, err = readScene(root, skin, side.Scene)
			if err != nil {
				return out, err
			}
		}
		out.Sidebar.Scene = side.Scene
	}
	if def.Actions != nil {
		if len(def.Actions) > len(out.StartActions) || !slices.Contains(def.Actions, "write") {
			return out, errors.New("start_actions requires write and allows at most three actions")
		}
		for i, id := range def.Actions {
			switch id {
			case "write", "search", "ai", "new-folder", "open-folder":
			default:
				return out, fmt.Errorf("unknown start action %q", id)
			}
			if slices.Contains(def.Actions[:i], id) {
				return out, fmt.Errorf("duplicate start action %q", id)
			}
			out.StartActions[i] = id
		}
	}
	return out, nil
}
