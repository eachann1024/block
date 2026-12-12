package app

import "block/internal/theme"

// ShellLayout constants mirror thinkly-fast/src/ui/shell_layout.rs 1:1.
const (
	NoteFloor            float32 = 480
	ThreeColumnNoteFloor float32 = 560
	SettingsFloor        float32 = theme.SettingsContentFloor
	WindowMinW           float32 = 760
	WindowMinH           float32 = 560

	SidebarMinW     float32 = theme.SidebarMinWidth
	SidebarDefaultW float32 = theme.SidebarDefaultWidth
	SidebarMaxW     float32 = theme.SidebarMaxWidth

	ChatMinW     float32 = 320
	ChatDefaultW float32 = 380
	ChatMaxW     float32 = 720

	TitlebarHeight float32 = theme.TitleBarHeight
	OutlineShowMin float32 = 960
)

// ShellInput describes the current window geometry and user-requested panel state.
type ShellInput struct {
	WindowWidth     float32
	GlassShell      bool
	InSettings      bool
	SidebarVisible  bool
	SidebarPinned   bool // explicitly toggled open while narrow
	SidebarDesiredW float32
	ChatVisible     bool
	ChatFullscreen  bool
	ChatDesiredW    float32
}

// ShellLayout describes the resolved responsive split layout.
type ShellLayout struct {
	ContentFloor   float32
	SidebarDocked  bool
	SidebarDrawer  bool
	SidebarYielded bool
	SidebarWidth   float32
	ChatDocked     bool
	ChatOverlay    bool
	ChatFullscreen bool
	ChatWidth      float32
	MainWidth      float32
	ShowOutline    bool
}

// ClampSidebarWidth clamps a user-dragged sidebar width to [SidebarMinW, SidebarMaxW].
func ClampSidebarWidth(w float32) float32 {
	if w <= 0 {
		return SidebarDefaultW
	}
	if w < SidebarMinW {
		return SidebarMinW
	}
	if w > SidebarMaxW {
		return SidebarMaxW
	}
	return w
}

// SidebarLimit returns the widest sidebar a drag may commit without making the sidebar yield.
func SidebarLimit(in ShellInput) float32 {
	floor := NoteFloor
	gap := float32(0)
	if in.GlassShell {
		gap = theme.GlassShellPad
	}
	switch {
	case in.InSettings:
		_, maxW := theme.SettingsSidebarRange(in.WindowWidth)
		maxW = min(maxW, in.WindowWidth-SettingsFloor-3*gap)
		return max(min(maxW/theme.SettingsSidebarScale(in.WindowWidth), SidebarMaxW), SidebarMinW)
	case in.ChatVisible && !in.ChatFullscreen:
		floor = ThreeColumnNoteFloor + ChatMinW + gap
		if !in.GlassShell {
			floor += theme.SolidShellInset
		}
	}
	return max(min(in.WindowWidth-floor-3*gap, SidebarMaxW), SidebarMinW)
}

// ClampChatWidth clamps a user-dragged AI panel width to [320, 720].
func ClampChatWidth(w float32) float32 {
	if w <= 0 {
		return ChatDefaultW
	}
	if w < ChatMinW {
		return ChatMinW
	}
	if w > ChatMaxW {
		return ChatMaxW
	}
	return w
}

// ChatLimit returns the widest chat width a drag may commit without pushing the note under its floor.
func ChatLimit(windowW, sidebarW float32, sidebarCollapsed bool, chatMin, chatMax float32) float32 {
	threeColFloor := max(NoteFloor, ThreeColumnNoteFloor)
	docks := !sidebarCollapsed && sidebarW+threeColFloor+chatMin <= windowW+0.5
	var room float32
	if docks {
		room = windowW - sidebarW - threeColFloor
	} else {
		room = windowW - NoteFloor
	}
	if room < chatMin {
		return chatMin
	}
	if room > chatMax {
		return chatMax
	}
	return room
}

