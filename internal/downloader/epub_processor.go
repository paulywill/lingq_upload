package downloader

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// EpubProcessor handles EPUB chapter splitting using ebook-convert (Calibre).
// It converts single-file EPUBs into properly chaptered EPUBs by doing a
// roundtrip conversion through plain text, which triggers Calibre's automatic
// chapter detection.
type EpubProcessor struct {
	EbookConvertPath string // Path to ebook-convert binary (default: "ebook-convert")
}

// NewEpubProcessor creates an EpubProcessor with default settings.
func NewEpubProcessor() *EpubProcessor {
	return &EpubProcessor{
		EbookConvertPath: "ebook-convert",
	}
}

// EpubProcessResult captures the result of EPUB processing.
type EpubProcessResult struct {
	Processed     bool   // Whether any processing was performed
	OriginalFile  string // Path to the original EPUB file
	ProcessedFile string // Path to the processed EPUB file (usually same as original)
	TempTxtFile   string // Path to temporary TXT file used in conversion
}

// Process performs EPUB chapter splitting if needed.
// It converts EPUB -> TXT -> EPUB to trigger automatic chapter detection.
//
// The process:
// 1. Find EPUB file in output directory
// 2. Convert EPUB to TXT (extracts plain text)
// 3. Convert TXT back to EPUB (auto-detects chapters like "CHAPTER ONE", "第一章", etc.)
// 4. Replace original EPUB with the split version
//
// Returns:
//   - EpubProcessResult with details about what was processed
//   - error if processing failed (strict mode - ebook-convert must be available)
func (p *EpubProcessor) Process(ctx context.Context, outputDir string) (*EpubProcessResult, error) {
	result := &EpubProcessResult{}

	// Step 1: Find EPUB file in the output directory
	epubPath, err := findEpubFile(outputDir)
	if err != nil {
		return nil, fmt.Errorf("find EPUB file: %w", err)
	}
	result.OriginalFile = epubPath

	// Step 2: Generate temporary file paths
	timestamp := time.Now().Unix()
	tmpTxt := filepath.Join(outputDir, fmt.Sprintf("tmp_%d.txt", timestamp))
	tmpEpub := filepath.Join(outputDir, fmt.Sprintf("tmp_%d.epub", timestamp))
	result.TempTxtFile = tmpTxt

	// Ensure cleanup of temporary files
	defer func() {
		os.Remove(tmpTxt)
		os.Remove(tmpEpub)
	}()

	log.Printf("Processing EPUB: %s", filepath.Base(epubPath))

	// Step 3: EPUB -> TXT conversion
	log.Printf("Step 1/2: Converting EPUB to TXT...")
	if err := p.convertEpubToTxt(ctx, epubPath, tmpTxt); err != nil {
		return nil, err
	}

	// Step 4: TXT -> EPUB conversion (automatic chapter detection)
	log.Printf("Step 2/2: Converting TXT back to EPUB with chapter splitting...")
	if err := p.convertTxtToEpub(ctx, tmpTxt, tmpEpub); err != nil {
		return nil, err
	}

	// Step 5: Replace original EPUB with processed version
	if err := os.Rename(tmpEpub, epubPath); err != nil {
		return nil, fmt.Errorf("replace original EPUB: %w", err)
	}

	result.Processed = true
	result.ProcessedFile = epubPath
	log.Printf("EPUB processing completed successfully")

	return result, nil
}

// convertEpubToTxt converts an EPUB file to plain text.
func (p *EpubProcessor) convertEpubToTxt(ctx context.Context, epubPath, txtPath string) error {
	// Build command: ebook-convert input.epub output.txt --max-line-length=999999
	cmd := exec.CommandContext(ctx, p.EbookConvertPath,
		epubPath,
		txtPath,
		"--max-line-length=999999",
	)

	// Capture output for error reporting
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Check if ebook-convert is not found
		if isCommandNotFound(err) {
			return fmt.Errorf(
				"ebook-convert not found in PATH\n\n" +
					"━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n" +
					"EPUB chapter splitting requires Calibre to be installed.\n\n" +
					"Installation instructions:\n" +
					"  macOS:        brew install calibre\n" +
					"  Ubuntu/Debian: sudo apt-get install calibre\n" +
					"  NixOS:        nix-env -iA nixpkgs.calibre\n\n" +
					"After installation, verify with:\n" +
					"  ebook-convert --version\n" +
					"━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━",
			)
		}

		return fmt.Errorf("ebook-convert EPUB->TXT failed: %w\n\nOutput:\n%s", err, string(output))
	}

	return nil
}

// convertTxtToEpub converts a plain text file back to EPUB with automatic chapter detection.
func (p *EpubProcessor) convertTxtToEpub(ctx context.Context, txtPath, epubPath string) error {
	// Build command: ebook-convert input.txt output.epub
	// Calibre will automatically detect chapter markers like "CHAPTER ONE", "第一章", etc.
	cmd := exec.CommandContext(ctx, p.EbookConvertPath,
		txtPath,
		epubPath,
	)

	// Capture output for logging and error reporting
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ebook-convert TXT->EPUB failed: %w\n\nOutput:\n%s", err, string(output))
	}

	// Log chapter detection info (if present in output)
	outputStr := string(output)
	if strings.Contains(outputStr, "Detected chapter") {
		lines := strings.Split(outputStr, "\n")
		for _, line := range lines {
			if strings.Contains(line, "Detected chapter") || strings.Contains(line, "Auto generated TOC") {
				log.Printf("  %s", strings.TrimSpace(line))
			}
		}
	}

	return nil
}

// findEpubFile finds an EPUB file in the given directory.
// Returns the first .epub file found (case-insensitive).
func findEpubFile(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("read directory: %w", err)
	}

	var epubFiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasSuffix(strings.ToLower(entry.Name()), ".epub") {
			epubFiles = append(epubFiles, filepath.Join(dir, entry.Name()))
		}
	}

	if len(epubFiles) == 0 {
		return "", fmt.Errorf("no EPUB file found in %s", dir)
	}

	if len(epubFiles) > 1 {
		log.Printf("Warning: Multiple EPUB files found, using first: %s", filepath.Base(epubFiles[0]))
	}

	return epubFiles[0], nil
}

// isCommandNotFound checks if an error is due to a command not being found.
func isCommandNotFound(err error) bool {
	if err == nil {
		return false
	}
	// Check for exec.Error which indicates command not found
	if execErr, ok := err.(*exec.Error); ok {
		return execErr.Err == exec.ErrNotFound
	}
	// Check for common error messages indicating command not found
	errStr := err.Error()
	return strings.Contains(errStr, "executable file not found") ||
		strings.Contains(errStr, "no such file or directory")
}
