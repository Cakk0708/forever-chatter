package asr

import (
	"fmt"
	"sync"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/sherpa_onnx"

	"github.com/Cakk0708/forever-chatter/internal/model"
)

// Recognizer decodes 16kHz mono float32 PCM samples into text.
type Recognizer interface {
	Transcribe(samples []float32, sampleRate int) (string, error)
	Close()
}

type SherpaRecognizer struct {
	mu  sync.Mutex
	rec *sherpa.OfflineRecognizer
}

func NewSenseVoice(paths model.Paths, language string, numThreads int) (*SherpaRecognizer, error) {
	if !paths.IsReady() {
		return nil, fmt.Errorf("SenseVoice model not found at %s", paths.Dir)
	}
	if language == "" {
		language = "zh"
	}
	if numThreads <= 0 {
		numThreads = 2
	}

	cfg := sherpa.OfflineRecognizerConfig{
		FeatConfig: sherpa.FeatureConfig{
			SampleRate: 16000,
			FeatureDim: 80,
		},
		ModelConfig: sherpa.OfflineModelConfig{
			SenseVoice: sherpa.OfflineSenseVoiceModelConfig{
				Model:                       paths.Model,
				Language:                    language,
				UseInverseTextNormalization: 1,
			},
			Tokens:     paths.Tokens,
			NumThreads: numThreads,
			Provider:   "cpu",
		},
		DecodingMethod: "greedy_search",
	}

	rec := sherpa.NewOfflineRecognizer(&cfg)
	if rec == nil {
		return nil, fmt.Errorf("failed to initialize sherpa-onnx SenseVoice recognizer")
	}
	return &SherpaRecognizer{rec: rec}, nil
}

func (s *SherpaRecognizer) Transcribe(samples []float32, sampleRate int) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rec == nil {
		return "", fmt.Errorf("recognizer is closed")
	}
	if len(samples) == 0 {
		return "", nil
	}
	stream := sherpa.NewOfflineStream(s.rec)
	if stream == nil {
		return "", fmt.Errorf("failed to create offline stream")
	}
	defer sherpa.DeleteOfflineStream(stream)

	stream.AcceptWaveform(sampleRate, samples)
	s.rec.Decode(stream)
	res := stream.GetResult()
	if res == nil {
		return "", nil
	}
	return res.Text, nil
}

func (s *SherpaRecognizer) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rec != nil {
		sherpa.DeleteOfflineRecognizer(s.rec)
		s.rec = nil
	}
}
