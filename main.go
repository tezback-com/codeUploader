package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

var (
	apiKey       string
	projectDirs  map[string]string
	selectedProj *Project
)

func main() {
	a := app.NewWithID("com.genhub.sync")
	w := a.NewWindow("TezBack code sync tool")
	w.Resize(fyne.NewSize(600, 450))

	loadAppConfig()
	projectDirs = loadProjectDirs()

	projectList := widget.NewList(
		func() int { return 0 },
		func() fyne.CanvasObject { return widget.NewLabel("Template") },
		func(i widget.ListItemID, o fyne.CanvasObject) {},
	)

	projectScroll := container.NewVScroll(projectList)
	projectScroll.SetMinSize(fyne.NewSize(600, 300))

	// Create stats display
	statsLabel := widget.NewLabel("📊 Sync Statistics:\n• No sync performed yet")
	statsLabel.Wrapping = fyne.TextWrapWord
	statsLabel.Alignment = fyne.TextAlignLeading

	// Create a smaller details button
	detailsButton := widget.NewButton("📊", func() {
		showDetailedStatsDialog(w)
	})
	detailsButton.Importance = widget.LowImportance

	// Make stats label clickable with better layout
	statsContainer := container.NewBorder(
		nil, nil, nil, detailsButton,
		statsLabel,
	)

	statusLabel := widget.NewLabel("")
	dirButton := widget.NewButton("Select Directory", nil)
	dirButton.Hide()
	syncButton := widget.NewButton("Sync Code", nil)
	syncButton.Hide()

	settingsButton := widget.NewButton("Settings", func() {
		showSettingsDialog(w, statusLabel)
	})

	// Create a container that will expand to fill space
	mainContent := container.NewVBox(
		statusLabel,
		projectScroll,
		statsContainer,
	)

	// Create button container with all buttons grouped together
	buttonContainer := container.NewHBox(
		dirButton,
		syncButton,
		settingsButton,
	)

	// Create the main layout with content above and buttons below
	content := container.NewVBox(
		mainContent,
		container.NewPadded(buttonContainer), // Add padding around buttons
	)
	w.SetContent(content)

	// Resize window to fit content after creation
	w.Resize(fyne.NewSize(650, 450))
	w.CenterOnScreen()

	checkAndRequestKey(w, statusLabel, func() {
		loadProjects(w, projectList, statusLabel, dirButton, syncButton, statsLabel)
	})

	w.ShowAndRun()
}
