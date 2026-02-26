package transcriber

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// AuthProvider defines the interface for authentication
type AuthProvider interface {
	IsLoggedIn() bool
	GetValidToken() (string, error)
	AddCookiesToRequest(req *http.Request)
}

// Response represents the API response
type Response struct {
	Text string `json:"text"`
}

// Service handles audio transcription
type Service struct {
	auth AuthProvider
}

// New creates a new transcriber service
func New(auth AuthProvider) *Service {
	return &Service{
		auth: auth,
	}
}

// Transcribe sends audio data to ChatGPT's Whisper API for transcription
func (s *Service) Transcribe(audioData []byte) (string, error) {
	// Check if logged in
	if !s.auth.IsLoggedIn() {
		return "", fmt.Errorf("not logged in - please login first")
	}

	// Get a valid token, will auto-refresh if needed
	token, err := s.auth.GetValidToken()
	if err != nil {
		return "", fmt.Errorf("failed to get access token: %w", err)
	}

	log.Println("[Transcriber] Transcribing audio... (Sending to ChatGPT API)")
	return s.transcribe(audioData, token)
}

// transcribe performs the actual API call with cookies and access token
func (s *Service) transcribe(audioData []byte, token string) (string, error) {
	// Validate audio data
	if len(audioData) < 44 {
		return "", fmt.Errorf("audio data too small (less than WAV header size)")
	}

	// Check if it's a valid WAV file
	if len(audioData) >= 12 {
		riff := string(audioData[0:4])
		wave := string(audioData[8:12])
		if riff != "RIFF" || wave != "WAVE" {
			log.Printf("[Transcriber] Warning: audio data doesn't appear to be a valid WAV file (header: %s...%s)", riff, wave)
		} else {
			log.Printf("[Transcriber] Valid WAV header detected")
		}
	}

	// Debug: Save audio file for inspection
	debugPath := filepath.Join(os.TempDir(), "wisper_debug_audio.wav")
	if err := os.WriteFile(debugPath, audioData, 0644); err == nil {
		log.Printf("[Transcriber] Debug: Audio saved to %s for inspection", debugPath)
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Create the form file field for audio data
	part, err := writer.CreateFormFile("file", "whisper.wav")
	if err != nil {
		return "", fmt.Errorf("failed to create form file: %w", err)
	}
	_, err = part.Write(audioData)
	if err != nil {
		return "", fmt.Errorf("failed to write audio data: %w", err)
	}

	// Close the writer to finalize the boundary
	err = writer.Close()
	if err != nil {
		return "", fmt.Errorf("failed to close writer: %w", err)
	}

	log.Printf("[Transcriber] Sending %d bytes of audio data (%.2f seconds estimated)",
		len(audioData), float64(len(audioData)-44)/float64(16000*2))

	// ChatGPT internal API endpoint for voice transcription
	url := "https://chatgpt.com/backend-api/transcribe"

	req, err := http.NewRequest("POST", url, body)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	// Add all cookies from auth service (includes CF tokens, session tokens, etc.)
	s.auth.AddCookiesToRequest(req)

	// Set required headers matching the working request
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/144.0.0.0 Safari/537.36")
	req.Header.Set("Origin", "https://chatgpt.com")
	req.Header.Set("Referer", "https://chatgpt.com/?temporary-chat=true")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "en-GB,en;q=0.9")

	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Pragma", "no-cache")
	req.Header.Set("sec-ch-ua", `"Not(A:Brand";v="8", "Chromium";v="144", "Google Chrome";v="144"`)
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-platform", `"Windows"`)
	req.Header.Set("sec-fetch-dest", "empty")
	req.Header.Set("sec-fetch-mode", "cors")
	req.Header.Set("sec-fetch-site", "same-origin")

	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	log.Printf("[Transcriber] Sending request to %s", url)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response body: %w", err)
	}

	log.Printf("[Transcriber] Response status: %d", resp.StatusCode)
	log.Printf("[Transcriber] Response Content-Type: %s", resp.Header.Get("Content-Type"))

	if resp.StatusCode != http.StatusOK {
		log.Printf("[Transcriber] API error (status %d): %s", resp.StatusCode, string(respBody))
		log.Printf("[Transcriber] Response headers: %+v", resp.Header)

		// Log request details for debugging
		log.Printf("[Transcriber] Request Content-Type: %s", req.Header.Get("Content-Type"))
		log.Printf("[Transcriber] Request Content-Length: %d", req.ContentLength)

		// Provide more specific error messages
		if resp.StatusCode == 500 {
			return "", fmt.Errorf("server error - the audio format may not be supported or the API is experiencing issues: %s", string(respBody))
		}
		return "", fmt.Errorf("api error (status %d): %s", resp.StatusCode, string(respBody))
	}

	log.Printf("[Transcriber] Received response: %s", string(respBody))

	var result Response
	if err := json.Unmarshal(respBody, &result); err != nil {
		log.Printf("[Transcriber] Warning: failed to parse JSON: %v. Raw body: %s", err, string(respBody))
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if result.Text == "" {
		log.Printf("[Transcriber] Warning: empty text in response")
		return "", fmt.Errorf("empty transcription result")
	}

	log.Printf("[Transcriber] ✓ Transcription successful: %q", result.Text)
	return result.Text, nil
}
