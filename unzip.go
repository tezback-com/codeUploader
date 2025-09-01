package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func unzip(srcZip string, destDir string) error {
	fmt.Println("🟡 unzip started, destDir:", destDir)

	r, err := zip.OpenReader(srcZip)
	if err != nil {
		return fmt.Errorf("failed to open zip: %w", err)
	}
	defer r.Close()

	if len(r.File) == 0 {
		return fmt.Errorf("zip archive is empty")
	}

	// Detect root folder
	rootPrefix := commonRootPrefix(r.File)
	if rootPrefix != "" {
		fmt.Println("🟡 Detected common root folder:", rootPrefix)
	}

	for _, f := range r.File {
		originalName := f.Name
		fmt.Println("📄 Processing entry:", originalName)

		cleanName := strings.TrimPrefix(originalName, rootPrefix)
		if cleanName == "" {
			fmt.Println("⚠️ Skipping root folder itself")
			continue
		}

		targetPath := filepath.Join(destDir, filepath.FromSlash(cleanName))
		fmt.Println("📄 Will extract to:", targetPath)

		if !strings.HasPrefix(filepath.Clean(targetPath), filepath.Clean(destDir)+string(os.PathSeparator)) {
			return fmt.Errorf("illegal file path: %s", targetPath)
		}

		// If it's a directory
		if f.FileInfo().IsDir() {
			fmt.Println("📁 Creating directory:", targetPath)
			err := os.MkdirAll(targetPath, os.ModePerm)
			if err != nil {
				return fmt.Errorf("failed to create directory: %w", err)
			}
			continue
		}

		// If it is a nested .zip file inside
		if strings.HasSuffix(strings.ToLower(f.Name), ".zip") {
			fmt.Println("📦 Detected inner zip file:", f.Name)

			rc, err := f.Open()
			if err != nil {
				return fmt.Errorf("failed to open inner zip: %w", err)
			}
			defer rc.Close()

			var buf bytes.Buffer
			_, err = io.Copy(&buf, rc)
			if err != nil {
				return fmt.Errorf("failed to read inner zip: %w", err)
			}

			err = unzipBytes(buf.Bytes(), destDir)
			if err != nil {
				return fmt.Errorf("failed to unzip inner zip: %w", err)
			}
			continue
		}

		// Otherwise normal file
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("failed to open file in zip: %w", err)
		}
		defer rc.Close()

		data, err := io.ReadAll(rc)
		if err != nil {
			return fmt.Errorf("failed to read file in zip: %w", err)
		}

		// Special handling for .go files
		if strings.HasSuffix(strings.ToLower(targetPath), ".go") {
			err = processGoFile(targetPath, data)
			if err != nil {
				return fmt.Errorf("failed to process go file: %w", err)
			}
			continue
		}

		// Special handling for non-Go files with line-by-line merge
		err = processNonGoFile(targetPath, data)
		if err != nil {
			return fmt.Errorf("failed to process non-go file: %w", err)
		}
		continue

		// Normal file save
		err = os.MkdirAll(filepath.Dir(targetPath), os.ModePerm)
		if err != nil {
			return fmt.Errorf("failed to create parent directory: %w", err)
		}

		// Before creating file, check if target path is a directory
		if stat, err := os.Stat(targetPath); err == nil && stat.IsDir() {
			fmt.Println("⚠️ Target path is directory, skip writing file:", targetPath)
			continue // Do not write file if it's a directory
		}

		// Now safe to write the file
		err = os.WriteFile(targetPath, data, 0644)
		if err != nil {
			return fmt.Errorf("failed to write file: %w", err)
		}

		fmt.Println("✅ Extracted:", targetPath)
	}

	fmt.Println("🎉 unzip finished successfully")
	return nil
}

func unzipBytes(data []byte, destDir string) error {
	fmt.Println("🟣 unzipBytes started, destDir:", destDir)

	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("failed to open nested zip: %w", err)
	}

	if len(reader.File) == 0 {
		return fmt.Errorf("nested zip archive is empty")
	}

	// firstEntry := reader.File[0].Name
	// rootPrefix := ""
	// if idx := strings.Index(firstEntry, "/"); idx != -1 {
	// 	rootPrefix = firstEntry[:idx+1]
	// 	fmt.Println("🟣 Detected nested root folder:", rootPrefix)
	// }
	rootPrefix := commonRootPrefix(reader.File) // or reader.File in unzipBytes
	if rootPrefix != "" {
		fmt.Println("🟣 Detected nested root folder:", rootPrefix)
	}

	for _, f := range reader.File {
		originalName := f.Name
		fmt.Println("🧩 Processing nested entry:", originalName)

		cleanName := strings.TrimPrefix(originalName, rootPrefix)
		if cleanName == "" {
			fmt.Println("⚠️ Skipping nested root folder itself")
			continue
		}

		targetPath := filepath.Join(destDir, filepath.FromSlash(cleanName))
		fmt.Println("🧩 Will extract nested to:", targetPath)

		if !strings.HasPrefix(filepath.Clean(targetPath), filepath.Clean(destDir)+string(os.PathSeparator)) {
			return fmt.Errorf("illegal nested file path: %s", targetPath)
		}

		if f.FileInfo().IsDir() {
			// If it's a directory — create it
			fmt.Println("📁 Creating directory:", targetPath)
			err := os.MkdirAll(targetPath, os.ModePerm)
			if err != nil {
				return fmt.Errorf("failed to create nested dir: %w", err)
			}
			continue // Important! Do not try to open dir as file
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("failed to open nested file: %w", err)
		}
		defer rc.Close()

		data, err := io.ReadAll(rc)
		if err != nil {
			return fmt.Errorf("failed to read nested file: %w", err)
		}

		err = os.MkdirAll(filepath.Dir(targetPath), os.ModePerm)
		if err != nil {
			return fmt.Errorf("failed to create nested parent dir: %w", err)
		}

		if strings.HasSuffix(strings.ToLower(targetPath), ".go") {
			err = processGoFile(targetPath, data)
			if err != nil {
				return fmt.Errorf("failed to process nested go file: %w", err)
			}
		} else {
			err = processNonGoFile(targetPath, data)
			if err != nil {
				return fmt.Errorf("failed to process nested non-go file: %w", err)
			}
		}
	}

	fmt.Println("🎉 unzipBytes finished successfully")
	return nil
}

func commonRootPrefix(files []*zip.File) string {
	if len(files) == 0 {
		return ""
	}

	var prefix string
	for _, f := range files {
		parts := strings.SplitN(f.Name, "/", 2)
		if len(parts) < 2 {
			return "" // File is at the root
		}
		if prefix == "" {
			prefix = parts[0]
		} else if prefix != parts[0] {
			return "" // Different top-level folder found
		}
	}
	return prefix + "/"
}
