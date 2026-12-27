package main

import (
	"adm1warning/internal/server"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

var simulationOnly = "false"

func run() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.Chdir(filepath.Dir(exe)); err != nil {
		return err
	}
	data, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	data = filepath.Join(data, "JMAWeatherMapEarthquake")
	if simulationOnly == "true" {
		data += "Simulation"
	}
	if err := os.MkdirAll(data, 0700); err != nil {
		log.SetOutput(io.Discard)
	} else if file, openErr := os.OpenFile(filepath.Join(data, "desktop.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); openErr == nil {
		defer file.Close()
		log.SetOutput(file)
	} else {
		log.SetOutput(io.Discard)
	}
	frontendRoot := filepath.Join(data, "V3Beta2Build1Frontend")
	webDir := filepath.Join(frontendRoot, "web-dist")
	readyFile := filepath.Join(frontendRoot, ".ready")
	marker, markerErr := os.ReadFile(readyFile)
	bundleHash := embeddedFrontendHash()
	if markerErr != nil || string(marker) != bundleHash {
		if err := extractEmbeddedFrontend(frontendRoot); err != nil {
			return fmt.Errorf("prepare embedded frontend: %w", err)
		}
		if err := os.WriteFile(readyFile, []byte(bundleHash), 0600); err != nil {
			return fmt.Errorf("mark embedded frontend ready: %w", err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	handlers := make(chan http.Handler, 1)
	failures := make(chan error, 1)
	args := append([]string{"-cache", filepath.Join(data, "jma-cache.json"), "-web", webDir, "-areas", filepath.Join(frontendRoot, "config", "areas.json")}, os.Args[1:]...)
	if simulationOnly == "true" {
		args = append(args, "-mode", "demo", "-bouyomi=")
	}
	go func() { failures <- server.Run(ctx, args, func(h http.Handler) { handlers <- h }) }()
	var handler http.Handler
	select {
	case handler = <-handlers:
	case err := <-failures:
		return fmt.Errorf("start weather service: %w", err)
	}
	// Wails serves the existing UI and API inside the app; no listening TCP port.
	return wails.Run(&options.App{
		Title: "NEQ-Disaster Prevention v3.0Beta2.0 Build 1", Width: 1440, Height: 900, MinWidth: 900, MinHeight: 600,
		BackgroundColour: &options.RGBA{R: 18, G: 22, B: 29, A: 255},
		AssetServer:      &assetserver.Options{Handler: handler},
		OnShutdown:       func(context.Context) { cancel(); <-failures },
		Windows:          &windows.Options{WebviewUserDataPath: filepath.Join(data, "WebView2")},
	})
}

func main() {
	if err := run(); err != nil {
		log.Print(err)
		showError(err.Error())
	}
}
