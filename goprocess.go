package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var hashCurrent map[string]map[string]string
var hashHistory map[string]map[string]string

var preservedImports *ast.GenDecl

var updatedFiles int
var skippedFiles int
var unchangedFiles int

// Global variables to track detailed changes
var updatedFileDetails []FileChangeDetail
var skippedFileDetails []FileChangeDetail

func normalize(s string) string {
	var builder strings.Builder
	for _, r := range s {
		if r != ' ' && r != '\t' && r != '\n' && r != '\r' {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func hashString(s string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))
}

func parseGoFile(data []byte) (map[string]string, error) {
	result := make(map[string]string)
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, "", data, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	normalizeAST(node)

	for _, decl := range node.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			var buf bytes.Buffer
			err := format.Node(&buf, fset, d)
			if err == nil {
				code := normalize(buf.String())
				result[d.Name.Name] = hashString(code)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					var buf bytes.Buffer
					err := format.Node(&buf, fset, s)
					if err == nil {
						code := normalize(buf.String())
						result[s.Name.Name] = hashString(code)
					}
				case *ast.ValueSpec:
					for _, name := range s.Names {
						var buf bytes.Buffer
						err := format.Node(&buf, fset, name)
						if err == nil {
							code := normalize(buf.String())
							result[name.Name] = hashString(code)
						}
					}
				}
			}
		}
	}
	return result, nil
}

func normalizeAST(node ast.Node) {
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.GenDecl:
			if x.Tok == token.IMPORT {
				sort.SliceStable(x.Specs, func(i, j int) bool {
					return specName(x.Specs[i]) < specName(x.Specs[j])
				})
			}
		case *ast.TypeSpec:
			if structType, ok := x.Type.(*ast.StructType); ok {
				sort.SliceStable(structType.Fields.List, func(i, j int) bool {
					return fieldName(structType.Fields.List[i]) < fieldName(structType.Fields.List[j])
				})
			}
		}
		return true
	})
}

func specName(s ast.Spec) string {
	if is, ok := s.(*ast.ImportSpec); ok && is.Path != nil {
		return is.Path.Value
	}
	return ""
}

func fieldName(f *ast.Field) string {
	if len(f.Names) > 0 {
		return f.Names[0].Name
	}
	return ""
}

