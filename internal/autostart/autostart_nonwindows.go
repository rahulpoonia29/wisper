//go:build !windows

package autostart

import "log"

// SetEnabled enables or disables the application running on startup
func SetEnabled(enabled bool) error {
	log.Println("[Autostart] Start on boot is only implemented for Windows currently.")
	return nil
}
