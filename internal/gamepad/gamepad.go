package gamepad

import (
	"context"

	"github.com/Cakk0708/forever-chatter/internal/config"
)

type Callbacks struct {
	OnPTTDown      func()
	OnPTTUp        func()
	OnCancel       func()
	OnStatusChange func(connected bool, names []string)
}

type Monitor interface {
	SetButton(btn config.PTTButton)
	Start(ctx context.Context)
}
