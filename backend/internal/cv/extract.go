// Package cv extracts plain text from candidate CV files.
package cv

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

// MaxFileSize is the upload ceiling (10 MB).
const MaxFileSize = 10 << 20

// AllowedExtensions lists supported CV formats.
var AllowedExtensions = map[string]string{
	".pdf":  "application/pdf",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".txt":  "text/plain",
}

// ErrUnsupported is returned for file types outside AllowedExtensions.
var ErrUnsupported = errors.New("unsupported CV format")

// Extraction is the outcome of reading a CV.
type Extraction struct {
	Text   string
	Pages  int
	Format string
	Bytes  int64
}

// DetectExtension resolves the extension from the filename, then magic bytes.
func DetectExtension(filename string, data []byte) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if _, ok := AllowedExtensions[ext]; ok {
		return ext
	}
	switch {
	case len(data) >= 4 && bytes.HasPrefix(data, []byte("%PDF")):
		return ".pdf"
	case len(data) >= 4 && bytes.HasPrefix(data, []byte("PK\x03\x04")):
		return ".docx"
	}
	// Last resort: treat UTF-8 text as .txt.
	if len(data) > 0 && utf8.Valid(data) {
		return ".txt"
	}
	return ext
}

// Extract reads text from a PDF, DOCX or TXT payload.
func Extract(filename string, data []byte) (Extraction, error) {
	if int64(len(data)) > MaxFileSize {
		return Extraction{}, fmt.Errorf("file exceeds %d bytes", MaxFileSize)
	}
	ext := DetectExtension(filename, data)
	if _, ok := AllowedExtensions[ext]; !ok {
		return Extraction{}, ErrUnsupported
	}

	switch ext {
	case ".pdf":
		text, pages, err := extractPDF(data)
		if err != nil {
			return Extraction{Format: ext, Bytes: int64(len(data))}, err
		}
		return Extraction{Text: Clean(text), Pages: pages, Format: ext, Bytes: int64(len(data))}, nil
	case ".docx":
		text, err := extractDOCX(data)
		if err != nil {
			return Extraction{Format: ext, Bytes: int64(len(data))}, err
		}
		return Extraction{Text: Clean(text), Format: ext, Bytes: int64(len(data))}, nil
	default:
		return Extraction{Text: Clean(string(data)), Format: ".txt", Bytes: int64(len(data))}, nil
	}
}

func extractPDF(data []byte) (string, int, error) {
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", 0, fmt.Errorf("open pdf: %w", err)
	}
	pages := reader.NumPage()
	var b strings.Builder
	for i := 1; i <= pages; i++ {
		page := reader.Page(i)
		if page.V.IsNull() {
			continue
		}
		text, err := page.GetPlainText(nil)
		if err != nil {
			// A single broken page should not discard the rest of the CV.
			continue
		}
		b.WriteString(text)
		b.WriteString("\n")
	}
	if strings.TrimSpace(b.String()) == "" {
		return "", pages, errors.New("no extractable text in PDF (scanned image?)")
	}
	return b.String(), pages, nil
}

var (
	docxParagraph = regexp.MustCompile(`(?i)</w:p>`)
	docxTab       = regexp.MustCompile(`(?i)<w:tab\s*/>`)
	docxBreak     = regexp.MustCompile(`(?i)<w:br\s*/>`)
	docxTag       = regexp.MustCompile(`<[^>]+>`)
	multiNewline  = regexp.MustCompile(`\n{3,}`)
)

func extractDOCX(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("open docx: %w", err)
	}
	var doc io.ReadCloser
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			doc, err = f.Open()
			if err != nil {
				return "", err
			}
			break
		}
	}
	if doc == nil {
		return "", errors.New("docx is missing word/document.xml")
	}
	defer doc.Close()

	raw, err := io.ReadAll(io.LimitReader(doc, MaxFileSize))
	if err != nil {
		return "", err
	}
	raw = docxParagraph.ReplaceAll(raw, []byte("\n"))
	raw = docxTab.ReplaceAll(raw, []byte("\t"))
	raw = docxBreak.ReplaceAll(raw, []byte("\n"))
	text := docxTag.ReplaceAllString(string(raw), "")
	text = html.UnescapeString(text)
	// XML character references handled by UnescapeString; drop remaining entities.
	text = strings.ReplaceAll(text, "&amp;", "&")
	if strings.TrimSpace(text) == "" {
		return "", errors.New("no extractable text in DOCX")
	}
	return text, nil
}

// Clean normalises whitespace while keeping paragraph structure.
func Clean(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\u0000", "")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			out = append(out, "")
			continue
		}
		out = append(out, line)
	}
	joined := strings.Join(out, "\n")
	joined = multiNewline.ReplaceAllString(joined, "\n\n")
	return strings.TrimSpace(joined)
}

// SafeFilename strips path traversal and unsafe characters.
func SafeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "cv"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := b.String()
	if len(out) > 120 {
		out = out[:120]
	}
	return out
}

// SaveOriginal persists the uploaded bytes under dir without trusting the filename.
// It returns the absolute path, or "" when persistence is disabled.
func SaveOriginal(dir, applicationID, filename string, data []byte) (string, error) {
	if dir == "" {
		return "", nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	safe := SafeFilename(filename)
	ext := filepath.Ext(safe)
	base := strings.TrimSuffix(filepath.Base(safe), ext)
	if len(base) > 40 {
		base = base[:40]
	}
	path := filepath.Join(dir, applicationID+"_"+base+ext)
	if err := os.WriteFile(path, data, 0o640); err != nil {
		return "", err
	}
	abs, _ := filepath.Abs(path)
	return abs, nil
}

// ErrOriginalNotFound reports that no saved upload exists on disk for the application.
var ErrOriginalNotFound = errors.New("original cv file not found")

// FindOriginal locates a saved CV upload for applicationID under dir.
func FindOriginal(dir, applicationID string) (filePath, filename, contentType string, err error) {
	if dir == "" || applicationID == "" || strings.ContainsAny(applicationID, `/\`) || strings.Contains(applicationID, "..") {
		return "", "", "", ErrOriginalNotFound
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", "", ErrOriginalNotFound
		}
		return "", "", "", err
	}
	prefix := applicationID + "_"
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		ctype := AllowedExtensions[ext]
		if ctype == "" {
			ctype = "application/octet-stream"
		}
		dlName := strings.TrimPrefix(name, prefix)
		if dlName == "" || dlName == ext {
			dlName = applicationID + "_cv" + ext
		}
		return filepath.Join(dir, name), dlName, ctype, nil
	}
	return "", "", "", ErrOriginalNotFound
}

// XMLName is used only to keep encoding/xml imported for future DOCX metadata.
type XMLName struct {
	XMLName xml.Name
}
