//go:build !windows && !darwin

package clipboard

import "github.com/Cakk0708/forever-chatter/internal/config"

type SystemPaster struct{}

func NewPaster() *SystemPaster { return &SystemPaster{} }

func (p *SystemPaster) Paste(_ string, _ config.PasteShortcut) error { return nil }
