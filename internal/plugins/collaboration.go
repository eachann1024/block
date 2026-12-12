package plugins

import (
	"embed"
	"encoding/json"
)

// The editor and transport stay native. Only the optional, store-installed
// package can activate them. Registering a catalog entry never installs it.
//
//go:embed collaboration
var collaborationFiles embed.FS

var collaborationEntry StoreAppEntry

func init() {
	raw, err := collaborationFiles.ReadFile("collaboration/manifest.json")
	if err != nil || json.Unmarshal(raw, &collaborationEntry) != nil || collaborationEntry.ID == "" {
		panic("invalid collaboration package")
	}
	collaborationEntry.DownloadURL = "builtin://" + collaborationEntry.ID
	collaborationEntry.Verified = true
	RegisterBuiltinCatalogApp(collaborationEntry, collaborationFiles, "collaboration")
}

func CollaborationEntry() StoreAppEntry { return collaborationEntry }

func (s *Supervisor) CollaborationEnabled() bool {
	if s == nil {
		return false
	}
	app, ok := s.GetInstalled(collaborationEntry.ID)
	return ok && app.Enabled && app.nativeCollaboration && !app.Dev
}

func isNativeCollaboration(id, dir string) bool {
	return id == collaborationEntry.ID && sourceMatchesInstalled(dir, "builtin:"+id, nil)
}
