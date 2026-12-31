//go:build windows

package ui

import (
	"github.com/yanmad27/supcua-v2/locale"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"github.com/yanmad27/supcua-v2/app"
)

// TrayHost is the visible main window as the tray sees it (the WebView2 host). UI thread only.
type TrayHost interface {
	Show()
	Hide()
	Visible() bool
}

// TrayOverlay is the overlay as the tray sees it.
type TrayOverlay interface {
	ToggleVisibility()
	ToggleDraggable()
	IsDraggable() bool
}

// TrayIcon wraps the walk system tray icon with the context menu. The NotifyIcon needs a
// walk window as owner: the hidden pump window of the WebView2 host.
type TrayIcon struct {
	notifyIcon    *walk.NotifyIcon
	appController *app.Controller
	host          TrayHost
	overlay       TrayOverlay
	onExit        func()

	actions    map[string]trayTextAction
	dragAction *walk.Action
	autoAction *walk.Action
	once       sync.Once
	disposed   bool

	owner  win.HWND
	tip    string
	iconID int
	notify func(msg uint32, nid *win.NOTIFYICONDATA) bool
	guard  *trayGuard
}

// NewTrayIcon creates and configures the system tray icon. onExit must run the ordered
// application shutdown (it replaces closing the old walk main window).
func NewTrayIcon(owner walk.Form, host TrayHost, appController *app.Controller, overlay TrayOverlay, onExit func()) (*TrayIcon, error) {
	notifyIcon, err := walk.NewNotifyIcon(owner)
	if err != nil {
		return nil, err
	}

	trayIcon := &TrayIcon{
		notifyIcon:    notifyIcon,
		actions:       map[string]trayTextAction{},
		appController: appController,
		host:          host,
		overlay:       overlay,
		onExit:        onExit,
		owner:         owner.Handle(),
		notify:        win.Shell_NotifyIcon,
	}

	// Load icon from embedded resource (compiled in via rsrc); try common IDs
	for _, id := range []int{1, 2, 3, 7} {
		if ico, err := walk.NewIconFromResourceId(id); err == nil {
			notifyIcon.SetIcon(ico)
			trayIcon.iconID = id
			break
		}
	}

	trayIcon.tip = locale.T("tray.tooltipInactive")
	notifyIcon.SetToolTip(trayIcon.tip)
	notifyIcon.SetVisible(true)

	trayIcon.buildContextMenu()

	notifyIcon.MouseDown().Attach(func(mouseX, mouseY int, mouseButton walk.MouseButton) {
		if mouseButton == walk.LeftButton {
			if host.Visible() {
				host.Hide()
			} else {
				host.Show()
			}
		}
	})

	return trayIcon, nil
}

func (trayIcon *TrayIcon) buildContextMenu() {
	contextMenu := trayIcon.notifyIcon.ContextMenu()

	toggleStatusAction := walk.NewAction()
	trayIcon.actions["tray.toggleActive"] = toggleStatusAction
	toggleStatusAction.SetText(locale.T("tray.toggleActive"))
	toggleStatusAction.Triggered().Attach(func() {
		trayIcon.appController.ToggleGlobalStatus()
		trayIcon.UpdateTooltip()
	})
	contextMenu.Actions().Add(toggleStatusAction)

	showWindowAction := walk.NewAction()
	trayIcon.actions["tray.showWindow"] = showWindowAction
	showWindowAction.SetText(locale.T("tray.showWindow"))
	showWindowAction.Triggered().Attach(func() { trayIcon.host.Show() })
	contextMenu.Actions().Add(showWindowAction)

	toggleOverlayAction := walk.NewAction()
	trayIcon.actions["tray.toggleOverlay"] = toggleOverlayAction
	toggleOverlayAction.SetText(locale.T("tray.toggleOverlay"))
	toggleOverlayAction.Triggered().Attach(func() { trayIcon.overlay.ToggleVisibility() })
	contextMenu.Actions().Add(toggleOverlayAction)

	trayIcon.dragAction = walk.NewAction()
	trayIcon.dragAction.SetText(locale.T("tray.dragOff"))
	trayIcon.dragAction.Triggered().Attach(func() {
		trayIcon.overlay.ToggleDraggable()
		trayIcon.SyncOverlayLabel()
	})
	contextMenu.Actions().Add(trayIcon.dragAction)

	contextMenu.Actions().Add(walk.NewSeparatorAction())

	exitAction := walk.NewAction()
	trayIcon.actions["tray.exit"] = exitAction
	exitAction.SetText(locale.T("tray.exit"))
	exitAction.Triggered().Attach(func() { trayIcon.onExit() })
	contextMenu.Actions().Add(exitAction)
}

// SyncOverlayLabel refreshes "Overlay: Drag ON/OFF" from the overlay state.
func (trayIcon *TrayIcon) SyncOverlayLabel() {
	if trayIcon.disposed {
		return
	}
	if trayIcon.overlay.IsDraggable() {
		trayIcon.dragAction.SetText(locale.T("tray.dragOn"))
	} else {
		trayIcon.dragAction.SetText(locale.T("tray.dragOff"))
	}
}