func processGoFile(targetPath string, backendData []byte) error {
	fmt.Printf("🔍 Debug: Processing file: %s\n", targetPath)
	isNewFile := !fileExists(targetPath)
	fmt.Printf("🔍 Debug: isNewFile = %v, isFirstSync = %v\n", isNewFile, isFirstSync)

	if isFirstSync || isNewFile {
		err := os.MkdirAll(filepath.Dir(targetPath), os.ModePerm)
		if err != nil {
			return fmt.Errorf("failed to create dir: %w", err)
		}
		err = os.WriteFile(targetPath, backendData, 0644)
		if err != nil {
			return fmt.Errorf("failed to write new file: %w", err)
		}
		newHashes, _ := parseGoFile(backendData)
		hashCurrent[targetPath] = newHashes
		hashHistory[targetPath] = newHashes
		fmt.Println("✅ First sync: wrote backend file:", targetPath)
		updatedFiles++

		// Add to updated details
		updatedFileDetails = append(updatedFileDetails, FileChangeDetail{
			FilePath:   targetPath,
			ChangeType: "updated",
			Details:    []string{"New file created"},
		})
		return nil
	}

	fset := token.NewFileSet()
	backendAST, err := parser.ParseFile(fset, "backend.go", backendData, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("failed to parse backend file: %w", err)
	}
	backendHashes, _ := parseGoFile(backendData)

	localData, err := os.ReadFile(targetPath)
	if err != nil {
		return fmt.Errorf("failed to read local file: %w", err)
	}
	fsetLocal := token.NewFileSet()
	localAST, err := parser.ParseFile(fsetLocal, targetPath, localData, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("failed to parse local file: %w", err)
	}

	localHashes := localDiskHashes[targetPath]
	if localHashes == nil {
		localHashes = map[string]string{}
	}
	if hashHistory[targetPath] == nil {
		hashHistory[targetPath] = map[string]string{}
	}

	localLines := strings.Split(string(localData), "\n")
	linesOut := make([]string, 0, len(localLines))

	declStartEnd := map[string][2]int{}
	commentLines := map[int]bool{}
	for _, comment := range localAST.Comments {
		for _, c := range comment.List {
			commentLines[fsetLocal.Position(c.Pos()).Line-1] = true
		}
	}

	for _, decl := range localAST.Decls {
		name := getDeclName(decl)
		if name == "" {
			continue
		}
		start := fsetLocal.Position(decl.Pos()).Line - 1
		end := fsetLocal.Position(decl.End()).Line
		// Include preceding comments
		for i := start - 1; i >= 0 && commentLines[i]; i-- {
			start = i
		}
		declStartEnd[name] = [2]int{start, end}
	}

	handled := map[string]bool{}
	updatedFunctions := []string{}
	skippedFunctions := []string{}

	for i := 0; i < len(localLines); {
		matched := false
		for name, span := range declStartEnd {
			if i == span[0] && !handled[name] {
				handled[name] = true

				if isUserModified(name, localHashes, hashHistory[targetPath]) {
					// 🔒 User modified this, preserve local version
					linesOut = append(linesOut, localLines[span[0]:span[1]]...)
					i = span[1]
					skippedFiles++
					skippedFunctions = append(skippedFunctions, name)
					fmt.Println("🔒 Preserved user-modified:", name)
					matched = true
					break
				}

				// Check if backend has this declaration
				backendHasDecl := false
				for _, decl := range backendAST.Decls {
					if getDeclName(decl) == name {
						backendHasDecl = true
						// Check if backend version is different from local
						if backendHashes[name] != localHashes[name] {
							// ✅ Backend version is different → replace from backend
							var buf bytes.Buffer
							if err := format.Node(&buf, fset, decl); err == nil {
								lines := strings.Split(buf.String(), "\n")
								linesOut = append(linesOut, lines...)
							}
							if hashCurrent[targetPath] == nil {
								hashCurrent[targetPath] = map[string]string{}
							}
							hashCurrent[targetPath][name] = backendHashes[name]
							hashHistory[targetPath][name] = backendHashes[name]
							updatedFiles++
							updatedFunctions = append(updatedFunctions, name)
							fmt.Println("✅ Updated:", name)
						} else {
							// ➖ Backend version is the same → keep local version
							linesOut = append(linesOut, localLines[span[0]:span[1]]...)
							if hashCurrent[targetPath] == nil {
								hashCurrent[targetPath] = map[string]string{}
							}
							hashCurrent[targetPath][name] = localHashes[name]
							unchangedFiles++
							fmt.Println("➖ Unchanged:", name)
						}
						break
					}
				}

				// If backend doesn't have this declaration, keep local version
				if !backendHasDecl {
					linesOut = append(linesOut, localLines[span[0]:span[1]]...)
					if hashCurrent[targetPath] == nil {
						hashCurrent[targetPath] = map[string]string{}
					}
					hashCurrent[targetPath][name] = localHashes[name]
					unchangedFiles++
					fmt.Println("➖ Unchanged (backend doesn't have):", name)
				}

				i = span[1]
				matched = true
				break
			}
		}
		if !matched {
			linesOut = append(linesOut, localLines[i])
			i++
		}
	}

	// Add new declarations from backend
	for _, decl := range backendAST.Decls {
		declName := getDeclName(decl)
		if declName == "" || handled[declName] {
			continue
		}

		// Check if local file has this declaration
		if localHashes[declName] != "" {
			// Local file has this declaration, check if it's the same
			if localHashes[declName] == backendHashes[declName] {
				// Same version, keep local
				unchangedFiles++
				fmt.Println("➖ Unchanged (new decl same as local):", declName)
			} else {
				// Different version, add from backend
				var buf bytes.Buffer
				if err := format.Node(&buf, fset, decl); err == nil {
					lines := strings.Split(buf.String(), "\n")
					linesOut = append(linesOut, lines...)
				}
				if hashCurrent[targetPath] == nil {
					hashCurrent[targetPath] = map[string]string{}
				}
				hashCurrent[targetPath][declName] = backendHashes[declName]
				hashHistory[targetPath][declName] = backendHashes[declName]
				updatedFiles++
				updatedFunctions = append(updatedFunctions, declName)
				fmt.Println("➕ Added new (different from local):", declName)
			}
		} else {
			// Local file doesn't have this declaration, add from backend
			var buf bytes.Buffer
			if err := format.Node(&buf, fset, decl); err == nil {
				lines := strings.Split(buf.String(), "\n")
				linesOut = append(linesOut, lines...)
			}
			if hashCurrent[targetPath] == nil {
				hashCurrent[targetPath] = map[string]string{}
			}
			hashCurrent[targetPath][declName] = backendHashes[declName]
			hashHistory[targetPath][declName] = backendHashes[declName]
			updatedFiles++
			updatedFunctions = append(updatedFunctions, declName)
			fmt.Println("➕ Added new:", declName)
		}
	}

	// Add file details to global tracking
	if len(updatedFunctions) > 0 {
		updatedFileDetails = append(updatedFileDetails, FileChangeDetail{
			FilePath:   targetPath,
			ChangeType: "updated",
			Details:    updatedFunctions,
		})
	}
	if len(skippedFunctions) > 0 {
		skippedFileDetails = append(skippedFileDetails, FileChangeDetail{
			FilePath:   targetPath,
			ChangeType: "skipped",
			Details:    skippedFunctions,
		})
	}

	return os.WriteFile(targetPath, []byte(strings.Join(linesOut, "\n")), 0644)
}

