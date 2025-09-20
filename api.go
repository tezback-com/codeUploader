package main

import (
	"net/http"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/zalando/go-keyring"
)

func validateKey(key string) bool {
	req, _ := http.NewRequest("GET", appConfig.BaseURL+"/apigenhub/v1/projects/get_list_with_api_key", nil)
	req.Header.Set("x-api-key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return false
	}
	return true
}

func checkAndRequestKey(w fyne.Window, status *widget.Label, onSuccess func()) {
	key, err := keyring.Get(keyringService, keyringUser)
	if err == nil && validateKey(key) {
		apiKey = key
		onSuccess()
		return
	}

	entry := widget.NewEntry()
	entry.SetPlaceHolder("Enter API Key")

	// Create the dialog first so we can reference it
	d := dialog.NewCustom("API Key Required", "Quit", container.NewVBox(entry), w)

	entry.OnChanged = func(s string) {
		if validateKey(s) {
			apiKey = s
			keyring.Set(keyringService, keyringUser, s)
			status.SetText("API Key saved and validated.")
			w.Content().Refresh()
			d.Hide() // Close the dialog when key is validated
			onSuccess()
		} else {
			status.SetText("Invalid API Key.")
		}
	}

	d.Show()
}
