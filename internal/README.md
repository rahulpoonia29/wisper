# Internal Packages

This directory contains the core business logic for Wisper, organized into clean, maintainable packages.

## 📦 Package Structure

```
internal/
├── auth/           # Authentication and session management
├── automation/     # Keyboard automation and hotkey handling
├── recorder/       # Audio recording and WAV encoding
└── transcriber/    # ChatGPT Whisper API integration
```

## 📋 Package Details

### `auth` - Authentication Service

**Location:** `internal/auth/`

**Purpose:** Manages cookie-based authentication with ChatGPT, including session detection, token management, and automatic refresh.

**Key Types:**
- `Service` - Main authentication service
- `SessionResponse` - ChatGPT session data structure
- `Account` - User account information
- `Cookie` - Cookie storage structure

**Key Methods:**
```go
func New() *Service
func (s *Service) Init()
func (s *Service) ShowLogin()
func (s *Service) IsLoggedIn() bool
func (s *Service) GetValidToken() (string, error)
func (s *Service) AddCookiesToRequest(req *http.Request)
func (s *Service) Logout()
```

**Features:**
- Automatic session detection on startup
- Cookie extraction from webview
- In-memory storage of auth data
- Token auto-refresh (5 min before expiry)
- Cloudflare token management

**Example Usage:**
```go
authService := auth.New()
authService.SetApp(app)
authService.Init()

// Check login status
if authService.IsLoggedIn() {
    token, err := authService.GetValidToken()
    // Use token for API requests
}
```

---

### `automation` - Keyboard Automation Service

**Location:** `internal/automation/`

**Purpose:** Handles global hotkey registration and keyboard automation (typing, pasting, deleting).

**Key Types:**
- `Service` - Main automation service

**Key Methods:**
```go
func New() *Service
func (s *Service) StartListener()
func (s *Service) SetTriggerCallback(callback func())
func (s *Service) TypeText(text string)
func (s *Service) PasteText(text string)
func (s *Service) DeleteCharacters(count int)
```

**Features:**
- Global hotkey listener (Ctrl+Alt+W)
- Cross-platform keyboard control
- Clipboard management
- Text insertion and deletion

**Example Usage:**
```go
autoService := automation.New()
autoService.SetTriggerCallback(func() {
    log.Println("Hotkey pressed!")
})
autoService.StartListener()

// Type placeholder
autoService.TypeText("(Listening...)")

// Later, paste result
autoService.DeleteCharacters(14)
autoService.PasteText("Transcribed text")
```

---

### `recorder` - Audio Recording Service

**Location:** `internal/recorder/`

**Purpose:** Manages audio capture from microphone, WAV encoding, and audio feedback sounds.

**Key Types:**
- `Service` - Main recorder service

**Key Methods:**
```go
func New() *Service
func (s *Service) Init() error
func (s *Service) Start() error
func (s *Service) Stop() ([]byte, error)
func (s *Service) IsRecording() bool
func (s *Service) SaveWav(filename string, data []byte) error
```

**Features:**
- Cross-platform audio capture (via malgo)
- WAV format encoding (16-bit PCM)
- Audio feedback (start/stop sounds)
- Thread-safe recording state
- In-memory audio buffering

**Example Usage:**
```go
recService := recorder.New()
if err := recService.Init(); err != nil {
    log.Fatal(err)
}

// Start recording
if err := recService.Start(); err != nil {
    log.Fatal(err)
}

// User speaks...

// Stop and get audio data
audioData, err := recService.Stop()
if err != nil {
    log.Fatal(err)
}

// audioData is now ready for transcription
```

---

### `transcriber` - Transcription Service

**Location:** `internal/transcriber/`

**Purpose:** Integrates with ChatGPT's Whisper API to transcribe audio data.

**Key Types:**
- `Service` - Main transcriber service
- `Response` - API response structure
- `AuthProvider` - Interface for authentication

**Key Methods:**
```go
func New(auth AuthProvider) *Service
func (s *Service) Transcribe(audioData []byte) (string, error)
```

