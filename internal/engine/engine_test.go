package engine

import (
	"sync"
	"testing"
	"time"

	"github.com/Cakk0708/forever-chatter/internal/config"
)

type fakeRecorder struct {
	mu      sync.Mutex
	started bool
	aborted bool
	samples []float32
}

func (f *fakeRecorder) Start() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = true
	f.aborted = false
	return nil
}
func (f *fakeRecorder) Stop() []float32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = false
	return f.samples
}
func (f *fakeRecorder) Abort() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = false
	f.aborted = true
}
func (f *fakeRecorder) Close() {}

type fakeRecognizer struct {
	text string
}

func (f *fakeRecognizer) Transcribe(_ []float32, _ int) (string, error) { return f.text, nil }
func (f *fakeRecognizer) Close()                                        {}

type fakePaster struct {
	mu     sync.Mutex
	pasted []string
}

func (f *fakePaster) Paste(text string, _ config.PasteShortcut) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pasted = append(f.pasted, text)
	return nil
}

func TestSessionTranscribeCorrectAndPaste(t *testing.T) {
	cfg, err := config.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rec := &fakeRecorder{samples: []float32{0.1, 0.2, 0.3}}
	asr := &fakeRecognizer{text: "<|zh|>集合时拉喔"}
	paster := &fakePaster{}

	done := make(chan Status, 4)
	eng := New(cfg, rec, asr, paster, func(st Status) {
		if st.LastText != "" {
			done <- st
		}
	})

	eng.Start()
	time.Sleep(210 * time.Millisecond)
	eng.StopAndPaste()

	select {
	case st := <-done:
		if st.LastText != "集合石拉我" {
			t.Fatalf("LastText = %q, want %q", st.LastText, "集合石拉我")
		}
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for transcription")
	}

	paster.mu.Lock()
	defer paster.mu.Unlock()
	if len(paster.pasted) != 1 || paster.pasted[0] != "集合石拉我" {
		t.Fatalf("pasted = %v, want [集合石拉我]", paster.pasted)
	}
}

func TestSessionCancelPreventsPaste(t *testing.T) {
	cfg, err := config.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rec := &fakeRecorder{samples: []float32{0.1, 0.2}}
	asr := &fakeRecognizer{text: "不应上屏"}
	paster := &fakePaster{}

	eng := New(cfg, rec, asr, paster, nil)
	eng.Start()
	time.Sleep(210 * time.Millisecond)
	eng.Cancel()
	eng.StopAndPaste()
	time.Sleep(220 * time.Millisecond)

	paster.mu.Lock()
	defer paster.mu.Unlock()
	if len(paster.pasted) != 0 {
		t.Fatalf("expected no paste after cancel, got %v", paster.pasted)
	}
}
