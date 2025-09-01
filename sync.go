package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

func resizeWindowToFitContent(w fyne.Window) {
	// Use a goroutine to add a small delay and avoid blocking the UI
	go func() {
		time.Sleep(100 * time.Millisecond) // Small delay to let UI update

		// Calculate appropriate window size based on content
		content := w.Content()
		if content != nil {
			// Get the minimum size needed for the content
			minSize := content.MinSize()

			// Add some padding for window borders and margins
			windowWidth := minSize.Width + 50
			windowHeight := minSize.Height + 100

			// Set reasonable minimum and maximum sizes
			if windowWidth < 600 {
				windowWidth = 600
			}
			if windowWidth > 800 {
				windowWidth = 800
			}
			if windowHeight < 400 {
				windowHeight = 400
			}
			if windowHeight > 700 {
				windowHeight = 700
			}

			// Only resize if the size has changed significantly
			currentSize := w.Canvas().Size()
			if absFloat(currentSize.Width-float32(windowWidth)) > 20 || absFloat(currentSize.Height-float32(windowHeight)) > 20 {
				w.Resize(fyne.NewSize(windowWidth, 450))
				w.CenterOnScreen()
			}
			w.Resize(fyne.NewSize(windowWidth, 450))
		}
	}()
}

// Helper function to calculate absolute difference for float32
func absFloat(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func performOneTimeSync(status *widget.Label, statsLabel *widget.Label, w fyne.Window) {
	status.SetText("Starting sync...")

	// Reset sync stats
	currentSyncStats = SyncStats{}

	// Reset file counters
	updatedFiles = 0
	skippedFiles = 0
	unchangedFiles = 0

	// Reset detailed tracking
	updatedFileDetails = []FileChangeDetail{}
	skippedFileDetails = []FileChangeDetail{}

	// Clear stats display at the start of sync
	clearSyncStats(statsLabel)

	dir, ok := projectDirs[selectedProj.ID]
	if !ok || dir == "" {
		status.SetText("No directory set.")
		return
	}

	status.SetText("Scanning local files...")

	// 1. Capture local files BEFORE downloading anything
	localDiskHashes = make(map[string]map[string]string)
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			data, err := os.ReadFile(path)
			if err == nil {
				if strings.HasSuffix(path, ".go") {
					hashes, _ := parseGoFile(data)
					localDiskHashes[path] = hashes
				} else {
					// For non-Go files, create line-by-line hashes
					lines := strings.Split(string(data), "\n")
					lineHashes := make(map[string]string)
					for i, line := range lines {
						lineHashes[strconv.Itoa(i)] = hashString(line)
					}
					localDiskHashes[path] = lineHashes
				}
			}
		}
		return nil
	})

	status.SetText("Downloading project files...")

	// 2. Download ZIP
	url := appConfig.BaseURL + "/apigenhub/v1/projects/download-zip-with-api-key?project_id=" + selectedProj.ID
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("x-api-key", apiKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		status.SetText("Sync error: " + err.Error())
		return
	}

	if resp.StatusCode == 208 {
		status.SetText("No changes found.")
		resp.Body.Close()
		resizeWindowToFitContent(w)
		return
	}

	if resp.StatusCode == 200 {
		status.SetText("Processing downloaded files...")

		loadHashes(selectedProj.Name)
		fmt.Printf("🔍 Debug: isFirstSync = %v\n", isFirstSync)

		zipPath := filepath.Join(dir, selectedProj.Name+"-project.zip")
		outFile, err := os.Create(zipPath)
		if err != nil {
			status.SetText("File write error: " + err.Error())
			resp.Body.Close()
			return
		}

		_, err = io.Copy(outFile, resp.Body)
		resp.Body.Close()
		outFile.Close()

		if err != nil {
			status.SetText("Copy error: " + err.Error())
			return
		}

		status.SetText("Extracting and merging files...")

		err = unzip(zipPath, dir)
		if err != nil {
			status.SetText("Unzip error: " + err.Error())
		} else {
			saveHashes(selectedProj.Name)

			// Update sync stats
			currentSyncStats.UpdatedFiles = updatedFiles
			currentSyncStats.SkippedFiles = skippedFiles
			currentSyncStats.UnchangedFiles = unchangedFiles
			currentSyncStats.TotalFiles = updatedFiles + skippedFiles + unchangedFiles
			currentSyncStats.LastSyncTime = time.Now().Format("15:04:05")
			currentSyncStats.UpdatedDetails = updatedFileDetails
			currentSyncStats.SkippedDetails = skippedFileDetails

			fmt.Printf("🔍 Debug: Files processed - Updated: %d, Skipped: %d, Unchanged: %d\n",
				updatedFiles, skippedFiles, unchangedFiles)

			// Check if there were any updates
			if updatedFiles == 0 && skippedFiles == 0 && unchangedFiles == 0 {
				// No files were processed, clear stats
				clearSyncStats(statsLabel)
				status.SetText("No files to sync.")
			} else {
				status.SetText("Finalizing sync...")
				showSyncReport()
				updateSyncStatus(status, statsLabel)
			}

			// Resize window to fit content after sync completion
			resizeWindowToFitContent(w)
		}

		os.Remove(zipPath)
	} else {
		status.SetText(fmt.Sprintf("Unexpected response: %d", resp.StatusCode))
	}
}

