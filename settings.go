package main

import (
	"encoding/json"
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/zalando/go-keyring"
)

func showSettingsDialog(w fyne.Window, status *widget.Label) {
	apiEntry := widget.NewEntry()
	apiEntry.SetText(apiKey)

	urlEntry := widget.NewEntry()
	urlEntry.SetText(appConfig.BaseURL)

	form := container.NewVBox(
		widget.NewLabel("API Key"),
		apiEntry,
		widget.NewLabel("Base URL"),
		urlEntry,
	)

	// Declare dialog variable first
	var d *dialog.CustomDialog

	saveBtn := widget.NewButton("Save", func() {
		apiKey = apiEntry.Text
		appConfig.BaseURL = urlEntry.Text
		_ = keyring.Set(keyringService, keyringUser, apiKey)
		saveAppConfig()
		status.SetText("Settings updated.")
		d.Hide() // Close the dialog after saving
	})

	content := container.NewVBox(form, saveBtn)

	// Create the custom dialog with content
	d = dialog.NewCustom("Settings", "Close", content, w)

	// Set the minimum size to make it wider
	d.Resize(fyne.NewSize(400, 200)) // Adjust width and height as needed

	d.Show()
}

func loadAppConfig() {
	data, err := os.ReadFile(appConfigFile)
	if err != nil {
		return
	}
	_ = json.Unmarshal(data, &appConfig)
}

func saveAppConfig() {
	data, _ := json.MarshalIndent(appConfig, "", "  ")
	_ = os.WriteFile(appConfigFile, data, 0644)
}
