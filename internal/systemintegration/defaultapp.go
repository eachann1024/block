package systemintegration

// DefaultMarkdownAppOutcome describes how ApplyDefaultMarkdownApp handled the
// request on the current operating system.
type DefaultMarkdownAppOutcome int

const (
	// DefaultMarkdownAppApplied means Block directly registered itself as the
	// default Markdown handler (macOS LaunchServices / Linux xdg-mime /
	// Windows 10 Open With picker confirmed).
	DefaultMarkdownAppApplied DefaultMarkdownAppOutcome = iota
	// DefaultMarkdownAppOpenedWin11Settings means Windows 11 Default Apps
	// settings was opened directly on Block's registered app page.
	DefaultMarkdownAppOpenedWin11Settings
	// DefaultMarkdownAppOpenedSystemSettings means the generic OS Default Apps
	// settings page was opened for the user to choose Block for .md files.
	DefaultMarkdownAppOpenedSystemSettings
	// DefaultMarkdownAppCancelled means the user dismissed the system picker
	// without making a change.
	DefaultMarkdownAppCancelled
)