func processNonGoFile(targetPath string, backendData []byte) error {
	fmt.Printf("🔍 Debug: Processing non-Go file: %s\n", targetPath)
	isNewFile := !fileExists(targetPath)
	fmt.Printf("🔍 Debug: isNewFile = %v, isFirstSync = %v\n", isNewFile, isFirstSync)

	if isFirstSync || isNewFile {
		err := os.MkdirAll(filepath.Dir(targetPath), os.ModePerm)
		if err != nil {
			return fmt.Errorf("failed to create dir: %w", err)
		}
		err = os.WriteFile(targetPath, backendData, 0644)
		if err != nil {
			return fmt.Errorf("failed to write new file: %w", err)
		}
		fmt.Println("✅ First sync: wrote backend file:", targetPath)
		updatedFiles++

		// Add to updated details
		updatedFileDetails = append(updatedFileDetails, FileChangeDetail{
			FilePath:   targetPath,
			ChangeType: "updated",
			Details:    []string{"New file created"},
		})
		return nil
	}

	// Read local file
	localData, err := os.ReadFile(targetPath)
	if err != nil {
		return fmt.Errorf("failed to read local file: %w", err)
	}

	// Check if file was changed locally by comparing with history
	localHash := hashString(string(localData))
	historyHash := ""
	if hashHistory[targetPath] != nil {
		// Get the overall file hash from history
		if fileHash, exists := hashHistory[targetPath]["_file"]; exists {
			historyHash = fileHash
		}
	}

	// If file was changed locally (hash differs from history), preserve it
	if historyHash != "" && localHash != historyHash {
		fmt.Printf("🔒 Preserving local file (was changed locally): %s\n", targetPath)
		skippedFiles++

		// Add to skipped details
		skippedFileDetails = append(skippedFileDetails, FileChangeDetail{
			FilePath:   targetPath,
			ChangeType: "skipped",
			Details:    []string{"File preserved (was changed locally)"},
		})

		// Update hashes to current state
		if hashCurrent[targetPath] == nil {
			hashCurrent[targetPath] = make(map[string]string)
		}
		if hashHistory[targetPath] == nil {
			hashHistory[targetPath] = make(map[string]string)
		}

		// Store the current file hash
		hashCurrent[targetPath]["_file"] = localHash
		hashHistory[targetPath]["_file"] = localHash

		return nil // Don't write anything, keep local file as is
	} else {
		// File was not changed locally - replace with backend version
		fmt.Printf("✅ Replacing with backend version (not changed locally): %s\n", targetPath)
		updatedFiles++

		// Add to updated details
		updatedFileDetails = append(updatedFileDetails, FileChangeDetail{
			FilePath:   targetPath,
			ChangeType: "updated",
			Details:    []string{"File replaced with backend version"},
		})

		// Update hashes to backend state
		if hashCurrent[targetPath] == nil {
			hashCurrent[targetPath] = make(map[string]string)
		}
		if hashHistory[targetPath] == nil {
			hashHistory[targetPath] = make(map[string]string)
		}

		// Store the backend file hash
		backendHash := hashString(string(backendData))
		hashCurrent[targetPath]["_file"] = backendHash
		hashHistory[targetPath]["_file"] = backendHash

		// Write backend version
		return os.WriteFile(targetPath, backendData, 0644)
	}
}

func getDeclName(decl ast.Decl) string {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return d.Name.Name
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				return s.Name.Name
			case *ast.ValueSpec:
				if len(s.Names) > 0 {
					return s.Names[0].Name
				}
			}
		}
	}
	return ""
}

func isUserModified(name string, local, history map[string]string) bool {
	return local[name] != history[name]
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
