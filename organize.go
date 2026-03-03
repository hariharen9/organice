package main

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Define categories and their file extensions
var categories = map[string][]string{
	"Applications, Installers & Archives": {".dmg", ".zip", ".tar", ".gz", ".tgz", ".app", ".exe", ".deb", ".jar", ".bin"},
	"PDF Documents":                       {".pdf"},
	"Word Documents":                      {".docx", ".doc"},
	"Excel & CSV Files":                   {".xlsx", ".xls", ".csv"},
	"Images":                              {".png", ".jpg", ".jpeg", ".webp", ".gif"},
	"Videos":                              {".mp4", ".mov", ".avi"},
	"Web, Code, Config & Other Data":      {".html", ".py", ".sh", ".go", ".json", ".md", ".txt", ".ics", ".pptx"},
}

const dirCategory = "Directories"
const otherCategory = "Other Files"

func main() {
	// Get the current working directory
	targetDir, err := os.Getwd()
	if err != nil {
		fmt.Println("Error getting current directory:", err)
		return
	}

	fmt.Printf("Analyzing directory: %s\n\n", targetDir)

	entries, err := os.ReadDir(targetDir)
	if err != nil {
		fmt.Println("Error reading directory:", err)
		return
	}

	// Maps to hold file paths
	categorizedFiles := make(map[string][]string)

	// Build the list of category names we will generate
	var categoryNames []string
	for cat := range categories {
		categoryNames = append(categoryNames, cat)
	}
	categoryNames = append(categoryNames, dirCategory, otherCategory)

	// 1. Categorize
	for _, entry := range entries {
		name := entry.Name()

		// Skip hidden system files (like .DS_Store)
		if strings.HasPrefix(name, ".") {
			continue
		}

		// Skip already created category folders to prevent infinite loops
		if isCategoryFolder(name, categoryNames) {
			continue
		}

		// Skip the script itself
		if name == "organize.go" || name == "organize" {
			continue
		}

		if entry.IsDir() {
			// Smart Skipper: Check if it already exists in the destination
			dst := filepath.Join(targetDir, dirCategory, name)
			if _, err := os.Stat(dst); os.IsNotExist(err) {
				categorizedFiles[dirCategory] = append(categorizedFiles[dirCategory], name)
			}
			continue
		}

		ext := strings.ToLower(filepath.Ext(name))
		matched := false
		for cat, exts := range categories {
			if contains(exts, ext) {
				// Smart Skipper: Check if it already exists in the destination
				dst := filepath.Join(targetDir, cat, name)
				if _, err := os.Stat(dst); os.IsNotExist(err) {
					categorizedFiles[cat] = append(categorizedFiles[cat], name)
				}
				matched = true
				break
			}
		}

		if !matched {
			// Smart Skipper: Check if it already exists in the destination
			dst := filepath.Join(targetDir, otherCategory, name)
			if _, err := os.Stat(dst); os.IsNotExist(err) {
				categorizedFiles[otherCategory] = append(categorizedFiles[otherCategory], name)
			}
		}
	}

	// 2. Print Detailed Report
	totalItems := 0
	for _, cat := range categoryNames {
		items := categorizedFiles[cat]
		if len(items) > 0 {
			fmt.Printf("### %s (%d items)\n", cat, len(items))
			for _, item := range items {
				fmt.Printf("- %s\n", item)
			}
			fmt.Println()
			totalItems += len(items)
		}
	}

	if totalItems == 0 {
		fmt.Println("No files to organize. Exiting.")
		return
	}

	// 3. Ask for confirmation to copy
	if !askConfirmation(fmt.Sprintf("Found %d items to organize. Do you want to proceed with copying them into category folders?", totalItems)) {
		fmt.Println("Operation cancelled.")
		return
	}

	// 4. Copy files
	fmt.Println("\nCopying files...")
	for cat, items := range categorizedFiles {
		if len(items) == 0 {
			continue
		}
		catPath := filepath.Join(targetDir, cat)
		os.MkdirAll(catPath, 0755)

		for _, item := range items {
			src := filepath.Join(targetDir, item)
			dst := filepath.Join(catPath, item)
			err := copyItem(src, dst)
			if err != nil {
				fmt.Printf("Failed to copy %s: %v\n", item, err)
			}
		}
	}

	// 5. Verification
	fmt.Println("\nVerifying copies...")
	verifiedCount := 0
	for cat, items := range categorizedFiles {
		for _, item := range items {
			dst := filepath.Join(targetDir, cat, item)
			if _, err := os.Stat(dst); err == nil {
				verifiedCount++
			}
		}
	}
	if verifiedCount == totalItems {
		fmt.Println("SUCCESS! All items were successfully verified in the new folders.")
	} else {
		fmt.Printf("WARNING: Only verified %d out of %d items.\n", verifiedCount, totalItems)
	}

	// 6. Size calculation
	fmt.Println("\nCalculating sizes...")
	totalNewSize := int64(0)
	totalOldSize := int64(0)

	fmt.Println("### Sizes of New Category Folders:")
	for _, cat := range categoryNames {
		catPath := filepath.Join(targetDir, cat)
		if _, err := os.Stat(catPath); err == nil {
			size := getDirSize(catPath)
			totalNewSize += size
			fmt.Printf("- %s: %s\n", cat, formatSize(size))
		}
	}
	
	for _, items := range categorizedFiles {
		for _, item := range items {
			src := filepath.Join(targetDir, item)
			totalOldSize += getDirSize(src) // getDirSize works for files too
		}
	}

	fmt.Printf("\nTotal Size of New Folders: %s\n", formatSize(totalNewSize))
	fmt.Printf("Total Size of Original Uncategorized Items: %s\n", formatSize(totalOldSize))

	// 7. Ask for confirmation to delete
	if askConfirmation("\nEverything has been backed up. Do you want to DELETE the original unstructured files and folders from the root directory?") {
		fmt.Println("Deleting original files...")
		for _, items := range categorizedFiles {
			for _, item := range items {
				src := filepath.Join(targetDir, item)
				os.RemoveAll(src)
			}
		}
		fmt.Println("Cleanup complete. Your Downloads folder is now perfectly organized!")
	} else {
		fmt.Println("Original files were kept. You now have duplicates in the root and in the category folders.")
	}
}

// --- Helper Functions ---

func contains(slice []string, val string) bool {
	for _, item := range slice {
		if item == val {
			return true
		}
	}
	return false
}

func isCategoryFolder(name string, categories []string) bool {
	return contains(categories, name)
}

func askConfirmation(prompt string) bool {
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Printf("%s [y/N]: ", prompt)
		response, err := reader.ReadString('\n')
		if err != nil {
			return false
		}
		response = strings.ToLower(strings.TrimSpace(response))
		if response == "y" || response == "yes" {
			return true
		} else if response == "n" || response == "no" || response == "" {
			return false
		}
	}
}

func copyItem(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}

	if info.IsDir() {
		return copyDir(src, dst)
	}
	return copyFile(src, dst)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}

func copyDir(src, dst string) error {
	err := os.MkdirAll(dst, 0755)
	if err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())

		if entry.IsDir() {
			err = copyDir(srcPath, dstPath)
			if err != nil {
				return err
			}
		} else {
			err = copyFile(srcPath, dstPath)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func getDirSize(path string) int64 {
	var size int64
	filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			info, err := d.Info()
			if err == nil {
				size += info.Size()
			}
		}
		return nil
	})
	return size
}

func formatSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
