package engine

import (
	"log"
	"sync"
	"time"

	"github.com/Cakk0708/forever-chatter/internal/config"
)

const (
	SampleRate      = 16000
	minHoldDuration = 180 * time.Millisecond
	tailCaptureWait = 160 * time.Millisecond
)

type Recorder interface {
	Start() error
	Stop() []float32
	Abort()
	Close()
}

type Recognizer interface {
	Transcribe(samples []float32, sampleRate int) (string, error)
	Close()
}

type Paster interface {
	Paste(text string, mode config.PasteShortcut) error
}

type Status struct {
	Recording bool
	LastText  string
	LastError string
}

type SessionEngine struct {
	mu          sync.Mutex
	cfg         *config.Manager
	recorder    Recorder
	recognizer  Recognizer
	paster      Paster
	onStatus    func(Status)
	sessionID   uint64
	startedAt   time.Time
	recording   bool
	lastText    string
	lastError   string
}

func New(cfg *config.Manager, recorder Recorder, recognizer Recognizer, paster Paster, onStatus func(Status)) *SessionEngine {
	return &SessionEngine{
		cfg:        cfg,
		recorder:   recorder,
		recognizer: recognizer,
		paster:     paster,
		onStatus:   onStatus,
	}
}

func (e *SessionEngine) SetRecognizer(rec Recognizer) {
	e.mu.Lock()
	old := e.recognizer
	e.recognizer = rec
	e.mu.Unlock()
	if old != nil {
		old.Close()
	}
}

func (e *SessionEngine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	return Status{
		Recording: e.recording,
		LastText:  e.lastText,
		LastError: e.lastError,
	}
}

func (e *SessionEngine) notifyLocked() {
	if e.onStatus == nil {
		return
	}
	st := Status{
		Recording: e.recording,
		LastText:  e.lastText,
		LastError: e.lastError,
	}
	go e.onStatus(st)
}

func (e *SessionEngine) Start() {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.recognizer == nil {
		e.lastError = "离线语音模型尚未就绪，请先在托盘菜单下载模型"
		e.notifyLocked()
		return
	}
	if e.recorder == nil {
		e.lastError = "麦克风录音设备不可用"
		e.notifyLocked()
		return
	}

	// Abort any stale session so words NEVER leak across sessions.
	if e.recording {
		e.recorder.Abort()
		e.recording = false
	}

	e.cfg.LoadHotwords()
	if err := e.recorder.Start(); err != nil {
		e.lastError = "麦克风启动失败: " + err.Error()
		log.Printf("[ChatterVoice] %s", e.lastError)
		e.notifyLocked()
		return
	}

	e.sessionID++
	e.startedAt = time.Now()
	e.recording = true
	e.lastError = ""
	e.notifyLocked()
}

func (e *SessionEngine) Cancel() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.recording {
		return
	}
	e.sessionID++
	e.recording = false
	if e.recorder != nil {
		e.recorder.Abort()
	}
	e.notifyLocked()
}

func (e *SessionEngine) StopAndPaste() {
	e.mu.Lock()
	if !e.recording {
		e.mu.Unlock()
		return
	}
	sid := e.sessionID
	held := time.Since(e.startedAt)
	if held < minHoldDuration {
		e.sessionID++
		e.recording = false
		if e.recorder != nil {
			e.recorder.Abort()
		}
		e.notifyLocked()
		e.mu.Unlock()
		return
	}
	e.mu.Unlock()

	// Brief tail capture so the final syllable isn't clipped on button release.
	time.AfterFunc(tailCaptureWait, func() {
		e.finalizeSession(sid)
	})
}

func (e *SessionEngine) finalizeSession(sid uint64) {
	e.mu.Lock()
	if !e.recording || e.sessionID != sid {
		e.mu.Unlock()
		return
	}
	e.recording = false
	rec := e.recognizer
	recorder := e.recorder
	paster := e.paster
	pasteMode := e.cfg.GetAppConfig().PasteShortcut
	e.notifyLocked()
	e.mu.Unlock()

	if recorder == nil || rec == nil {
		return
	}
	samples := recorder.Stop()
	if len(samples) == 0 {
		return
	}

	raw, err := rec.Transcribe(samples, SampleRate)
	if err != nil {
		e.mu.Lock()
		e.lastError = "语音识别失败: " + err.Error()
		e.notifyLocked()
		e.mu.Unlock()
		log.Printf("[ChatterVoice] transcribe error: %v", err)
		return
	}

	corrected := e.cfg.ApplyCorrections(raw)
	if corrected == "" {
		return
	}

	if paster != nil {
		if err := paster.Paste(corrected, pasteMode); err != nil {
			log.Printf("[ChatterVoice] paste error: %v", err)
		}
	}

	e.mu.Lock()
	e.lastText = corrected
	e.lastError = ""
	e.notifyLocked()
	e.mu.Unlock()
}
