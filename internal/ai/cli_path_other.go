//go:build !windows

package ai

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"block/internal/theme"
)

func platformExtraPATHDirs(home string) []string {
	var dirs []string
	add := func(dir string) {
		if dir != "" {
			dirs = append(dirs, dir)
		}
	}
	addGlobDesc := func(pattern string) {
		matches, _ := filepath.Glob(pattern)
		slices.Sort(matches)
		slices.Reverse(matches)
		for _, m := range matches {
			add(m)
		}
	}

	if home != "" {
		for _, rel := range []string{
			".npm-global/bin",
			".npm-packages/bin",
			".local/share/fnm/aliases/default/bin",
			".fnm/aliases/default/bin",
			".local/bin",
			".bun/bin",
			".cargo/bin",
			"go/bin",
			".opencode/bin",
			".kimi-code/bin",
			".codebuddy/bin",
			".volta/bin",
			".yarn/bin",
			".asdf/shims",
			".mise/shims",
			".local/share/mise/shims",
			".local/share/pnpm",
			".nix-profile/bin",
		} {
			add(filepath.Join(home, rel))
		}
		if runtime.GOOS == "darwin" {
			add(filepath.Join(home, "Library/pnpm"))
			add(filepath.Join(home, "Library/Application Support/fnm/aliases/default/bin"))
			addGlobDesc(filepath.Join(home, "Library/Application Support/fnm/node-versions/*/installation/bin"))
		}
		// Apps opened from the Dock or desktop launcher do not inherit shell-managed PATH entries.
		addGlobDesc(filepath.Join(home, ".nvm/versions/node/*/bin"))
		addGlobDesc(filepath.Join(home, ".local/share/fnm/node-versions/*/installation/bin"))
		addGlobDesc(filepath.Join(home, ".local/share/mise/installs/node/*/bin"))
	}

	if runtime.GOOS == "darwin" {
		for _, fixed := range []string{
			"/opt/homebrew/bin",
			"/opt/local/bin",
			"/usr/local/bin",
			"/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS",
			"/Applications/Cursor.app/Contents/Resources/app/bin",
		} {
			add(fixed)
		}
	} else {
		for _, fixed := range []string{
			"/home/linuxbrew/.linuxbrew/bin",
			"/snap/bin",
			"/usr/local/bin",
		} {
			add(fixed)
		}
	}

	for _, fixed := range []string{
		"/nix/var/nix/profiles/default/bin",
		"/usr/bin",
		"/bin",
		"/usr/sbin",
		"/sbin",
	} {
		add(fixed)
	}
	return dirs
}

func platformLookupEnv(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

func expandPlatformEnv(p string) string {
	return p
}

func findPlatformExecutable(cand string) (string, bool) {
	info, err := os.Stat(cand)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return "", false
	}
	abs, err := filepath.Abs(cand)
	return abs, err == nil
}

func validatePlatformCustomBinary(cand string) (string, string) {
	info, err := os.Stat(cand)
	if err != nil {
		return "", theme.Tr("指定的可执行文件不存在", "Specified executable path does not exist")
	}
	if info.IsDir() {
		return "", theme.Tr("指定路径是文件夹，请填写可执行文件路径", "Specified path is a directory; enter an executable path")
	}
	if info.Mode()&0o111 == 0 {
		return "", theme.Tr("指定文件没有可执行权限", "Specified file is not executable")
	}
	abs, err := filepath.Abs(cand)
	if err != nil {
		return "", theme.Tr("指定的可执行文件路径无效", "Specified executable path is invalid")
	}
	return abs, ""
}
