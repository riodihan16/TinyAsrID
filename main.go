package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()
	err := wails.Run(&options.App{
		Title:             "TinyType — Ketik dengan suara, offline",
		Width:             1100,
		Height:            820,
		MinWidth:          900,
		MinHeight:         640,
		StartHidden:       app.startMinimized(),
		HideWindowOnClose: true,
		BackgroundColour:  &options.RGBA{R: 9, G: 9, B: 11, A: 1},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			Theme:                windows.Dark,
			BackdropType:         windows.None,
			DisablePinchZoom:     true,
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Messages: &windows.Messages{
				Webview2NotInstalled: "TinyType membutuhkan Microsoft Edge WebView2 Runtime. Pasang WebView2 lalu jalankan TinyType kembali.",
				Error:                "TinyType mengalami kesalahan saat memulai tampilan.",
			},
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.tinytype.voicekeyboard",
			OnSecondInstanceLaunch: func(data options.SecondInstanceData) {
				app.showWindow()
			},
		},
	})
	if err != nil {
		log.Fatalf("TinyType gagal dijalankan: %v", err)
	}
}
