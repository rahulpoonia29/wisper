package auth

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// SessionResponse represents the response from /api/auth/session
type SessionResponse struct {
	User struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		IDP   string `json:"idp"`
		IAT   int64  `json:"iat"`
		MFA   bool   `json:"mfa"`
	} `json:"user"`
	Expires      string  `json:"expires"`
	Account      Account `json:"account"`
	AccessToken  string  `json:"accessToken"`
	AuthProvider string  `json:"authProvider"`
	SessionToken string  `json:"sessionToken"`
}

// Account represents user account details
type Account struct {
	ID                                          string `json:"id"`
	PlanType                                    string `json:"planType"`
	Structure                                   string `json:"structure"`
	IsFedrampCompliantWorkspace                 bool   `json:"isFedrampCompliantWorkspace"`
	IsConversationClassifierEnabledForWorkspace bool   `json:"isConversationClassifierEnabledForWorkspace"`
	IsDelinquent                                bool   `json:"isDelinquent"`
	ResidencyRegion                             string `json:"residencyRegion"`
	ComputeResidency                            string `json:"computeResidency"`
}

// Cookie represents a stored cookie
type Cookie struct {
	Name     string
	Value    string
	Domain   string
	Path     string
	Expires  time.Time
	Secure   bool
	HttpOnly bool
	SameSite string
}

// Service handles authentication with ChatGPT
type Service struct {
	app          *application.App
	authWindow   *application.WebviewWindow
	accessToken  string
	sessionToken string
	cookies      []Cookie
	sessionData  *SessionResponse
	tokenExpiry  time.Time
	mu           sync.RWMutex
	refreshTimer *time.Timer
	isLoggedIn   bool
}

// New creates a new authentication service
func New() *Service {
	return &Service{
		cookies: make([]Cookie, 0),
	}
}

// SetApp sets the application reference
func (s *Service) SetApp(app *application.App) {
	s.app = app
}

// Init checks for existing session on startup
func (s *Service) Init() {
	log.Println("[Auth] Initializing...")

	// Create a hidden webview to check for cookies
	tempWindow := s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Auth Check",
		Width:  1,
		Height: 1,
		Hidden: true,
		URL:    "https://chatgpt.com",
	})

	// Wait a moment for the webview to initialize and load cookies
	time.Sleep(1 * time.Second)

	// Check for session token cookie
	cookies := tempWindow.GetCookies("https://chatgpt.com")

	hasSessionToken := false
	for _, cookie := range cookies {
		if cookie.Name == "__Secure-next-auth.session-token" {
			hasSessionToken = true
			log.Println("[Auth] Found existing session token")
			break
		}
	}

	if hasSessionToken {
		log.Println("[Auth] Session token found, extracting all cookies...")
		s.extractAndStoreCookies(tempWindow)

		// Fetch session data
		if err := s.fetchSessionData(); err != nil {
			log.Printf("[Auth] Failed to fetch session data: %v", err)
			log.Println("[Auth] Will require login")
			tempWindow.Close()
			s.ShowLogin()
		} else {
			log.Println("[Auth] ✓ Authentication successful")
			s.isLoggedIn = true
			tempWindow.Close()

			// Schedule token refresh
			s.scheduleTokenRefresh()
		}
	} else {
		log.Println("[Auth] No session token found, opening login window...")
		tempWindow.Close()
		s.ShowLogin()
	}
}

// extractAndStoreCookies extracts all cookies from the webview and stores them in memory
func (s *Service) extractAndStoreCookies(window *application.WebviewWindow) {
	s.mu.Lock()
	defer s.mu.Unlock()

	wailsCookies := window.GetCookies("https://chatgpt.com")
	s.cookies = make([]Cookie, 0, len(wailsCookies))

	for _, c := range wailsCookies {
		cookie := Cookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Secure:   c.Secure,
			HttpOnly: c.HttpOnly,
			SameSite: fmt.Sprintf("%d", c.SameSite),
		}

		// Store the expires time
		cookie.Expires = c.Expires

		s.cookies = append(s.cookies, cookie)

		// Store session token separately for easy access
		if c.Name == "__Secure-next-auth.session-token" {
			s.sessionToken = c.Value
		}
	}

	log.Printf("[Auth] ✓ Stored %d cookies in memory\n", len(s.cookies))
}