// AddAutoActiveToggle inserts a checkable "Auto Active" item right after "Toggle Active".
func (trayIcon *TrayIcon) AddAutoActiveToggle(initiallyEnabled bool, onChange func(enabled bool) error) {
	autoActiveAction := walk.NewAction()
	trayIcon.actions["tray.autoActive"] = autoActiveAction
	autoActiveAction.SetText(locale.T("tray.autoActive"))
	autoActiveAction.SetCheckable(true)
	autoActiveAction.SetChecked(initiallyEnabled)
	autoActiveAction.Triggered().Attach(func() {
		enabled := autoActiveAction.Checked()
		if err := onChange(enabled); err != nil {
			autoActiveAction.SetChecked(!enabled) // save failed: the page also reports it; no walk dialog
		}
	})
	trayIcon.autoAction = autoActiveAction
	trayIcon.notifyIcon.ContextMenu().Actions().Insert(1, autoActiveAction)
}

// SetAutoActiveChecked mirrors the setting when it is changed from the Settings page.
func (trayIcon *TrayIcon) SetAutoActiveChecked(enabled bool) {
	if trayIcon.autoAction != nil && !trayIcon.disposed {
		trayIcon.autoAction.SetChecked(enabled)
	}
}

// AddAutoActiveProcessItem inserts "Auto Active Process..." after "Auto Active"; the process
// name is edited on the Settings page, so the item shows the window and navigates there.
func (trayIcon *TrayIcon) AddAutoActiveProcessItem(openSettings func()) {
	processAction := walk.NewAction()
	trayIcon.actions["tray.autoActiveProcess"] = processAction
	processAction.SetText(locale.T("tray.autoActiveProcess"))
	processAction.Triggered().Attach(func() {
		trayIcon.host.Show()
		openSettings()
	})
	trayIcon.notifyIcon.ContextMenu().Actions().Insert(2, processAction)
}

// UpdateTooltip refreshes the tooltip text based on current status.
func (trayIcon *TrayIcon) UpdateTooltip() {
	if trayIcon.disposed {
		return
	}
	trayIcon.tip = trayTooltip(trayIcon.appController.IsGlobalActive(), trayIcon.appController.GetRunningScriptID())
	trayIcon.notifyIcon.SetToolTip(trayIcon.tip)
}

// Dispose removes the tray icon (idempotent).
func (trayIcon *TrayIcon) Dispose() {
	trayIcon.once.Do(func() {
		trayIcon.disposed = true
		trayIcon.notifyIcon.Dispose()
	})
}

// Disposed reports whether the icon was removed.
func (trayIcon *TrayIcon) Disposed() bool { return trayIcon.disposed }

// ApplyLanguage only changes retained action text. UI thread only. Check state and callbacks stay intact.
func (trayIcon *TrayIcon) ApplyLanguage() {
	if trayIcon.disposed {
		return
	}
	applyTrayLanguage(trayIcon.actions)
	trayIcon.SyncOverlayLabel()
	trayIcon.UpdateTooltip()
}

// Ensure restores the icon, tooltip and visibility when the shell lost them. UI thread only.
func (trayIcon *TrayIcon) Ensure() {
	if trayIcon != nil && trayIcon.guard != nil {
		trayIcon.guard.Ensure()
	}
}

// EnableGuard turns on Ensure. post runs on the UI thread, exiting reports that shutdown began,
// show brings the main window back when no icon can be made.
func (trayIcon *TrayIcon) EnableGuard(post func(func()), exiting func() bool, show func()) {
	trayIcon.guard = &trayGuard{
		repair:  trayIcon.repair,
		show:    show,
		exiting: func() bool { return trayIcon.disposed || exiting() },
		post:    post,
		after:   func(d time.Duration, f func()) { time.AfterFunc(d, f) },
		delays:  trayRetryDelays,
	}
}

// repair makes the shell icon exist, visible, with our icon and the current tooltip, whatever
// walk's own bookkeeping says: a modify when it exists, an add otherwise.
func (trayIcon *TrayIcon) repair() bool {
	nid := win.NOTIFYICONDATA{
		HWnd:             trayIcon.owner,
		UFlags:           win.NIF_MESSAGE | win.NIF_ICON | win.NIF_TIP | win.NIF_STATE,
		UCallbackMessage: win.WM_APP,
		HIcon:            trayIcon.hicon(),
		DwStateMask:      win.NIS_HIDDEN,
	}
	nid.CbSize = uint32(unsafe.Sizeof(nid) - unsafe.Sizeof(win.HICON(0)))
	copy(nid.SzTip[:], syscall.StringToUTF16(trayIcon.tip))
	if trayIcon.notify(win.NIM_MODIFY, &nid) {
		return true
	}
	add := nid
	add.UVersion = win.NOTIFYICON_VERSION
	if !trayIcon.notify(win.NIM_ADD, &add) || !trayIcon.notify(win.NIM_SETVERSION, &add) {
		return false
	}
	return trayIcon.notify(win.NIM_MODIFY, &nid)
}

func (trayIcon *TrayIcon) hicon() win.HICON {
	if trayIcon.iconID == 0 {
		return 0
	}
	h := win.LoadImage(win.GetModuleHandle(nil), win.MAKEINTRESOURCE(uintptr(trayIcon.iconID)), win.IMAGE_ICON,
		win.GetSystemMetrics(win.SM_CXSMICON), win.GetSystemMetrics(win.SM_CYSMICON), win.LR_SHARED)
	return win.HICON(h)
}
