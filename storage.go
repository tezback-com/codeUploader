package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func loadProjectDirs() map[string]string {
	data, err := os.ReadFile(configFile)
	if err != nil {
		return make(map[string]string)
	}
	var dirs map[string]string
	err = json.Unmarshal(data, &dirs)
	if err != nil {
		return make(map[string]string)
	}
	return dirs
}

func saveProjectDirs() {
	data, err := json.MarshalIndent(projectDirs, "", "  ")
	if err != nil {
		fmt.Println("❌ Failed to save project dirs:", err)
		return
	}
	err = os.WriteFile(configFile, data, 0644)
	if err != nil {
		fmt.Println("❌ Failed to write project dirs file:", err)
	}
}
