//go:build windows

package gamepad

import (
	"context"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Cakk0708/forever-chatter/internal/config"
)

const (
	xinputGamePadBack       = 0x0020
	xinputGamePadLeftThumb  = 0x0040
	xinputGamePadRightThumb = 0x0080
	xinputGamePadB          = 0x2000
	xinputTriggerThreshold  = 115
)

type xinputGamepad struct {
	Buttons      uint16
	LeftTrigger  uint8
	RightTrigger uint8
	ThumbLX      int16
	ThumbLY      int16
	ThumbRX      int16
	ThumbRY      int16
}

type xinputState struct {
	PacketNumber uint32
	Gamepad      xinputGamepad
}

type windowsMonitor struct {
	mu      sync.RWMutex
	btn     config.PTTButton
	cb      Callbacks
	getProc *syscall.LazyProc
}

func NewMonitor(btn config.PTTButton, cb Callbacks) Monitor {
	var proc *syscall.LazyProc
	for _, dllName := range []string{"xinput1_4.dll", "xinput9_1_0.dll", "xinput1_3.dll"} {
		dll := syscall.NewLazyDLL(dllName)
		if err := dll.Load(); err == nil {
			proc = dll.NewProc("XInputGetState")
			break
		}
	}
	return &windowsMonitor{
		btn:     btn,
		cb:      cb,
		getProc: proc,
	}
}

func (m *windowsMonitor) SetButton(btn config.PTTButton) {
	m.mu.Lock()
	m.btn = btn
	m.mu.Unlock()
}

func (m *windowsMonitor) isPTTPressed(gp xinputGamepad, btn config.PTTButton) bool {
	switch btn {
	case config.ButtonNone:
		return false
	case config.ButtonL3:
		return (gp.Buttons & xinputGamePadLeftThumb) != 0
	case config.ButtonOptions:
		return (gp.Buttons & xinputGamePadBack) != 0
	case config.ButtonLTR3:
		return (gp.Buttons&xinputGamePadRightThumb) != 0 && gp.LeftTrigger >= xinputTriggerThreshold
	default:
		return (gp.Buttons & xinputGamePadRightThumb) != 0
	}
}

func (m *windowsMonitor) Start(ctx context.Context) {
	if m.getProc == nil {
		if m.cb.OnStatusChange != nil {
			m.cb.OnStatusChange(false, nil)
		}
		return
	}

	ticker := time.NewTicker(12 * time.Millisecond)
	defer ticker.Stop()

	var wasHolding bool
	var wasBDown bool
	var lastConnCount = -1

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.mu.RLock()
			targetBtn := m.btn
			m.mu.RUnlock()

			anyHolding := false
			anyBDown := false
			var names []string

			for idx := uintptr(0); idx < 4; idx++ {
				var st xinputState
				r1, _, _ := m.getProc.Call(idx, uintptr(unsafe.Pointer(&st)))
				if r1 == 0 {
					names = append(names, fmt.Sprintf("XInput 手柄 #%d", idx+1))
					if m.isPTTPressed(st.Gamepad, targetBtn) {
						anyHolding = true
					}
					if (st.Gamepad.Buttons & xinputGamePadB) != 0 {
						anyBDown = true
					}
				}
			}

			if len(names) != lastConnCount {
				lastConnCount = len(names)
				if m.cb.OnStatusChange != nil {
					m.cb.OnStatusChange(len(names) > 0, names)
				}
			}

			if anyHolding && !wasHolding {
				wasHolding = true
				if m.cb.OnPTTDown != nil {
					m.cb.OnPTTDown()
				}
			} else if !anyHolding && wasHolding {
				wasHolding = false
				if m.cb.OnPTTUp != nil {
					m.cb.OnPTTUp()
				}
			}

			if anyBDown && !wasBDown && wasHolding {
				if m.cb.OnCancel != nil {
					m.cb.OnCancel()
				}
			}
			wasBDown = anyBDown
		}
	}
}
