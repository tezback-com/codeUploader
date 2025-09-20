package main

const (
	keyringService = "genhub"
	keyringUser    = "user"
	configFile     = "project_dirs.json"
	appConfigFile  = "config.json"
)

type Project struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Changed bool   `json:"changed"`
}

type AppConfig struct {
	BaseURL string `json:"base_url"`
}

type SyncStats struct {
	UpdatedFiles   int
	SkippedFiles   int
	UnchangedFiles int
	TotalFiles     int
	LastSyncTime   string
	UpdatedDetails []FileChangeDetail
	SkippedDetails []FileChangeDetail
}

type FileChangeDetail struct {
	FilePath   string
	ChangeType string   // "updated", "skipped", "unchanged"
	Details    []string // Function names or line details
}

var appConfig = AppConfig{BaseURL: "https://api.tezback.com"}

var localDiskHashes map[string]map[string]string

var isFirstSync bool

var currentSyncStats SyncStats
