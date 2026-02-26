package recorder

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/gen2brain/malgo"
	"github.com/gopxl/beep"
	"github.com/gopxl/beep/speaker"
	"github.com/gopxl/beep/wav"
)

// Service handles audio recording
type Service struct {
	app          *application.App
	ctx          *malgo.AllocatedContext
	device       *malgo.Device
	deviceConfig malgo.DeviceConfig
	isRecording  bool
	stopChan     chan struct{}
	mu           sync.Mutex
	audioBuffer  []byte

	// Sounds
	startSound *beep.Buffer
	stopSound  *beep.Buffer
	errorSound *beep.Buffer
}

// New creates a new recorder service
func New() *Service {
	return &Service{
		stopChan: make(chan struct{}),
	}
}

// Init initializes the audio recording system
func (s *Service) Init() error {
	var err error
	s.ctx, err = malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return fmt.Errorf("failed to init malgo context: %v", err)
	}

	// Prepare device config (Standard microphone settings)
	s.deviceConfig = malgo.DefaultDeviceConfig(malgo.Capture)
	s.deviceConfig.Capture.Format = malgo.FormatS16
	s.deviceConfig.Capture.Channels = 1
	s.deviceConfig.SampleRate = 16000
	s.deviceConfig.Alsa.NoMMap = 1

	// Initialize speaker for feedback
	sr := beep.SampleRate(44100)
	speaker.Init(sr, sr.N(time.Second/10))

	// Load sounds
	s.startSound = s.loadSound("build/assets/start.wav")
	s.stopSound = s.loadSound("build/assets/stop.wav")
	s.errorSound = s.loadSound("build/assets/error.wav")

	return nil
}

// loadSound loads a WAV file into a buffer
func (s *Service) loadSound(path string) *beep.Buffer {
	f, err := os.Open(path)
	if err != nil {
		log.Printf("[Recorder] Warning: could not load sound %s: %v", path, err)
		return nil
	}
	defer f.Close()

	streamer, format, err := wav.Decode(f)
	if err != nil {
		log.Printf("[Recorder] Warning: could not decode sound %s: %v", path, err)
		return nil
	}

	buffer := beep.NewBuffer(format)
	buffer.Append(streamer)
	streamer.Close()
	return buffer
}

// playSound plays an audio feedback sound
func (s *Service) playSound(buffer *beep.Buffer) {
	if buffer != nil {
		speaker.Play(buffer.Streamer(0, buffer.Len()))
	}
}

// Start begins recording audio
func (s *Service) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.isRecording {
		return fmt.Errorf("already recording")
	}

	s.playSound(s.startSound)

	s.audioBuffer = make([]byte, 0)

	lastEmit := time.Now()

	onRecv := func(pOutputSample, pInputSamples []byte, framecount uint32) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.isRecording && len(pInputSamples) > 0 {
			s.audioBuffer = append(s.audioBuffer, pInputSamples...)

			if s.app != nil {
				now := time.Now()
				// Throttle events to max 20 per second
				if now.Sub(lastEmit) > 100*time.Millisecond {
					rms := calculateRMS(pInputSamples)
					s.app.Event.Emit("audio-level", rms)
					lastEmit = now
				}
			}
		}
	}

	var err error
	s.device, err = malgo.InitDevice(s.ctx.Context, s.deviceConfig, malgo.DeviceCallbacks{
		Data: onRecv,
	})
	if err != nil {
		return fmt.Errorf("failed to init device: %v", err)
	}

	err = s.device.Start()
	if err != nil {
		return fmt.Errorf("failed to start device: %v", err)
	}

	s.isRecording = true
	log.Println("[Recorder] Recording started...")
	if s.app != nil {
		s.app.Event.Emit("recording-start")
	}
	return nil
}

// Stop stops recording and returns the captured audio data
func (s *Service) Stop() ([]byte, error) {
	s.mu.Lock()
	if !s.isRecording {
		s.mu.Unlock()
		return nil, fmt.Errorf("not recording")
	}
	s.isRecording = false
	if s.app != nil {
		s.app.Event.Emit("recording-stop")
	}
	s.mu.Unlock()

	s.device.Uninit() // Stop and uninit

	s.playSound(s.stopSound)
	log.Printf("[Recorder] Recording stopped. Captured bytes: %d", len(s.audioBuffer))

	// Validate audio data
	if len(s.audioBuffer) == 0 {
		return nil, fmt.Errorf("no audio data captured")
	}

	if len(s.audioBuffer) < 16000 { // Less than 0.5 seconds at 16kHz mono 16-bit
		log.Printf("[Recorder] Warning: Very short audio recording (%d bytes)", len(s.audioBuffer))
	}

	// Log audio stats
	duration := float64(len(s.audioBuffer)) / float64(16000*2) // 16kHz, 16-bit
	log.Printf("[Recorder] Audio duration: %.2f seconds", duration)

	// Calculate and log audio level
	rms := calculateRMS(s.audioBuffer)
	log.Printf("[Recorder] Audio RMS level: %.4f", rms)

	if rms < 0.001 {
		log.Printf("[Recorder] Warning: Audio level very low, may be silence")
	}

	return s.audioBuffer, nil
}

