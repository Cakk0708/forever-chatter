//go:build !windows && !darwin

package gamepad

import (
	"context"

	"github.com/Cakk0708/forever-chatter/internal/config"
)

type stubMonitor struct{}

func NewMonitor(_ config.PTTButton, cb Callbacks) Monitor {
	if cb.OnStatusChange != nil {
		cb.OnStatusChange(false, nil)
	}
	return &stubMonitor{}
}

func (m *stubMonitor) SetButton(_ config.PTTButton) {}
func (m *stubMonitor) Start(ctx context.Context)    { <-ctx.Done() }
