// Command bmo is the BMO desktop app: a menu-bar triage companion for GitHub maintainers.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := application.New(application.Options{
		Name:        "BMO",
		Description: "Your maintainer sidekick",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			// BMO lives in the menu bar: no Dock icon, and closing the inbox never quits.
			ActivationPolicy: application.ActivationPolicyAccessory,
		},
	})

	inbox := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:   "inbox",
		Title:  "BMO — Inbox",
		Width:  1200,
		Height: 760,
		URL:    "/",
		Hidden: true,
	})
	// Closing the inbox hides it instead of destroying it, so the tray can reopen it.
	inbox.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		inbox.Hide()
		e.Cancel()
	})

	menu := app.NewMenu()
	menu.Add("Open Inbox").OnClick(func(*application.Context) {
		inbox.Show()
		inbox.Focus()
	})
	menu.AddSeparator()
	menu.Add("Quit BMO").OnClick(func(*application.Context) {
		app.Quit()
	})

	tray := app.SystemTray.New()
	tray.SetLabel("BMO")
	tray.SetMenu(menu)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
