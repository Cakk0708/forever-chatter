//go:build darwin

package gamepad

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework GameController

#import <Foundation/Foundation.h>
#import <GameController/GameController.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
    int count;
    int pttDown;
    int bDown;
    char names[256];
} CVGamepadSnapshot;

static void cvInitGameController(void) {
    if (@available(macOS 11.3, *)) {
        [GCController setShouldMonitorBackgroundEvents:YES];
    }
}

// btnMode: 0=R3, 1=L3, 2=Options/Back, 3=LT+R3
static CVGamepadSnapshot cvPollGamepads(int btnMode) {
    CVGamepadSnapshot snap;
    memset(&snap, 0, sizeof(snap));

    @autoreleasepool {
        NSArray<GCController *> *controllers = [GCController controllers];
        NSMutableArray<NSString *> *nameList = [NSMutableArray array];
        for (GCController *c in controllers) {
            GCExtendedGamepad *gp = c.extendedGamepad;
            if (!gp) continue;
            snap.count++;
            NSString *vname = c.vendorName ?: @"GamePad";
            [nameList addObject:vname];

            BOOL ptt = NO;
            if (btnMode == -1) {
                ptt = NO;
            } else if (btnMode == 1) {
                ptt = gp.leftThumbstickButton.isPressed;
            } else if (btnMode == 2) {
                ptt = gp.buttonOptions.isPressed;
            } else if (btnMode == 3) {
                ptt = gp.rightThumbstickButton.isPressed && (gp.leftTrigger.value > 0.45f);
            } else {
                ptt = gp.rightThumbstickButton.isPressed;
            }
            if (ptt) snap.pttDown = 1;
            if (gp.buttonB.isPressed) snap.bDown = 1;
        }
        if (nameList.count > 0) {
            NSString *joined = [nameList componentsJoinedByString:@", "];
            const char *utf8 = [joined UTF8String];
            if (utf8) {
                strncpy(snap.names, utf8, sizeof(snap.names) - 1);
            }
        }
    }
    return snap;
}
*/
import "C"

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/Cakk0708/forever-chatter/internal/config"
)

type darwinMonitor struct {
	mu  sync.RWMutex
	btn config.PTTButton
	cb  Callbacks
}

func NewMonitor(btn config.PTTButton, cb Callbacks) Monitor {
	C.cvInitGameController()
	return &darwinMonitor{btn: btn, cb: cb}
}

func (m *darwinMonitor) SetButton(btn config.PTTButton) {
	m.mu.Lock()
	m.btn = btn
	m.mu.Unlock()
}

func btnToMode(btn config.PTTButton) C.int {
	switch btn {
	case config.ButtonNone:
		return -1
	case config.ButtonL3:
		return 1
	case config.ButtonOptions:
		return 2
	case config.ButtonLTR3:
		return 3
	default:
		return 0
	}
}

func (m *darwinMonitor) Start(ctx context.Context) {
	ticker := time.NewTicker(12 * time.Millisecond)
	defer ticker.Stop()

	var wasHolding bool
	var wasBDown bool
	var lastCount = -1
	var lastNames string

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.mu.RLock()
			mode := btnToMode(m.btn)
			m.mu.RUnlock()

			snap := C.cvPollGamepads(mode)
			count := int(snap.count)
			namesStr := C.GoString(&snap.names[0])

			if count != lastCount || namesStr != lastNames {
				lastCount = count
				lastNames = namesStr
				if m.cb.OnStatusChange != nil {
					var names []string
					if namesStr != "" {
						names = strings.Split(namesStr, ", ")
					}
					m.cb.OnStatusChange(count > 0, names)
				}
			}

			holding := snap.pttDown != 0
			bDown := snap.bDown != 0

			if holding && !wasHolding {
				wasHolding = true
				if m.cb.OnPTTDown != nil {
					m.cb.OnPTTDown()
				}
			} else if !holding && wasHolding {
				wasHolding = false
				if m.cb.OnPTTUp != nil {
					m.cb.OnPTTUp()
				}
			}

			if bDown && !wasBDown && wasHolding {
				if m.cb.OnCancel != nil {
					m.cb.OnCancel()
				}
			}
			wasBDown = bDown
		}
	}
}
