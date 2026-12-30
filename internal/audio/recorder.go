package audio

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync"

	"github.com/gen2brain/malgo"
)

const (
	SampleRate = 16000
	Channels   = 1
)

// Recorder captures 16kHz mono float32 PCM from the default OS microphone.
type Recorder interface {
	Start() error
	Stop() []float32
	Abort()
	Close()
}

type MalgoRecorder struct {
	mu      sync.Mutex
	ctx     *malgo.AllocatedContext
	device  *malgo.Device
	samples []float32
	active  bool
}

func NewRecorder() (*MalgoRecorder, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("init audio context: %w", err)
	}
	return &MalgoRecorder{ctx: ctx}, nil
}

func (r *MalgoRecorder) Start() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.device != nil {
		r.device.Uninit()
		r.device = nil
	}
	r.samples = make([]float32, 0, SampleRate*8)

	devCfg := malgo.DefaultDeviceConfig(malgo.Capture)
	devCfg.Capture.Format = malgo.FormatF32
	devCfg.Capture.Channels = Channels
	devCfg.SampleRate = SampleRate
	devCfg.Alsa.NoMMap = 1

	callbacks := malgo.DeviceCallbacks{
		Data: func(_ []byte, input []byte, frameCount uint32) {
			if frameCount == 0 || len(input) < int(frameCount)*4 {
				return
			}
			r.mu.Lock()
			if r.active {
				for i := 0; i < int(frameCount); i++ {
					bits := binary.LittleEndian.Uint32(input[i*4 : i*4+4])
					r.samples = append(r.samples, math.Float32frombits(bits))
				}
			}
			r.mu.Unlock()
		},
	}

	dev, err := malgo.InitDevice(r.ctx.Context, devCfg, callbacks)
	if err != nil {
		return fmt.Errorf("init capture device: %w", err)
	}
	if err := dev.Start(); err != nil {
		dev.Uninit()
		return fmt.Errorf("start capture device: %w", err)
	}
	r.device = dev
	r.active = true
	return nil
}

func (r *MalgoRecorder) Stop() []float32 {
	r.mu.Lock()
	r.active = false
	dev := r.device
	r.device = nil
	out := make([]float32, len(r.samples))
	copy(out, r.samples)
	r.samples = nil
	r.mu.Unlock()

	if dev != nil {
		_ = dev.Stop()
		dev.Uninit()
	}
	return out
}

func (r *MalgoRecorder) Abort() {
	_ = r.Stop()
}

func (r *MalgoRecorder) Close() {
	r.Abort()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ctx != nil {
		_ = r.ctx.Uninit()
		r.ctx.Free()
		r.ctx = nil
	}
}
