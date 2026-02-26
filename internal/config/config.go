package config

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
	"wisper/internal/autostart"
)

type Settings struct {
	MicrophoneID      string `json:"microphoneId"`
	MicrophoneName    string `json:"microphoneName"`
	StartOnBoot       bool   `json:"startOnBoot"`
	TranscriptionLang string `json:"transcriptionLang"` // e.g., "en" or auto
}

type HistoryEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Text      string    `json:"text"`
}

type Service struct {
	configDir string
	settings  Settings
	mu        sync.RWMutex
}

func New() *Service {
	// Determine the config directory based on OS
	userConfigDir, err := os.UserConfigDir()
	if err != nil {
		log.Printf("[Config] Failed to get user config dir, falling back to temp: %v", err)
		userConfigDir = os.TempDir()
	}

	appDir := filepath.Join(userConfigDir, "Wisper")

	// Create directory if it doesn't exist
	if err := os.MkdirAll(appDir, 0755); err != nil {
		log.Printf("[Config] Failed to create config dir: %v", err)
	}

	s := &Service{
		configDir: appDir,
		settings: Settings{
			StartOnBoot:       false,
			TranscriptionLang: "auto",
		},
	}

	s.loadSettings()
	return s
}

func (s *Service) GetConfigDir() string {
	return s.configDir
}

func (s *Service) loadSettings() {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := filepath.Join(s.configDir, "settings.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("[Config] Error reading settings: %v", err)
		}
		return
	}

	if err := json.Unmarshal(data, &s.settings); err != nil {
		log.Printf("[Config] Error parsing settings: %v", err)
	}
}

func (s *Service) saveSettings() error {
	path := filepath.Join(s.configDir, "settings.json")

	data, err := json.MarshalIndent(s.settings, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

func (s *Service) GetSettings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Service) SaveSettings(newSettings Settings) error {
	s.mu.Lock()

	// Check if StartOnBoot changed
	startOnBootChanged := s.settings.StartOnBoot != newSettings.StartOnBoot

	s.settings = newSettings
	s.mu.Unlock()

	// Handle StartOnBoot toggle platform-specifically
	if startOnBootChanged {
		if err := autostart.SetEnabled(newSettings.StartOnBoot); err != nil {
			log.Printf("[Config] Failed to set autostart: %v", err)
		}
	}

	return s.saveSettings()
}

func (s *Service) AddHistory(text string) error {
	path := filepath.Join(s.configDir, "history.json")

	s.mu.Lock()
	defer s.mu.Unlock()

	var history []HistoryEntry

	// Read existing history
	if data, err := os.ReadFile(path); err == nil {
		json.Unmarshal(data, &history)
	}

	// Add new entry
	history = append([]HistoryEntry{{
		Timestamp: time.Now(),
		Text:      text,
	}}, history...)

	// Keep only last 100 entries to prevent file bloat
	if len(history) > 100 {
		history = history[:100]
	}

	// Save
	data, err := json.MarshalIndent(history, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

func (s *Service) GetHistory() ([]HistoryEntry, error) {
	path := filepath.Join(s.configDir, "history.json")

	s.mu.RLock()
	defer s.mu.RUnlock()

	var history []HistoryEntry
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return history, nil
		}
		return nil, err
	}

	err = json.Unmarshal(data, &history)
	return history, err
}
