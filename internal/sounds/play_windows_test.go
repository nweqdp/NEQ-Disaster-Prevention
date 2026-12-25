package sounds

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestWindowsSavedAudio(t *testing.T) {
	path := os.Getenv("JMA_TEST_AUDIO")
	if path == "" {
		t.Skip("set JMA_TEST_AUDIO for local playback verification")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := playFile(ctx, path, 0); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
