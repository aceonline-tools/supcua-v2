package ui

import (
	"fmt"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"

	"github.com/yanmad27/supcua-v2/ui/webview"
)

func (s *SelfTest) trayStep(name string, ok bool, detail string) bool {
	return s.Res.Step("tray guard: "+name, ok, detail)
}

func (s *SelfTest) trayNID() win.NOTIFYICONDATA {
	nid := win.NOTIFYICONDATA{HWnd: s.Tray.owner}
	nid.CbSize = uint32(unsafe.Sizeof(nid) - unsafe.Sizeof(win.HICON(0)))
	return nid
}

func (s *SelfTest) trayPresent() bool {
	var present bool
	s.onUI(func() {
		nid := s.trayNID()
		nid.UFlags = win.NIF_TIP
		present = win.Shell_NotifyIcon(win.NIM_MODIFY, &nid)
	})
	return present
}

func (s *SelfTest) trayDelete() {
	s.onUI(func() {
		nid := s.trayNID()
		win.Shell_NotifyIcon(win.NIM_DELETE, &nid)
	})
}

func (s *SelfTest) trayWindowVisible() bool {
	var v bool
	s.onUI(func() { v = s.UI.Visible() })
	return v
}

func (s *SelfTest) trayBroadcast() {
	msg := webview.TaskbarCreatedMessage()
	s.onUI(func() {
		win.SendMessage(win.HWND(s.UI.HWND()), msg, 0, 0)
		win.SendMessage(s.Tray.owner, msg, 0, 0)
	})
}

func (s *SelfTest) traySuite() {
	if s.Tray == nil {
		return
	}
	s.trayStep("icon present at start", s.trayPresent(), "")

	var lastTip atomic.Value
	lastTip.Store("")
	var real func(uint32, *win.NOTIFYICONDATA) bool
	s.onUI(func() {
		real = s.Tray.notify
		s.Tray.notify = func(msg uint32, nid *win.NOTIFYICONDATA) bool {
			ok := real(msg, nid)
			if ok && nid.UFlags&win.NIF_ICON != 0 && nid.HIcon != 0 {
				lastTip.Store(syscall.UTF16ToString(nid.SzTip[:]))
			}
			return ok
		}
	})

	s.trayDelete()
	s.trayStep("deleted icon is gone", !s.trayPresent(), "")
	s.trayBroadcast()
	s.trayStep("TaskbarCreated brings the icon back", waitFor(5*time.Second, s.trayPresent), "")

	s.trayDelete()
	s.onUI(func() { s.UI.Hide() })
	back := waitFor(5*time.Second, s.trayPresent)
	hidden := !s.trayWindowVisible()
	s.trayStep("hiding to the tray restores a lost icon, window stays hidden", back && hidden, fmt.Sprintf("icon=%v hidden=%v", back, hidden))
	s.onUI(func() { s.UI.Show() })

	s.trayDelete()
	s.onUI(func() {
		s.Tray.notify = func(msg uint32, nid *win.NOTIFYICONDATA) bool {
			if msg == win.NIM_ADD || msg == win.NIM_MODIFY {
				return false
			}
			return real(msg, nid)
		}
		s.UI.Hide()
	})
	s.trayStep("window comes back when no icon can be made", waitFor(15*time.Second, s.trayWindowVisible), "")
	s.onUI(func() {
		s.Tray.notify = func(msg uint32, nid *win.NOTIFYICONDATA) bool {
			ok := real(msg, nid)
			if ok && nid.UFlags&win.NIF_ICON != 0 && nid.HIcon != 0 {
				lastTip.Store(syscall.UTF16ToString(nid.SzTip[:]))
			}
			return ok
		}
		s.Tray.Ensure()
	})
	var want string
	s.onUI(func() { want = s.Tray.tip })
	got, _ := lastTip.Load().(string)
	s.trayStep("icon is back with the current tooltip", waitFor(5*time.Second, s.trayPresent) && want != "" && got == want, fmt.Sprintf("want %q got %q", want, got))
}

func (s *SelfTest) trayNothingResurrectedAfterExit() {
	if s.Tray == nil {
		return
	}
	s.trayDelete()
	s.onUI(func() { s.Tray.Ensure() })
	s.trayBroadcast()
	time.Sleep(1500 * time.Millisecond)
	s.trayStep("nothing is resurrected after the icon was disposed", !s.trayPresent(), "")
}
