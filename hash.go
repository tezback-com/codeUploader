package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func loadHashes(projectName string) {
	// Get the actual project directory for this project
	projectDir := projectDirs[selectedProj.ID]
	if projectDir == "" {
		fmt.Println("❌ No project directory set for:", projectName)
		return
	}

	historyFile := filepath.Join(projectDir, fmt.Sprintf("%s_hash_history.json", projectName))
	currentFile := filepath.Join(projectDir, fmt.Sprintf("%s_hash_current.json", projectName))

	hashCurrent = loadHashFile(currentFile)
	hashHistory = loadHashFile(historyFile)

	if hashCurrent == nil {
		hashCurrent = make(map[string]map[string]string)
	}
	if hashHistory == nil {
		hashHistory = make(map[string]map[string]string)
		isFirstSync = true
		fmt.Println("🚀 Detected first sync: no history file yet")
	} else {
		isFirstSync = false
	}
}

func saveHashes(projectName string) {
	// Get the actual project directory for this project
	projectDir := projectDirs[selectedProj.ID]
	if projectDir == "" {
		fmt.Println("❌ No project directory set for:", projectName)
		return
	}

	historyFile := filepath.Join(projectDir, fmt.Sprintf("%s_hash_history.json", projectName))
	currentFile := filepath.Join(projectDir, fmt.Sprintf("%s_hash_current.json", projectName))

	saveHashFile(historyFile, hashHistory)
	saveHashFile(currentFile, hashCurrent)
}

func loadHashFile(filename string) map[string]map[string]string {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil
	}
	var hashes map[string]map[string]string
	err = json.Unmarshal(data, &hashes)
	if err != nil {
		return nil
	}
	return hashes
}

func saveHashFile(filename string, hashes map[string]map[string]string) {
	data, err := json.MarshalIndent(hashes, "", "  ")
	if err != nil {
		fmt.Println("❌ Failed to marshal hashes:", err)
		return
	}
	err = os.WriteFile(filename, data, 0644)
	if err != nil {
		fmt.Println("❌ Failed to write hash file:", err)
	}
}