// fetchSessionData makes a request to /api/auth/session to get the access token
func (s *Service) fetchSessionData() error {
	url := "https://chatgpt.com/api/auth/session"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	// Add all stored cookies to the request
	s.mu.RLock()
	for _, cookie := range s.cookies {
		req.AddCookie(&http.Cookie{
			Name:     cookie.Name,
			Value:    cookie.Value,
			Domain:   cookie.Domain,
			Path:     cookie.Path,
			Secure:   cookie.Secure,
			HttpOnly: cookie.HttpOnly,
		})
	}
	s.mu.RUnlock()

	// Add headers to mimic browser
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", "https://chatgpt.com/")
	req.Header.Set("Origin", "https://chatgpt.com")

	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("api error (status %d): %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response: %w", err)
	}

	var sessionResp SessionResponse
	if err := json.Unmarshal(body, &sessionResp); err != nil {
		return fmt.Errorf("failed to parse session data: %w", err)
	}

	// Store session data
	s.mu.Lock()
	s.sessionData = &sessionResp
	s.accessToken = sessionResp.AccessToken

	// Parse expiry time
	if sessionResp.Expires != "" {
		expiry, err := time.Parse(time.RFC3339, sessionResp.Expires)
		if err != nil {
			log.Printf("[Auth] Warning: failed to parse expiry time: %v", err)
			s.tokenExpiry = time.Now().Add(24 * time.Hour) // Default to 24 hours
		} else {
			s.tokenExpiry = expiry
		}
	} else {
		s.tokenExpiry = time.Now().Add(24 * time.Hour)
	}
	s.mu.Unlock()

	log.Printf("[Auth] ✓ Session data fetched successfully")
	log.Printf("[Auth]   User: %s", sessionResp.User.Email)
	log.Printf("[Auth]   Plan: %s", sessionResp.Account.PlanType)
	log.Printf("[Auth]   Token expires: %s", s.tokenExpiry.Format(time.RFC3339))

	return nil
}

// ShowLogin creates and shows the auth window for login
func (s *Service) ShowLogin() {
	// If window already exists, just show it
	if s.authWindow != nil {
		s.authWindow.Show()
		s.authWindow.Focus()
		return
	}

	// Create the auth window
	s.authWindow = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Login to ChatGPT - Wisper",
		Width:  900,
		Height: 700,
		Hidden: false,
		URL:    "https://chatgpt.com",
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	})

	// Add cookie polling
	stopPolling := make(chan struct{})
	
	s.authWindow.OnWindowEvent(events.Common.WindowClosing, func(e *application.WindowEvent) {
		close(stopPolling)
		s.authWindow = nil
	})

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-stopPolling:
				return
			case <-ticker.C:
				if s.authWindow == nil {
					return
				}
				
				// Using the App's proper way to run UI thread or just ignore if it's safe to call GetCookies from background
				// For now, since wails API changed, we'll try to just call it and recover if panic
				func() {
					defer func() {
						if r := recover(); r != nil {
							log.Printf("[Auth] Recovered from polling panic: %v", r)
						}
					}()
					
					if s.authWindow == nil {
						return
					}
					
					cookies := s.authWindow.GetCookies("https://chatgpt.com")
					hasSessionToken := false
					for _, cookie := range cookies {
						if cookie.Name == "__Secure-next-auth.session-token" && cookie.Value != "" {
							hasSessionToken = true
							break
						}
					}

					if hasSessionToken && !s.isLoggedIn {
						log.Println("[Auth] Session token detected via polling")

						// Extract all cookies
						s.extractAndStoreCookies(s.authWindow)

						// Fetch session data
						if err := s.fetchSessionData(); err != nil {
							log.Printf("[Auth] Failed to fetch session data: %v", err)
							return
						}

						s.mu.Lock()
						s.isLoggedIn = true
						s.mu.Unlock()

						log.Println("[Auth] ✓ Login successful!")

						// Hide the login window instead of closing so we keep the session
						s.authWindow.Hide()

						// Schedule token refresh
						s.scheduleTokenRefresh()

						// Emit event to notify app
						if s.app != nil {
							s.app.Event.Emit("auth-login-success", map[string]string{"status": "connected"})
						}
					}
				}()
			}
		}
	}()

	s.authWindow.Show()
	s.authWindow.Focus()
}