// ResolveShellLayout resolves sidebar docking/yielding and AI panel docking
// using the exact priority rules from thinkly-fast/src/ui/shell_layout.rs:
//  1. When space runs short with AI Chat open, the left file tree steps aside first
//     (requiring ThreeColumnNoteFloor = 560 beside sidebar + chatMin = 320).
//  2. The right AI chat panel stays docked rather than floating over the page,
//     shrinking down toward ChatMinW (320) only after the file tree has yielded.
//  3. The yielded file tree remains reachable as a floating drawer when SidebarPinned.
//  4. Settings blocks AI panel and enforces SettingsFloor, with a nav column that scales with the window.
//
// Open tabs never affect the sidebar: crowded tabs shrink, then scroll.
func ResolveShellLayout(in ShellInput) ShellLayout {
	winW := in.WindowWidth
	if winW <= 0 {
		winW = WindowMinW
	}
	bodyW, gap := winW, float32(0)
	if in.GlassShell {
		gap = theme.GlassShellPad
		bodyW = max(winW-2*gap, 0)
	}
	floor := NoteFloor
	if in.InSettings {
		floor = SettingsFloor
	}
	sbW := ClampSidebarWidth(in.SidebarDesiredW)
	if in.InSettings {
		sbW = theme.SettingsSidebarWidth(sbW, winW)
	}
	desiredChat := ClampChatWidth(in.ChatDesiredW)

	out := ShellLayout{
		ContentFloor: floor,
		SidebarWidth: sbW,
		ChatWidth:    desiredChat,
	}

	chatVis := in.ChatVisible && !in.InSettings
	if chatVis && in.ChatFullscreen {
		out.ChatFullscreen = true
		out.ChatDocked = true
		out.ChatWidth = bodyW
		return out
	}
	sidebarSlot := sbW + gap
	if !chatVis {
		if in.SidebarVisible {
			if sidebarSlot+floor <= bodyW+0.5 {
				out.SidebarDocked = true
			} else {
				out.SidebarYielded = true
				out.SidebarDrawer = in.SidebarPinned
			}
		}
		availAfterSidebar := bodyW
		if out.SidebarDocked {
			availAfterSidebar -= sidebarSlot
		}
		out.MainWidth = max(availAfterSidebar, 0)
		out.ShowOutline = !in.InSettings && winW >= OutlineShowMin && out.MainWidth >= 620
		return out
	}

	threeColFloor := max(floor, ThreeColumnNoteFloor)
	// The solid shell shares one paper card with the dock. Reserve the
	// exposed card edges before deciding whether the sidebar fits.
	rightInset, leftInset := float32(0), float32(0)
	if !in.GlassShell {
		rightInset, leftInset = theme.SolidShellInset, theme.SolidShellInset
	}
	canDockSidebar := in.SidebarVisible && sidebarSlot+threeColFloor+ChatMinW+gap+rightInset <= bodyW+0.5
	if canDockSidebar {
		out.SidebarDocked = true
	} else if in.SidebarVisible {
		out.SidebarYielded = true
		out.SidebarDrawer = in.SidebarPinned
	}

	dockedSidebar := float32(0)
	pageFloor := floor
	if out.SidebarDocked {
		dockedSidebar = sidebarSlot
		pageFloor = threeColFloor
		leftInset = 0
	}

	free := bodyW - dockedSidebar - pageFloor - gap - leftInset - rightInset
	cw := free
	if cw < ChatMinW {
		cw = ChatMinW
	}
	if cw > desiredChat {
		cw = desiredChat
	}
	cw = min(cw, max(bodyW-gap, 0))
	out.ChatDocked = true
	out.ChatOverlay = false
	out.ChatWidth = cw

	mainW := bodyW - dockedSidebar - out.ChatWidth - gap
	if mainW < 0 {
		mainW = 0
	}
	out.MainWidth = mainW
	out.ShowOutline = !in.InSettings && winW >= OutlineShowMin && mainW >= 620
	return out
}