// IsRecording returns whether recording is currently active
func (s *Service) IsRecording() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.isRecording
}

// SaveWav saves the raw PCM buffer to a valid WAV file
func (s *Service) SaveWav(filename string, data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("no audio data to save")
	}

	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()

	log.Printf("[Recorder] Writing WAV file: %s (%d bytes)", filename, len(data))
	return s.WriteWavHeader(f, data, 16000)
}

// WriteWavHeader writes a WAV file header with proper error handling
func (s *Service) WriteWavHeader(w io.Writer, data []byte, sampleRate int) error {
	numChannels := int16(1)    // Mono
	bitsPerSample := int16(16) // 16-bit
	byteRate := int32(sampleRate * int(numChannels) * int(bitsPerSample) / 8)
	blockAlign := int16(numChannels * bitsPerSample / 8)
	dataSize := int32(len(data))
	chunkSize := int32(36 + len(data))

	// RIFF header
	if err := binary.Write(w, binary.LittleEndian, []byte("RIFF")); err != nil {
		return fmt.Errorf("failed to write RIFF header: %w", err)
	}
	if err := binary.Write(w, binary.LittleEndian, chunkSize); err != nil {
		return fmt.Errorf("failed to write chunk size: %w", err)
	}
	if err := binary.Write(w, binary.LittleEndian, []byte("WAVE")); err != nil {
		return fmt.Errorf("failed to write WAVE header: %w", err)
	}

	// fmt chunk
	if err := binary.Write(w, binary.LittleEndian, []byte("fmt ")); err != nil {
		return fmt.Errorf("failed to write fmt chunk: %w", err)
	}
	if err := binary.Write(w, binary.LittleEndian, int32(16)); err != nil { // Chunk size
		return fmt.Errorf("failed to write fmt chunk size: %w", err)
	}
	if err := binary.Write(w, binary.LittleEndian, int16(1)); err != nil { // PCM format
		return fmt.Errorf("failed to write audio format: %w", err)
	}
	if err := binary.Write(w, binary.LittleEndian, numChannels); err != nil {
		return fmt.Errorf("failed to write channel count: %w", err)
	}
	if err := binary.Write(w, binary.LittleEndian, int32(sampleRate)); err != nil {
		return fmt.Errorf("failed to write sample rate: %w", err)
	}
	if err := binary.Write(w, binary.LittleEndian, byteRate); err != nil {
		return fmt.Errorf("failed to write byte rate: %w", err)
	}
	if err := binary.Write(w, binary.LittleEndian, blockAlign); err != nil {
		return fmt.Errorf("failed to write block align: %w", err)
	}
	if err := binary.Write(w, binary.LittleEndian, bitsPerSample); err != nil {
		return fmt.Errorf("failed to write bits per sample: %w", err)
	}

	// data chunk
	if err := binary.Write(w, binary.LittleEndian, []byte("data")); err != nil {
		return fmt.Errorf("failed to write data chunk header: %w", err)
	}
	if err := binary.Write(w, binary.LittleEndian, dataSize); err != nil {
		return fmt.Errorf("failed to write data size: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("failed to write audio data: %w", err)
	}

	log.Printf("[Recorder] WAV file written successfully: sample rate=%d, channels=%d, bits=%d, duration=%.2fs",
		sampleRate, numChannels, bitsPerSample, float64(len(data))/float64(byteRate))

	return nil
}

// GetTempPath returns a temporary path for saving recordings
func (s *Service) GetTempPath() string {
	return filepath.Join(os.TempDir(), "wisper_recording.wav")
}

// SetApp sets the application reference for emitting events
func (s *Service) SetApp(app *application.App) {
	s.app = app
}

// calculateRMS calculates root mean square of audio samples for volume visualization
func calculateRMS(samples []byte) float64 {
	if len(samples) == 0 {
		return 0
	}

	var sum float64
	// Assuming 16-bit PCM (2 bytes per sample)
	for i := 0; i < len(samples)-1; i += 2 {
		// Convert 2 bytes to int16 (little endian)
		sample := int16(samples[i]) | int16(samples[i+1])<<8
		// Normalize to -1.0 to 1.0
		val := float64(sample) / 32768.0
		sum += val * val
	}

	rms := math.Sqrt(sum / float64(len(samples)/2))
	return rms
}
