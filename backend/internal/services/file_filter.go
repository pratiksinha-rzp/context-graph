package services

import (
	"path"
	"strings"

	"github.com/pratiksinha-rzp/context-graph/internal/connectors/github"
)

var allowedExtensions = map[string]bool{
	".go":   true,
	".sql":  true,
	".md":   true,
	".ts":   true,
	".tsx":  true,
	".js":   true,
	".jsx":  true,
	".css":  true,
	".json": true,
	".mjs":  true,
}

var excludedFiles = map[string]bool{
	"go.sum":            true,
	"package-lock.json": true,
	"pnpm-lock.yaml":    true,
	"yarn.lock":         true,
}

var excludedDirectories = []string{
	"node_modules/",
	".next/",
	"dist/",
	"build/",
	"vendor/",
	".git/",
}

func IsEligibleFile(item github.TreeItem) bool {
	if item.Type != "blob" {
		return false
	}

	filePath := strings.ToLower(item.Path)
	fileName := path.Base(filePath)
	ext := path.Ext(fileName)

	if excludedFiles[fileName] {
		return false
	}

	for _, dir := range excludedDirectories {
		if strings.Contains(filePath, dir) {
			return false
		}
	}

	return allowedExtensions[ext]
}
