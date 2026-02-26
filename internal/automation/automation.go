package automation

import (
	"log"
	"time"

	"github.com/go-vgo/robotgo"
	"golang.design/x/hotkey"
)

// Service handles keyboard automation and hotkey listening
type Service struct {
	hk        *hotkey.Hotkey
	onTrigger func()
}

// New creates a new automation service
func New() *Service {
	// Ctrl + Alt + W
	hk := hotkey.New([]hotkey.Modifier{hotkey.ModCtrl, hotkey.ModAlt}, hotkey.KeyW)
	return &Service{
		hk: hk,
	}
}

// SetTriggerCallback sets the callback function to be called when the hotkey is triggered
func (s *Service) SetTriggerCallback(callback func()) {
	s.onTrigger = callback
}

// StartListener starts the global hotkey listener
func (s *Service) StartListener() {
	go func() {
		log.Println("[Automation] Global Hotkey Listener Started (Ctrl+Alt+W)...")

		err := s.hk.Register()
		if err != nil {
			log.Printf("[Automation] Failed to register hotkey: %v", err)
			return
		}

		for {
			// Blocks until key is pressed
			<-s.hk.Keydown()

			if s.onTrigger != nil {
				s.onTrigger()
			}
		}
	}()
}

// TypeText types the given text at the current cursor position
func (s *Service) TypeText(text string) {
	robotgo.Type(text)
}

// PasteText pastes the given text using the clipboard
func (s *Service) PasteText(text string) {
	robotgo.WriteAll(text)

	// Release hotkey modifiers
	robotgo.KeyToggle("control", "up")
	robotgo.KeyToggle("alt", "up")
	robotgo.KeyToggle("w", "up")

	time.Sleep(150 * time.Millisecond)

	// Explicit paste sequence
	robotgo.KeyDown("control")
	time.Sleep(50 * time.Millisecond)

	robotgo.KeyTap("v")

	time.Sleep(50 * time.Millisecond)
	robotgo.KeyUp("control")
}

// DeleteCharacters deletes the specified number of characters using backspace
func (s *Service) DeleteCharacters(count int) {
	for range count {
		robotgo.KeyTap("backspace")
	}
}