**Features:**
- ChatGPT Whisper API integration
- Automatic token and cookie inclusion
- Browser header mimicry
- Error handling and retry logic

**Example Usage:**
```go
transcService := transcriber.New(authService)

// Transcribe audio
text, err := transcService.Transcribe(audioData)
if err != nil {
    log.Printf("Transcription failed: %v", err)
    return
}

log.Printf("Result: %s", text)
```

---

## 🔗 Dependencies Between Packages

```
main.go
  ├─> auth (standalone)
  ├─> automation (standalone)
  ├─> recorder (standalone)
  └─> transcriber
       └─> requires: auth (via interface)
```

**Dependency Rules:**
- `auth` - No internal dependencies
- `automation` - No internal dependencies
- `recorder` - No internal dependencies
- `transcriber` - Depends on `auth` (via `AuthProvider` interface)

## 🎯 Design Principles

### 1. **Separation of Concerns**
Each package has a single, well-defined responsibility.

### 2. **Interface-Based Dependencies**
`transcriber` depends on `auth` through the `AuthProvider` interface, not concrete types.

### 3. **Encapsulation**
All internal state is private. Public API is minimal and well-documented.

### 4. **Thread Safety**
Services that maintain state use mutex locks (`sync.RWMutex`) for concurrent access.

### 5. **Error Handling**
All errors are wrapped with context using `fmt.Errorf` and `%w` for error chains.

### 6. **Logging**
All packages use prefixed logging: `[Auth]`, `[Transcriber]`, `[Recorder]`, `[Automation]`

## 🧪 Testing Strategy

### Unit Tests (TODO)
Each package should have corresponding test files:
- `internal/auth/auth_test.go`
- `internal/automation/automation_test.go`
- `internal/recorder/recorder_test.go`
- `internal/transcriber/transcriber_test.go`

### Mocking
- Mock `AuthProvider` interface for testing `transcriber`
- Mock webview for testing `auth`
- Mock audio devices for testing `recorder`

### Integration Tests
Test inter-package communication:
- Auth → Transcriber flow
- Recorder → Transcriber flow
- Full end-to-end flow

## 📝 Adding New Features

### Adding a Method to Existing Package
1. Add method to the service struct
2. Document with godoc comments
3. Update package README section
4. Add tests
5. Update main.go if needed

### Adding a New Package
1. Create new directory in `internal/`
2. Create package file (e.g., `package.go`)
3. Define service struct and constructor
4. Document public API
5. Add to this README
6. Add tests
7. Update main.go to use new package

## 🔧 Build and Import

### Import Paths
```go
import (
    "wisper/internal/auth"
    "wisper/internal/automation"
    "wisper/internal/recorder"
    "wisper/internal/transcriber"
)
```

### Module Structure
```
wisper/
├── go.mod (module: wisper)
├── main.go
└── internal/
    ├── auth/auth.go
    ├── automation/automation.go
    ├── recorder/recorder.go
    └── transcriber/transcriber.go
```

## 🚀 Performance Considerations

### Memory Usage
- **auth**: ~5 KB (cookies + tokens)
- **automation**: Minimal (stateless)
- **recorder**: ~500 KB per 30 seconds of audio
- **transcriber**: Minimal (stateless)

### CPU Usage
- **auth**: Low (event-driven)
- **automation**: Low (blocked on hotkey)
- **recorder**: Moderate (audio buffering)
- **transcriber**: Low (I/O bound)

## 📖 Related Documentation

- [Architecture Overview](../ARCHITECTURE.md)
- [API Documentation](https://pkg.go.dev/wisper/internal)
- [Contributing Guide](../CONTRIBUTING.md) (if exists)

## ✅ Checklist for Package Health

- [ ] Single responsibility
- [ ] Minimal public API
- [ ] Well-documented (godoc)
- [ ] Thread-safe where needed
- [ ] Error handling with context
- [ ] Logging with prefix
- [ ] Unit tests written
- [ ] Integration tests pass
- [ ] No circular dependencies
- [ ] Follows Go conventions

---

**Last Updated:** 2024  
**Version:** 2.0.0  
**Maintainer:** Wisper Development Team