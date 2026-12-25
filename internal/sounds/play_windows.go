package sounds

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"

	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var mci = syscall.NewLazyDLL("winmm.dll").NewProc("mciSendStringW")

func command(s string) (string, error) {
	p, e := syscall.UTF16PtrFromString(s)
	if e != nil {
		return "", e
	}
	out := make([]uint16, 256)
	result, _, _ := mci.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)), 0)
	if result != 0 {
		return "", fmt.Errorf("Windows could not play this audio (code %d). Try a standard WAV or MP3.", result)
	}
	return syscall.UTF16ToString(out), nil
}
func playFile(ctx context.Context, path string, volume int) error {

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if strings.Contains(path, "\"") {
		return fmt.Errorf("invalid sound path")
	}
	alias := "jmasound" + strconv.FormatInt(time.Now().UnixNano(), 10)
	// Explicit digital-video driver supports per-device volume for WAV and MP3.
	if _, e := command("open \"" + path + "\" type mpegvideo alias " + alias); e != nil {
		return e
	}
	defer command("close " + alias)
	if _, e := command(fmt.Sprintf("setaudio %s volume to %d", alias, volume*10)); e != nil {
		return e
	}
	if _, e := command("play " + alias); e != nil {
		return e
	}
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return nil
		case <-tick.C:
			mode, e := command("status " + alias + " mode")
			if e != nil {
				return e
			}
			if mode != "playing" {
				return nil
			}
		}
	}
}

// PCM WAV playback avoids MCI entirely and scales samples without changing system volume.
func playWAV(ctx context.Context, path string, volume int) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return fmt.Errorf("Invalid WAV file")
	}
	var format, bits uint16
	var rate uint32
	start, end := 0, 0
	for i := 12; i+8 <= len(b); {
		size := int(binary.LittleEndian.Uint32(b[i+4 : i+8]))
		j := i + 8
		if size > len(b)-j {
			return fmt.Errorf("Incomplete WAV file")
		}
		switch string(b[i : i+4]) {
		case "fmt ":
			if size >= 16 {
				format = binary.LittleEndian.Uint16(b[j:])
				rate = binary.LittleEndian.Uint32(b[j+8:])
				bits = binary.LittleEndian.Uint16(b[j+14:])
			}
		case "data":
			start = j
			end = j + size
		}
		i = j + size + (size % 2)
	}
	if format != 1 || bits != 16 || rate == 0 || end <= start {
		return fmt.Errorf("Please use a 16-bit PCM WAV, or MP3")
	}
	for i := start; i+1 < end; i += 2 {
		sample := int16(binary.LittleEndian.Uint16(b[i:]))
		binary.LittleEndian.PutUint16(b[i:], uint16(int16(int(sample)*volume/100)))
	}
	player := syscall.NewLazyDLL("winmm.dll").NewProc("PlaySoundW")
	var pin runtime.Pinner
	pin.Pin(&b[0])
	defer pin.Unpin()
	result, _, _ := player.Call(uintptr(unsafe.Pointer(&b[0])), 0, 7)
	if result == 0 {
		return fmt.Errorf("Windows WAV playback failed; check your audio output device")
	}
	defer func() { player.Call(0, 0, 0); runtime.KeepAlive(b) }()
	duration := time.Duration(float64(end-start) / float64(rate) * float64(time.Second))
	if duration > 15*time.Second {
		duration = 15 * time.Second
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
