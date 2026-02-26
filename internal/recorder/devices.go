package recorder

import (
	"fmt"
	"github.com/gen2brain/malgo"
)

type AudioDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	IsDefault bool `json:"isDefault"`
}

func (s *Service) GetMicrophones() ([]AudioDevice, error) {
	if s.ctx == nil {
		return nil, fmt.Errorf("recorder not initialized")
	}

	infos, err := s.ctx.Devices(malgo.Capture)
	if err != nil {
		return nil, err
	}

	devices := make([]AudioDevice, 0, len(infos))
	for _, info := range infos {
		devices = append(devices, AudioDevice{
			ID:   info.ID.String(),
			Name: info.Name(),
			IsDefault: info.IsDefault == 1,
		})
	}

	return devices, nil
}