func loadProjects(w fyne.Window, list *widget.List, status *widget.Label, dirButton, syncButton *widget.Button, statsLabel *widget.Label) {
	req, _ := http.NewRequest("GET", appConfig.BaseURL+"/apigenhub/v1/projects/get_list_with_api_key", nil)
	req.Header.Set("x-api-key", apiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		status.SetText("Failed to load projects.")
		return
	}
	defer resp.Body.Close()

	var projects []Project
	json.NewDecoder(resp.Body).Decode(&projects)

	list.Length = func() int { return len(projects) }
	list.UpdateItem = func(i widget.ListItemID, o fyne.CanvasObject) {
		o.(*widget.Label).SetText(projects[i].Name)
	}
	list.OnSelected = func(i widget.ListItemID) {
		selectedProj = &projects[i]

		dirButton.Show()
		syncButton.Show()
		w.Content().Refresh()

		// Clear stats when selecting a new project
		clearSyncStats(statsLabel)

		projectPath := projectDirs[selectedProj.ID]
		if projectPath != "" {
			status.SetText(fmt.Sprintf("Selected: %s\nSaved path: %s", selectedProj.Name, projectPath))
		} else {
			status.SetText("Selected: " + selectedProj.Name)
		}

		dirButton.OnTapped = func() {
			dialog.ShowFolderOpen(func(uri fyne.ListableURI, err error) {
				if err != nil {
					status.SetText("Error selecting directory: " + err.Error())
					return
				}
				if uri != nil {
					projectDirs[selectedProj.ID] = uri.Path()
					saveProjectDirs()
					status.SetText(fmt.Sprintf("Directory set for %s\nPath: %s", selectedProj.Name, uri.Path()))
					// Resize window after directory is set
					resizeWindowToFitContent(w)
				}
			}, w)
		}

		syncButton.OnTapped = func() {
			go performOneTimeSync(status, statsLabel, w)
		}

		// Resize window after project selection
		resizeWindowToFitContent(w)
	}

	list.Refresh()

	// Resize window after projects are loaded
	resizeWindowToFitContent(w)
}

func showSyncReport() {
	fmt.Println("\n📝 Sync Report:")
	fmt.Printf("✅ Updated files: %d\n", updatedFiles)
	fmt.Printf("⚠️ Skipped files (user modified): %d\n", skippedFiles)
	fmt.Printf("➖ Unchanged files: %d\n", unchangedFiles)
}

func showDetailedStatsDialog(w fyne.Window) {
	var content strings.Builder
	content.WriteString("📊 Detailed Sync Statistics\n\n")

	// Show updated files
	if len(currentSyncStats.UpdatedDetails) > 0 {
		content.WriteString("✅ Updated Files:\n")
		for _, detail := range currentSyncStats.UpdatedDetails {
			content.WriteString(fmt.Sprintf("  📄 %s\n", detail.FilePath))
			for _, funcDetail := range detail.Details {
				content.WriteString(fmt.Sprintf("    • %s\n", funcDetail))
			}
		}
		content.WriteString("\n")
	}

	// Show skipped files
	if len(currentSyncStats.SkippedDetails) > 0 {
		content.WriteString("⚠️ Skipped Files (User Modified):\n")
		for _, detail := range currentSyncStats.SkippedDetails {
			content.WriteString(fmt.Sprintf("  📄 %s\n", detail.FilePath))
			for _, funcDetail := range detail.Details {
				content.WriteString(fmt.Sprintf("    • %s\n", funcDetail))
			}
		}
		content.WriteString("\n")
	}

	// Show summary
	content.WriteString(fmt.Sprintf("📈 Summary:\n"))
	content.WriteString(fmt.Sprintf("  • Total files processed: %d\n", currentSyncStats.TotalFiles))
	content.WriteString(fmt.Sprintf("  • Updated files: %d\n", currentSyncStats.UpdatedFiles))
	content.WriteString(fmt.Sprintf("  • Skipped files: %d\n", currentSyncStats.SkippedFiles))
	content.WriteString(fmt.Sprintf("  • Unchanged files: %d\n", currentSyncStats.UnchangedFiles))
	content.WriteString(fmt.Sprintf("  • Last sync: %s\n", currentSyncStats.LastSyncTime))

	// Create dialog
	label := widget.NewLabel(content.String())
	label.Wrapping = fyne.TextWrapWord
	label.Alignment = fyne.TextAlignLeading

	scroll := container.NewVScroll(label)
	scroll.SetMinSize(fyne.NewSize(600, 400))

	dialog.ShowCustom("Detailed Sync Statistics", "Close", scroll, w)
}

func clearSyncStats(statsLabel *widget.Label) {
	// Reset sync stats
	currentSyncStats = SyncStats{}

	// Update stats label to show no sync performed
	statsLabel.SetText("📊 Sync Statistics:\n• No sync performed yet")
	statsLabel.Refresh()
}

func updateSyncStatus(status *widget.Label, statsLabel *widget.Label) {
	statusText := fmt.Sprintf("✅ Sync completed at %s", currentSyncStats.LastSyncTime)
	status.SetText(statusText)

	// Update stats label with detailed information - ensure no empty lines
	statsText := fmt.Sprintf("📊 Sync Statistics:\n")
	statsText += fmt.Sprintf("• Total files processed: %d\n", currentSyncStats.TotalFiles)
	statsText += fmt.Sprintf("• ✅ Updated files: %d\n", currentSyncStats.UpdatedFiles)
	statsText += fmt.Sprintf("• ⚠️ Skipped files (user modified): %d\n", currentSyncStats.SkippedFiles)
	statsText += fmt.Sprintf("• ➖ Unchanged files: %d\n", currentSyncStats.UnchangedFiles)
	statsText += fmt.Sprintf("• Last sync: %s", currentSyncStats.LastSyncTime)

	// Trim any potential trailing whitespace and ensure no double newlines
	statsText = strings.TrimSpace(statsText)
	statsText = strings.ReplaceAll(statsText, "\n\n", "\n")
	statsLabel.SetText(statsText)

	// Force refresh of the stats label
	statsLabel.Refresh()
}
