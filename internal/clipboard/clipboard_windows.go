//go:build windows

package clipboard

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"github.com/Cakk0708/forever-chatter/internal/config"
)

const (
	cfUnicodeText  = 13
	gmemMoveable   = 0x0002
	inputKeyboard  = 1
	keyeventfKeyUp = 0x0002
	vkControl      = 0x11
	vkV            = 0x56
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	openClipboard    = user32.NewProc("OpenClipboard")
	closeClipboard   = user32.NewProc("CloseClipboard")
	emptyClipboard   = user32.NewProc("EmptyClipboard")
	getClipboardData = user32.NewProc("GetClipboardData")
	setClipboardData = user32.NewProc("SetClipboardData")
	sendInput        = user32.NewProc("SendInput")
	globalAlloc      = kernel32.NewProc("GlobalAlloc")
	globalLock       = kernel32.NewProc("GlobalLock")
	globalUnlock     = kernel32.NewProc("GlobalUnlock")
	globalFree       = kernel32.NewProc("GlobalFree")
	lstrlenW         = kernel32.NewProc("lstrlenW")
	rtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")
)

type keybdInput struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

type inputEvent struct {
	Type uint32
	Ki   keybdInput
	Pad  [8]byte
}

type SystemPaster struct{}

func NewPaster() *SystemPaster { return &SystemPaster{} }

func readClipboardText() (string, bool) {
	r, _, _ := openClipboard.Call(0)
	if r == 0 {
		return "", false
	}
	defer closeClipboard.Call()

	h, _, _ := getClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", false
	}
	ptr, _, _ := globalLock.Call(h)
	if ptr == 0 {
		return "", false
	}
	defer globalUnlock.Call(h)

	nChars, _, _ := lstrlenW.Call(ptr)
	if nChars == 0 {
		return "", true
	}
	buf := make([]uint16, nChars)
	rtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), ptr, nChars*2)
	return syscall.UTF16ToString(buf), true
}

func writeClipboardText(text string) error {
	utf16, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	byteLen := uintptr(len(utf16) * 2)

	r, _, _ := openClipboard.Call(0)
	if r == 0 {
		return fmt.Errorf("OpenClipboard failed")
	}
	defer closeClipboard.Call()
	emptyClipboard.Call()

	hMem, _, _ := globalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc failed")
	}
	ptr, _, _ := globalLock.Call(hMem)
	if ptr == 0 {
		globalFree.Call(hMem)
		return fmt.Errorf("GlobalLock failed")
	}
	rtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&utf16[0])), byteLen)
	globalUnlock.Call(hMem)

	res, _, _ := setClipboardData.Call(cfUnicodeText, hMem)
	if res == 0 {
		globalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData failed")
	}
	return nil
}

func sendCtrlV() {
	events := [4]inputEvent{
		{Type: inputKeyboard, Ki: keybdInput{WVk: vkControl}},
		{Type: inputKeyboard, Ki: keybdInput{WVk: vkV}},
		{Type: inputKeyboard, Ki: keybdInput{WVk: vkV, DwFlags: keyeventfKeyUp}},
		{Type: inputKeyboard, Ki: keybdInput{WVk: vkControl, DwFlags: keyeventfKeyUp}},
	}
	sendInput.Call(uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
}

func (p *SystemPaster) Paste(text string, _ config.PasteShortcut) error {
	prev, hadPrev := readClipboardText()
	if err := writeClipboardText(text); err != nil {
		return err
	}
	sendCtrlV()

	time.AfterFunc(160*time.Millisecond, func() {
		if cur, ok := readClipboardText(); ok && cur == text {
			if hadPrev {
				_ = writeClipboardText(prev)
			}
		}
	})
	return nil
}
