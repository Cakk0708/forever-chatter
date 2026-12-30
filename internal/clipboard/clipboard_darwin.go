//go:build darwin

package clipboard

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit -framework ApplicationServices

#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#include <stdlib.h>
#include <unistd.h>

static char* cvGetPasteboard(void) {
    @autoreleasepool {
        NSString *s = [[NSPasteboard generalPasteboard] stringForType:NSPasteboardTypeString];
        if (!s) return NULL;
        return strdup([s UTF8String]);
    }
}

static void cvSetPasteboard(const char *text) {
    @autoreleasepool {
        NSPasteboard *pb = [NSPasteboard generalPasteboard];
        [pb clearContents];
        if (text) {
            NSString *s = [NSString stringWithUTF8String:text];
            if (s) [pb setString:s forType:NSPasteboardTypeString];
        }
    }
}

// useCtrl: 0 = Cmd+V, 1 = Ctrl+V
static void cvPostPaste(int useCtrl) {
    CGKeyCode vKey = 9; // ANSI 'V'
    CGEventFlags flags = useCtrl ? kCGEventFlagMaskControl : kCGEventFlagMaskCommand;
    CGEventSourceRef src = CGEventSourceCreate(kCGEventSourceStateHIDSystemState);
    if (!src) return;
    CGEventRef down = CGEventCreateKeyboardEvent(src, vKey, true);
    CGEventRef up = CGEventCreateKeyboardEvent(src, vKey, false);
    if (down && up) {
        CGEventSetFlags(down, flags);
        CGEventSetFlags(up, flags);
        CGEventPost(kCGHIDEventTap, down);
        usleep(18000);
        CGEventPost(kCGHIDEventTap, up);
    }
    if (down) CFRelease(down);
    if (up) CFRelease(up);
    CFRelease(src);
}
*/
import "C"

import (
	"time"
	"unsafe"

	"github.com/Cakk0708/forever-chatter/internal/config"
)

type SystemPaster struct{}

func NewPaster() *SystemPaster { return &SystemPaster{} }

func getPB() (string, bool) {
	cstr := C.cvGetPasteboard()
	if cstr == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(cstr))
	return C.GoString(cstr), true
}

func setPB(text string) {
	cstr := C.CString(text)
	defer C.free(unsafe.Pointer(cstr))
	C.cvSetPasteboard(cstr)
}

func (p *SystemPaster) Paste(text string, mode config.PasteShortcut) error {
	prev, hadPrev := getPB()
	setPB(text)

	useCtrl := C.int(0)
	if mode == config.PasteCtrlV {
		useCtrl = 1
	}
	C.cvPostPaste(useCtrl)

	time.AfterFunc(160*time.Millisecond, func() {
		if cur, ok := getPB(); ok && cur == text {
			if hadPrev {
				setPB(prev)
			} else {
				C.cvSetPasteboard(nil)
			}
		}
	})
	return nil
}
