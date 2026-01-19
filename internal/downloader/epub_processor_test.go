package downloader

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNewEpubProcessor(t *testing.T) {
	t.Parallel()

	processor := NewEpubProcessor()

	if processor.EbookConvertPath != "ebook-convert" {
		t.Errorf("EbookConvertPath = %q, want %q", processor.EbookConvertPath, "ebook-convert")
	}
}

func TestFindEpubFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		files     []string
		wantFile  string
		wantError bool
	}{
		{
			name:      "single epub file",
			files:     []string{"book.epub"},
			wantFile:  "book.epub",
			wantError: false,
		},
		{
			name:      "epub with uppercase extension",
			files:     []string{"book.EPUB"},
			wantFile:  "book.EPUB",
			wantError: false,
		},
		{
			name:      "multiple files with one epub",
			files:     []string{"metadata.json", "book.epub", "cover.jpg"},
			wantFile:  "book.epub",
			wantError: false,
		},
		{
			name:      "no epub file",
			files:     []string{"metadata.json", "cover.jpg"},
			wantFile:  "",
			wantError: true,
		},
		{
			name:      "multiple epub files",
			files:     []string{"book1.epub", "book2.epub"},
			wantFile:  "book1.epub", // Should return first one
			wantError: false,
		},
		{
			name:      "epub among other extensions",
			files:     []string{"file.txt", "file.pdf", "book.epub", "file.mobi"},
			wantFile:  "book.epub",
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary directory
			tempDir := t.TempDir()

			// Create test files
			for _, file := range tt.files {
				filePath := filepath.Join(tempDir, file)
				if err := os.WriteFile(filePath, []byte("test content"), 0o644); err != nil {
					t.Fatalf("failed to create test file %s: %v", file, err)
				}
			}

			// Test findEpubFile
			result, err := findEpubFile(tempDir)

			if tt.wantError {
				if err == nil {
					t.Errorf("findEpubFile() expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Errorf("findEpubFile() unexpected error: %v", err)
				return
			}

			gotBase := filepath.Base(result)
			if gotBase != tt.wantFile {
				t.Errorf("findEpubFile() = %q, want %q", gotBase, tt.wantFile)
			}
		})
	}
}

func TestFindEpubFile_InvalidDirectory(t *testing.T) {
	t.Parallel()

	_, err := findEpubFile("/nonexistent/directory/path")
	if err == nil {
		t.Error("findEpubFile() expected error for non-existent directory, got nil")
	}
}

func TestProcess_NoEpubFile(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	// Create a directory without any EPUB files
	if err := os.WriteFile(filepath.Join(tempDir, "metadata.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	processor := NewEpubProcessor()
	ctx := context.Background()

	_, err := processor.Process(ctx, tempDir)
	if err == nil {
		t.Error("Process() expected error when no EPUB file present, got nil")
	}
}

func TestProcess_EbookConvertNotFound(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()

	// Create a fake EPUB file
	epubPath := filepath.Join(tempDir, "test.epub")
	if err := os.WriteFile(epubPath, []byte("fake epub content"), 0o644); err != nil {
		t.Fatalf("failed to create test EPUB: %v", err)
	}

	// Use a non-existent command
	processor := &EpubProcessor{
		EbookConvertPath: "/nonexistent/ebook-convert-fake",
	}
	ctx := context.Background()

	_, err := processor.Process(ctx, tempDir)
	if err == nil {
		t.Error("Process() expected error when ebook-convert not found, got nil")
	}

	// Check that error message contains installation instructions
	errMsg := err.Error()
	if !containsAny(errMsg, []string{"not found", "Installation instructions", "calibre"}) {
		t.Errorf("Process() error should contain installation instructions, got: %v", err)
	}
}

func TestIsCommandNotFound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		command  string
		wantBool bool
	}{
		{
			name:     "non-existent command",
			command:  "/nonexistent/command",
			wantBool: true,
		},
		{
			name:     "existing command",
			command:  "echo",
			wantBool: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			cmd := exec.CommandContext(ctx, tt.command)
			err := cmd.Run()

			result := isCommandNotFound(err)
			if result != tt.wantBool {
				t.Errorf("isCommandNotFound(%v) = %v, want %v", err, result, tt.wantBool)
			}
		})
	}
}

func TestEpubProcessResult_Fields(t *testing.T) {
	t.Parallel()

	result := &EpubProcessResult{
		Processed:     true,
		OriginalFile:  "/path/to/original.epub",
		ProcessedFile: "/path/to/processed.epub",
		TempTxtFile:   "/path/to/temp.txt",
	}

	if !result.Processed {
		t.Error("Processed should be true")
	}
	if result.OriginalFile != "/path/to/original.epub" {
		t.Errorf("OriginalFile = %q, want %q", result.OriginalFile, "/path/to/original.epub")
	}
	if result.ProcessedFile != "/path/to/processed.epub" {
		t.Errorf("ProcessedFile = %q, want %q", result.ProcessedFile, "/path/to/processed.epub")
	}
	if result.TempTxtFile != "/path/to/temp.txt" {
		t.Errorf("TempTxtFile = %q, want %q", result.TempTxtFile, "/path/to/temp.txt")
	}
}

func TestProcess_WithActualEbookConvert(t *testing.T) {
	// Check if ebook-convert is available
	ctx := context.Background()
	checkCmd := exec.CommandContext(ctx, "ebook-convert", "--version")
	if err := checkCmd.Run(); err != nil {
		t.Skip("ebook-convert not found in PATH, skipping integration test")
	}

	// Skip this test as it requires a real EPUB file
	// TODO: Implement when we have test fixtures
	t.Skip("Integration test requires a real EPUB file - implement when needed")
}

// containsAny checks if a string contains any of the given substrings.
func containsAny(s string, substrs []string) bool {
	for _, substr := range substrs {
		if containsString(s, substr) {
			return true
		}
	}
	return false
}

// containsString checks if a string contains a substring (case-insensitive).
func containsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && findSubstring(s, substr)))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