// GetAccessToken returns the current access token
func (s *Service) GetAccessToken() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.accessToken
}

// GetCookies returns all stored cookies
func (s *Service) GetCookies() []Cookie {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cookies
}

// GetValidToken returns a valid access token, refreshing if needed
func (s *Service) GetValidToken() (string, error) {
	s.mu.RLock()

	// Check if we're logged in
	if !s.isLoggedIn {
		s.mu.RUnlock()
		return "", fmt.Errorf("not logged in")
	}

	// Check if token exists and is still valid (with 5 minute buffer)
	if s.accessToken != "" && time.Now().Before(s.tokenExpiry.Add(-5*time.Minute)) {
		token := s.accessToken
		s.mu.RUnlock()
		return token, nil
	}

	s.mu.RUnlock()

	// Token expired or about to expire, refresh it
	log.Println("[Auth] Token expired or about to expire, refreshing...")
	if err := s.refreshToken(); err != nil {
		return "", fmt.Errorf("failed to refresh token: %w", err)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.accessToken, nil
}

// refreshToken fetches a new session from the API
func (s *Service) refreshToken() error {
	log.Println("[Auth] Refreshing token...")

	// Re-fetch session data with existing cookies
	if err := s.fetchSessionData(); err != nil {
		log.Printf("[Auth] Failed to refresh token: %v", err)

		// If refresh fails, mark as not logged in and show login
		s.mu.Lock()
		s.isLoggedIn = false
		s.mu.Unlock()

		s.ShowLogin()
		return err
	}

	log.Println("[Auth] ✓ Token refreshed successfully")
	return nil
}

// scheduleTokenRefresh sets up a timer to refresh the token before it expires
func (s *Service) scheduleTokenRefresh() {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Cancel existing timer if any
	if s.refreshTimer != nil {
		s.refreshTimer.Stop()
	}

	// Calculate time until refresh (5 minutes before expiry)
	refreshDuration := time.Until(s.tokenExpiry.Add(-5 * time.Minute))

	// If already past refresh time, refresh immediately
	if refreshDuration <= 0 {
		refreshDuration = 10 * time.Second
	}

	log.Printf("[Auth] Scheduling token refresh in %s", refreshDuration)

	s.refreshTimer = time.AfterFunc(refreshDuration, func() {
		log.Println("[Auth] Auto-refreshing token...")
		if err := s.refreshToken(); err != nil {
			log.Printf("[Auth] Auto-refresh failed: %v", err)
		} else {
			// Schedule next refresh
			s.scheduleTokenRefresh()
		}
	})
}

// IsLoggedIn returns whether the user is currently logged in
func (s *Service) IsLoggedIn() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isLoggedIn
}

// GetSessionData returns the current session data
func (s *Service) GetSessionData() *SessionResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessionData
}

// AddCookiesToRequest adds all stored cookies to an HTTP request
func (s *Service) AddCookiesToRequest(req *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, cookie := range s.cookies {
		req.AddCookie(&http.Cookie{
			Name:     cookie.Name,
			Value:    cookie.Value,
			Domain:   cookie.Domain,
			Path:     cookie.Path,
			Secure:   cookie.Secure,
			HttpOnly: cookie.HttpOnly,
		})
	}
}

// Logout clears all stored auth data
func (s *Service) Logout() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.accessToken = ""
	s.sessionToken = ""
	s.cookies = make([]Cookie, 0)
	s.sessionData = nil
	s.isLoggedIn = false

	if s.refreshTimer != nil {
		s.refreshTimer.Stop()
		s.refreshTimer = nil
	}

	log.Println("[Auth] Logged out")

	// Emit event
	if s.app != nil {
		s.app.Event.Emit("auth-logout", map[string]string{"status": "logged_out"})
	}
}
