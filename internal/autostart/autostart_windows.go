//go:build windows

package autostart

import (
	"log"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// SetEnabled enables or disables the application running on startup
func SetEnabled(enabled bool) error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	exePath = filepath.Clean(exePath)

	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.ALL_ACCESS)
	if err != nil {
		return err
	}
	defer key.Close()

	appName := "Wisper"

	if enabled {
		log.Printf("[Autostart] Enabling start on boot for %s", exePath)
		// Add the application to the startup registry
		err = key.SetStringValue(appName, "\""+exePath+"\"")
		if err != nil {
			return err
		}
	} else {
		log.Printf("[Autostart] Disabling start on boot")
		// Remove the application from the startup registry
		err = key.DeleteValue(appName)
		if err != nil && err != registry.ErrNotExist {
			return err
		}
	}

	return nil
}
