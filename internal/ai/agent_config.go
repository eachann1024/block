package ai

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"block/internal/model"
	"block/internal/theme"
)

// User-defined ACP instances have stable, opaque IDs. Removing and re-adding
// a command cannot make an existing chat refer to a different installation.
func isCustomACP(k model.BackendKind) bool {
	return strings.HasPrefix(string(k), "acp:")
}

func allBackendKinds(cfg model.AIBackendsConfig) []model.BackendKind {
	var custom []model.BackendKind
	for id, opt := range cfg.Adapters {
		if k := model.BackendKind(id); isCustomACP(k) && opt.Added {
			custom = append(custom, k)
		}
	}
	if len(custom) == 0 {
		return model.AllBackends
	}
	slices.Sort(custom)
	return append(slices.Clip(model.AllBackends), custom...)
}

func (c *Controller) backendKinds() []model.BackendKind {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return allBackendKinds(c.backendsCfg)
}

func supportsRestrictedACP(k model.BackendKind) bool {
	return acpAgents[k].canIsolate
}

func restrictedAccess(access string) bool {
	return access == "chat" || access == "notes"
}

func validAgentAccess(k model.BackendKind, access string) bool {
	// Configurations saved before permissions were introduced used native tools.
	return access == "full" || (access == "" && !isCustomACP(k)) ||
		(restrictedAccess(access) && supportsRestrictedACP(k))
}

func resolveManualExecutable(command string) (string, error) {
	command = expandHomePath(command)
	if filepath.IsAbs(command) {
		path, why := validatePlatformCustomBinary(command)
		if why != "" {
			return "", errors.New(why)
		}
		return path, nil
	}
	if command != "" && filepath.Base(command) == command && filepath.VolumeName(command) == "" && !strings.ContainsAny(command, "/\\") {
		for _, dir := range filepath.SplitList(enrichedPATH()) {
			if filepath.IsAbs(dir) {
				if path, ok := findPlatformExecutable(filepath.Join(dir, command)); ok {
					return path, nil
				}
			}
		}
	}
	return "", errors.New(theme.Tr("请输入已安装的命令名或可执行文件的绝对路径。", "Enter an installed command or an absolute executable path."))
}

// AddConfiguredAgent records a confirmed choice. Commands and arguments are
// kept separate, including whitespace and empty arguments. No shell is used.
func (c *Controller) AddConfiguredAgent(kind model.BackendKind, name, path string, args []string, access string) error {
	fresh := kind == ""
	var newKind model.BackendKind
	if fresh || isCustomACP(kind) {
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		newKind = model.BackendKind("acp:" + hex.EncodeToString(id[:]))
		if fresh {
			kind = newKind
		}
	}
	if !supportsCLI(kind) || !validAgentAccess(kind, access) {
		return errors.New(theme.Tr("此 Agent 不支持所选的访问范围。", "This agent does not support the selected access level."))
	}
	name = strings.TrimSpace(name)
	if isCustomACP(kind) {
		if name == "" {
			return errors.New(theme.Tr("请输入 Agent 名称。", "Enter the agent name."))
		}
		var err error
		path, err = resolveManualExecutable(path)
		if err != nil {
			return err
		}
		for _, arg := range args {
			if strings.ContainsRune(arg, 0) {
				return errors.New(theme.Tr("启动参数包含无效字符。", "Invalid character in launch arguments."))
			}
		}
	}
	c.mu.Lock()
	prev := c.backendsCfg
	opt := prev.Adapters[string(kind)]
	if isCustomACP(kind) && !fresh && !opt.Added {
		c.mu.Unlock()
		return errors.New(theme.Tr("此 Agent 已移除。", "This agent has been removed."))
	}
	next := cloneBackendsConfig(prev)
	previousID := kind
	if isCustomACP(kind) {
		if !fresh && (opt.BinaryPath != path || !slices.Equal(args, opt.ACPArgs)) {
			// A changed command may identify a different agent. Never replay
			// the old agent's conversations or restore its pinned model on it.
			delete(next.Adapters, string(kind))
			for i, k := range next.Priority {
				if k == kind {
					next.Priority[i] = newKind
				}
			}
			if next.Selected == kind {
				next.Selected = newKind
			}
			opt = model.AIBackendAdapterOptions{Added: true, Enabled: opt.Enabled}
			kind = newKind
		}
		opt.BinaryPath = path
		opt.ACPArgs = slices.Clone(args)
	}
	if !opt.Added {
		on := true
		opt.Enabled = &on
	}
	opt.Added = true
	opt.Name = name
	opt.Access = access
	if next.Adapters == nil {
		next.Adapters = make(map[string]model.AIBackendAdapterOptions)
	}
	next.Adapters[string(kind)] = opt
	c.backendsCfg = next
	c.ensureValidSelectionLocked()
	if err := c.writeJSONFile("ai-backends.json", c.backendsCfg); err != nil {
		c.backendsCfg = prev
		c.mu.Unlock()
		return err
	}
	c.resetAgentProbeStateLocked(previousID)
	c.invalidateModelCacheLocked(previousID)
	delete(c.backendCommands.entries, previousID)
	delete(c.backendStatuses, previousID)
	if previousID != kind && c.modelMgrBackend == previousID {
		c.modelMgrOpen = false
	}
	if !isCustomACP(kind) {
		setCustomCLIBinaryPath(kind, opt.BinaryPath)
	}
	_, overridden := c.statusOverrides[kind]
	probe := !c.mockResponder && !overridden && isBackendEnabled(c.backendsCfg, kind)
	c.mu.Unlock()
	if probe {
		go func() {
			st := ProbeBackendWithPath(kind, opt.BinaryPath)
			c.mu.Lock()
			cur := c.backendsCfg.Adapters[string(kind)]
			if !cur.Added || cur.BinaryPath != opt.BinaryPath || !slices.Equal(cur.ACPArgs, opt.ACPArgs) || cur.Access != opt.Access || !isBackendEnabled(c.backendsCfg, kind) {
				c.mu.Unlock()
				return
			}
			c.backendStatuses[kind] = st
			c.ensureValidSelectionLocked()
			_, _ = c.ensureValidAnnotationConfigLocked()
			c.mu.Unlock()
			c.refreshModelsAsync(kind)
			c.requestRedraw()
		}()
	}
	c.requestRedraw()
	return nil
}

// Do not use process-global CLI overrides for custom instances. Snapshot the
// executable and arguments from the same controller and configuration.
func (c *Controller) configuredModels(ctx context.Context, kind model.BackendKind, cfg model.AIProviderConfig) ([]ModelOption, error) {
	if !isACPAgent(kind) {
		return listModelsForBackend(ctx, kind, cfg)
	}
	c.mu.RLock()
	opt := c.backendsCfg.Adapters[string(kind)]
	enabled := opt.Added && isBackendEnabled(c.backendsCfg, kind)
	c.mu.RUnlock()
	if !enabled || !validAgentAccess(kind, opt.Access) {
		return nil, errors.New("ACP agent is not enabled")
	}
	return listACPModels(ctx, kind, opt)
}
