package main

import (
	"bytes"
	"embed"
	"log"
	"math/rand/v2"
	"strings"
	"time"

	"wisper/internal/auth"
	"wisper/internal/automation"
	"wisper/internal/config"
	"wisper/internal/recorder"
	"wisper/internal/transcriber"

	"github.com/gen2brain/beeep"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Wails uses Go's `embed` package to embed the frontend files into the binary.
// Any files in the frontend/dist folder will be embedded into the binary and
// made available to the frontend.
// See https://pkg.go.dev/embed for more information.

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Register custom events if needed
}

// main function serves as the application's entry point. It initializes the application, creates a window,
// and starts a goroutine that emits a time-based event every second. It subsequently runs the application and
// logs any error that might occur.
func main() {
	log.Println("[Main] Starting Wisper...")

	// Create services
	configService := config.New()
	authService := auth.New()
	recorderService := recorder.New()
	automationService := automation.New()
	transcriberService := transcriber.New(authService)

	// Create a new Wails application as a tray-first app
	// No windows are shown by default - this is primarily a system tray application
	app := application.New(application.Options{
		Name:        "Wisper",
		Description: "Voice transcription assistant for ChatGPT",
		Services: []application.Service{
			application.NewService(configService),
			application.NewService(authService),
			application.NewService(recorderService),
			application.NewService(automationService),
			application.NewService(transcriberService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		Windows: application.WindowsOptions{
			// Ensure app doesn't terminate when windows are closed
			DisableQuitOnLastWindowClosed: true,
		},
		Linux: application.LinuxOptions{
			// Ensure app doesn't terminate when windows are closed
			DisableQuitOnLastWindowClosed: true,
		},
	})

	// Setup system tray first
	systray := app.SystemTray.New()
	systray.SetLabel("Wisper: Initializing...")

	// Initialize auth service (will check for existing session or prompt login)
	authService.SetApp(app)
	recorderService.SetApp(app)
	go func() {
		authService.Init()
		// Update tray label based on login status
		if authService.IsLoggedIn() {
			systray.SetLabel("Wisper: Ready")
			log.Println("[Main] ✓ Initialization complete - Ready to use")
		} else {
			systray.SetLabel("Wisper: Not Logged In")
			log.Println("[Main] Initialization complete - Waiting for login")
		}
	}()

	// Listen for login success event
	app.Event.On("auth-login-success", func(e *application.CustomEvent) {
		systray.SetLabel("Wisper: Ready")
		beeep.Notify("Wisper", "Login successful! Ready to transcribe.", "")
	})

	// Listen for logout event
	app.Event.On("auth-logout", func(e *application.CustomEvent) {
		systray.SetLabel("Wisper: Not Logged In")
	})

	// Initialize recorder service
	if err := recorderService.Init(); err != nil {
		log.Printf("[Main] Warning: Failed to init recorder service: %v", err)
		systray.SetLabel("Wisper: Recorder Error")
		beeep.Alert("Wisper Error", "Could not initialize audio recorder: "+err.Error(), "")
	}

	// Start Global Hotkey Listener
	automationService.StartListener()

	// Create the Headless Overlay window (hidden by default)
	overlayWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Wisper Overlay",
		Width:            140,
		Height:           40,
		Hidden:           true,
		AlwaysOnTop:      true,
		Frameless:        true,
		URL:              "/#/overlay",
		BackgroundType:   application.BackgroundTypeTranslucent,
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true,
			BackdropType:                      application.None,
		},
		Mac: application.MacWindow{
			Backdrop: application.MacBackdropTransparent,
		},
	})

	centerOverlay := func() {
		screens := application.Get().Screen.GetAll()
		if len(screens) > 0 {
			primary := screens[0]
			for _, s := range screens {
				if s.IsPrimary {
					primary = s
					break
				}
			}
			// Bottom center minus a small margin
			x := primary.WorkArea.X + (primary.WorkArea.Width-140)/2
			y := primary.WorkArea.Y + primary.WorkArea.Height - 40 - 15 // 70 height + 40 margin
			overlayWindow.SetPosition(x, y)
		} else {
			// Fallback if screens aren't available
			overlayWindow.SetRelativePosition(0, 10000)
		}
	}

	// Setup hotkey trigger callback for recording and transcription
	automationService.SetTriggerCallback(func() {
		log.Println("[Main] Hotkey triggered (Ctrl+Alt+W)")

		// Check if user is logged in
		if !authService.IsLoggedIn() {
			log.Println("[Main] User not logged in, showing login window")
			systray.SetLabel("Wisper: Not Logged In")
			beeep.Alert("Wisper", "Please login to ChatGPT first", "")
			authService.ShowLogin()
			return
		}

		if !recorderService.IsRecording() {
			// Start Recording
			log.Println("[Main] Starting recording...")
			systray.SetLabel("Wisper: Recording...")

			centerOverlay()
			overlayWindow.Show()
			err := recorderService.Start()
			if err != nil {
				log.Printf("[Main] Error starting recording: %v", err)
				systray.SetLabel("Wisper: Error")
				beeep.Alert("Wisper Error", "Could not start recording: "+err.Error(), "")
				return
			}
			// Type placeholder
			// automationService.TypeText("(Wisper is listening...)")
		} else {
			// Stop Recording
			log.Println("[Main] Stopping recording...")
			systray.SetLabel("Wisper: Processing...")
			audioData, err := recorderService.Stop()
			if err != nil {
				log.Printf("[Main] Error stopping recording: %v", err)
				systray.SetLabel("Wisper: Error")
				beeep.Alert("Wisper Error", "Could not stop recording: "+err.Error(), "")
				return
			}

			// Convert raw PCM to WAV format
			log.Println("[Main] Converting audio to WAV format...")
			wavBuffer := &bytes.Buffer{}
			if err := recorderService.WriteWavHeader(wavBuffer, audioData, 16000); err != nil {
				log.Printf("[Main] Error creating WAV: %v", err)
				systray.SetLabel("Wisper: Error")
				beeep.Alert("Wisper Error", "Could not create WAV: "+err.Error(), "")
				return
			}
			wavData := wavBuffer.Bytes()
			log.Printf("[Main] WAV file created: %d bytes", len(wavData))

			// Delete placeholder
			// "(Wisper is listening...)" is 24 chars
			// automationService.DeleteCharacters(24)

			// Transcribe using ChatGPT API
			log.Println("[Main] Transcribing audio...")
			text, err := transcriberService.Transcribe(wavData)
			// text := "This is a sample test text"
			if err != nil {
				log.Printf("[Main] Error transcribing: %v", err)

				overlayWindow.Hide()
				// automationService.TypeText("[Transcription Error: " + err.Error() + "]")
				systray.SetLabel("Wisper: Error")
				beeep.Alert("Wisper Transcription Error", err.Error(), "")

				// If auth error, prompt re-login
				if strings.Contains(err.Error(), "not logged in") || strings.Contains(err.Error(), "401") {
					log.Println("[Main] Authentication error, showing login window")
					authService.ShowLogin()
				}

				return
			}

			// Paste Result
			log.Printf("[Main] ✓ Transcription successful, pasting result")

			configService.AddHistory(text)
			overlayWindow.Hide()
			automationService.PasteText(text)
			systray.SetLabel("Wisper: Ready")
			beeep.Notify("Wisper", "Transcription complete", "")
		}
	})

	var settingsWindow *application.WebviewWindow
	// Create the Settings window (hidden by default)
	settingsWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Wisper Settings",
		Width:            800,
		Height:           600,
		Hidden:           true,
		URL:              "/",
		BackgroundColour: application.NewRGB(27, 38, 54),
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	})

	// Build system tray menu
	menu := app.NewMenu()

	menu.Add("Settings").OnClick(func(ctx *application.Context) {
		settingsWindow.Show()
		settingsWindow.Focus()
	})

	menu.AddSeparator()

	var testOverlayRunning bool
	var testOverlayQuit chan struct{}

	menu.Add("Test Overlay UI").OnClick(func(ctx *application.Context) {
		if testOverlayRunning {
			testOverlayRunning = false
			close(testOverlayQuit)
			app.Event.Emit("recording-stop")
			time.AfterFunc(2*time.Second, func() {
				overlayWindow.Hide()
			})
			systray.SetLabel("Wisper: Ready")
			return
		}

		testOverlayRunning = true
		testOverlayQuit = make(chan struct{})
		centerOverlay()
		overlayWindow.Show()
		app.Event.Emit("recording-start")
		systray.SetLabel("Wisper: Testing UI...")

		go func() {
			ticker := time.NewTicker(100 * time.Millisecond) // Slower test updates
			defer ticker.Stop()
			for {
				select {
				case <-testOverlayQuit:
					return
				case <-ticker.C:
					// Simulate random audio levels between 0.0 and 0.2
					val := rand.Float64() * 0.2
					// percentage := int(val * 100)
					// fmt.Println("Simulated audio level:", val)
					app.Event.Emit("audio-level", val)
				}
			}
		}()
	})

	menu.AddSeparator()

	menu.Add("Login to ChatGPT").OnClick(func(ctx *application.Context) {
		authService.ShowLogin()
	})

	menu.Add("Logout").OnClick(func(ctx *application.Context) {
		authService.Logout()
		beeep.Notify("Wisper", "Logged out successfully", "")
	})

	menu.AddSeparator()

	menu.Add("About Wisper").OnClick(func(ctx *application.Context) {
		beeep.Notify("Wisper", "Voice transcription assistant\nPress Ctrl+Alt+W to record", "")
	})

	menu.Add("Quit").OnClick(func(ctx *application.Context) {
		log.Println("[Main] Quit requested")
		app.Quit()
	})

	systray.SetMenu(menu)

	log.Println("[Main] ✓ System tray initialized")
	log.Println("[Main] ✓ Ready - Press Ctrl+Alt+W to start recording")

	// Run the application. This blocks until the application has been exited.
	err := app.Run()

	// If an error occurred while running the application, log it and exit.
	if err != nil {
		log.Fatal(err)
	}

	log.Println("[Main] Application shutdown complete")
}
