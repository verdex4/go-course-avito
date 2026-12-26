package tripcommands

import (
	"encoding/json"
	"fmt"
)

func unmarshalCommand(data []byte, cmd *CreateTripCommand) error {
	if err := json.Unmarshal(data, cmd); err != nil {
		return fmt.Errorf("unmarshal command: %w", err)
	}

	if err := validateCommand(cmd); err != nil {
		return err
	}

	return nil
}
