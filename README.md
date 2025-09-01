# TezBack Code Sync Tool

A Go-based desktop application for synchronizing code projects with a remote backend, built with the Fyne GUI framework.

## Features

- **Smart Code Synchronization**: Intelligently merges changes while preserving user modifications
- **AST-based Processing**: Uses Go's AST parser for accurate code structure analysis
- **Hash-based Change Detection**: Tracks changes using SHA256 hashes at function/type level
- **Project Management**: Lists and manages multiple projects from remote backend
- **Real-time Statistics**: Displays detailed sync statistics in the UI
- **Secure Authentication**: Uses system keyring for API key storage

## Project Structure

```
codeUploader/
├── main.go                    # Main application entry point
├── api.go                     # API integration and authentication
├── sync.go                    # Sync operations and progress tracking
├── storage.go                 # Data persistence and project directories
├── hash.go                    # Hash management for file tracking
├── goprocess.go               # Go file processing and AST analysis
├── unzip.go                   # ZIP extraction and file handling
├── settings.go                # Settings UI and configuration
├── types.go                   # Data structures and constants
├── go.mod                     # Go module dependencies
├── go.sum                     # Dependency checksums
├── project_dirs.json          # Project directory mappings
├── .gitignore                 # Git ignore rules
└── README.md                  # Project documentation
```

## Sync Statistics

The application now displays detailed sync statistics in the UI:

- **Total files processed**: Number of files analyzed during sync
- **Updated files**: Files that were successfully updated from backend
- **Skipped files**: Files with user modifications that were preserved
- **Unchanged files**: Files that didn't require updates
- **Last sync time**: Timestamp of the most recent sync operation

## Configuration

- **API Key**: Stored securely in system keyring
- **Base URL**: Configurable backend endpoint
- **Project Directories**: Mapped to local file system paths

## Building

```bash
go build -o codeUploader
```

## Usage

1. Launch the application
2. Enter your API key when prompted
3. Select a project from the list
4. Choose a local directory for the project
5. Click "Sync Code" to synchronize
6. View detailed statistics in the UI
