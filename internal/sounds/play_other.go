//go:build !windows

package sounds

import (
	"context"
	"fmt"
)

func playFile(context.Context, string, int) error {
	return fmt.Errorf("custom sound playback requires Windows")
}
