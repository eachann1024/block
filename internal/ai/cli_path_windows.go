//go:build windows

package ai

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"block/internal/theme"
	"golang.org/x/sys/windows/registry"
)

func platformExtraPATHDirs(home string) []string {
	var dirs []string
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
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

	// Read fresh User and Machine PATH from Windows Registry so CLIs installed
	// while Block is already open are discovered without restarting Block.
	for _, entry := range []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Environment`},
		{registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`},
	} {
		if raw := readRegistryEnvValue(entry.root, entry.path, "Path"); raw != "" {
			for _, part := range filepath.SplitList(raw) {
				add(part)
			}
		}
	}

	appData := os.Getenv("APPDATA")
	localAppData := os.Getenv("LOCALAPPDATA")
	programFiles := os.Getenv("ProgramFiles")
	programFilesX86 := os.Getenv("ProgramFiles(x86)")
	programData := os.Getenv("ProgramData")
	if programData == "" {
		programData = `C:\ProgramData`
	}

	if appData != "" {
		add(filepath.Join(appData, "npm"))
		add(filepath.Join(appData, "pnpm"))
		add(filepath.Join(appData, "Yarn", "bin"))
		add(filepath.Join(appData, "fnm", "aliases", "default"))
		addGlobDesc(filepath.Join(appData, "fnm", "node-versions", "*", "installation"))
		add(filepath.Join(appData, "nvm"))
		addGlobDesc(filepath.Join(appData, "nvm", "v*"))
		addGlobDesc(filepath.Join(appData, "Python", "Python*", "Scripts"))
	}
	if localAppData != "" {
		add(filepath.Join(localAppData, "pnpm"))
		add(filepath.Join(localAppData, "Yarn", "bin"))
		add(filepath.Join(localAppData, "Volta", "bin"))
		add(filepath.Join(localAppData, "fnm", "aliases", "default"))
		addGlobDesc(filepath.Join(localAppData, "fnm", "node-versions", "*", "installation"))
		add(filepath.Join(localAppData, "codebuddy", "bin"))
		add(filepath.Join(localAppData, "cursor-agent"))
		add(filepath.Join(localAppData, "Programs", "cursor", "resources", "app", "bin"))
		add(filepath.Join(localAppData, "Programs", "Antigravity", "bin"))
		add(filepath.Join(localAppData, "antigravity", "bin"))
		add(filepath.Join(localAppData, "Microsoft", "WinGet", "Links"))
		addGlobDesc(filepath.Join(localAppData, "Programs", "Python", "Python*", "Scripts"))
	}
	if nvmSym := os.Getenv("NVM_SYMLINK"); nvmSym != "" {
		add(nvmSym)
	}
	if home != "" {
		for _, rel := range []string{
			`.local\bin`,
			`.kimi-code\bin`,
			`.opencode\bin`,
			`.codebuddy\bin`,
			`.bun\bin`,
			`.cargo\bin`,
			`.volta\bin`,
			`go\bin`,
			`scoop\shims`,
		} {
			add(filepath.Join(home, rel))
		}
	}
	add(filepath.Join(programData, "chocolatey", "bin"))
	if programFiles != "" {
		add(filepath.Join(programFiles, "nodejs"))
	}
	if programFilesX86 != "" {
		add(filepath.Join(programFilesX86, "nodejs"))
	}
	return dirs
}

func readRegistryEnvValue(root registry.Key, subkey, name string) string {
	k, err := registry.OpenKey(root, subkey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	val, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	if expanded, err := registry.ExpandString(val); err == nil {
		val = expanded
	}
	return val
}

func platformLookupEnv(key string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	for _, entry := range []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Environment`},
		{registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`},
	} {
		if v := strings.TrimSpace(readRegistryEnvValue(entry.root, entry.path, key)); v != "" {
			return v
		}
	}
	return ""
}

func expandPlatformEnv(p string) string {
	if !strings.Contains(p, "%") {
		return p
	}
	var b strings.Builder
	for i := 0; i < len(p); {
		if p[i] == '%' {
			if end := strings.IndexByte(p[i+1:], '%'); end > 0 {
				name := p[i+1 : i+1+end]
				if val, ok := os.LookupEnv(name); ok {
					b.WriteString(val)
					i += end + 2
					continue
				}
			}
		}
		b.WriteByte(p[i])
		i++
	}
	return b.String()
}

func isWindowsExecExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".exe", ".cmd", ".bat", ".com":
		return true
	default:
		return false
	}
}

func windowsExecExtensions() []string {
	var exts []string
	seen := make(map[string]bool)
	add := func(e string) {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			return
		}
		if e[0] != '.' {
			e = "." + e
		}
		if !isWindowsExecExt(e) || seen[e] {
			return
		}
		seen[e] = true
		exts = append(exts, e)
	}
	if raw := os.Getenv("PATHEXT"); raw != "" {
		for _, part := range strings.Split(raw, ";") {
			add(part)
		}
	}
	for _, fallback := range []string{".exe", ".cmd", ".bat", ".com"} {
		add(fallback)
	}
	return exts
}

func findPlatformExecutable(cand string) (string, bool) {
	if isWindowsExecExt(filepath.Ext(cand)) {
		info, err := os.Stat(cand)
		if err == nil && !info.IsDir() {
			abs, err := filepath.Abs(cand)
			return abs, err == nil
		}
		return "", false
	}
	for _, ext := range windowsExecExtensions() {
		full := cand + ext
		info, err := os.Stat(full)
		if err == nil && !info.IsDir() {
			abs, err := filepath.Abs(full)
			return abs, err == nil
		}
	}
	return "", false
}

func validatePlatformCustomBinary(cand string) (string, string) {
	ext := strings.ToLower(filepath.Ext(cand))
	if ext == "" {
		if resolved, ok := findPlatformExecutable(cand); ok {
			return resolved, ""
		}
	}
	info, err := os.Stat(cand)
	if err != nil {
		return "", theme.Tr("指定的可执行文件不存在", "Specified executable path does not exist")
	}
	if info.IsDir() {
		return "", theme.Tr("指定路径是文件夹，请填写可执行文件路径", "Specified path is a directory; enter an executable path")
	}
	if !isWindowsExecExt(ext) {
		return "", theme.Tr("Windows 请选择 .exe、.cmd 或 .bat 可执行文件", "On Windows, select an .exe, .cmd, or .bat executable")
	}
	abs, err := filepath.Abs(cand)
	if err != nil {
		return "", theme.Tr("指定的可执行文件路径无效", "Specified executable path is invalid")
	}
	return abs, ""
}
