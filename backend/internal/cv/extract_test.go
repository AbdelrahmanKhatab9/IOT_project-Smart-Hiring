package cv

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildDOCX(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestDetectExtension(t *testing.T) {
	if ext := DetectExtension("resume.PDF", nil); ext != ".pdf" {
		t.Fatalf("got %q, want .pdf", ext)
	}
	if ext := DetectExtension("upload", []byte("%PDF-1.7\n")); ext != ".pdf" {
		t.Fatalf("got %q, want .pdf", ext)
	}
	if ext := DetectExtension("upload", []byte("PK\x03\x04rest")); ext != ".docx" {
		t.Fatalf("got %q, want .docx", ext)
	}
	if ext := DetectExtension("notes.bin", []byte("Plain UTF-8 CV text")); ext != ".txt" {
		t.Fatalf("got %q, want .txt", ext)
	}
	if ext := DetectExtension("image.png", []byte{0x89, 0x50, 0x4e, 0x47, 0xff}); ext != ".png" {
		t.Fatalf("got %q, want .png", ext)
	}
}

func TestExtractTXTAndDOCX(t *testing.T) {
	txt, err := Extract("cv.txt", []byte("  Sara Ali\r\n\r\n\r\n5 years Go &amp; Redis  "))
	if err != nil {
		t.Fatalf("extract txt failed: %v", err)
	}
	if txt.Format != ".txt" || !strings.Contains(txt.Text, "Sara Ali") {
		t.Fatalf("unexpected txt extraction: %+v", txt)
	}

	docxBytes := buildDOCX(t, map[string]string{
		"word/document.xml": `<?xml version="1.0"?><w:document><w:body><w:p><w:r><w:t>Omar Hassan</w:t></w:r></w:p><w:p><w:r><w:t>Kafka &amp; Go engineer</w:t></w:r></w:p></w:body></w:document>`,
	})
	docx, err := Extract("cv.docx", docxBytes)
	if err != nil {
		t.Fatalf("extract docx failed: %v", err)
	}
	if docx.Format != ".docx" || !strings.Contains(docx.Text, "Omar Hassan") || !strings.Contains(docx.Text, "Kafka & Go engineer") {
		t.Fatalf("unexpected docx extraction: %+v", docx)
	}

	// Missing word/document.xml fails cleanly.
	badDocx := buildDOCX(t, map[string]string{"other.xml": "<x/>"})
	if _, err := Extract("bad.docx", badDocx); err == nil {
		t.Fatal("expected error for docx missing word/document.xml")
	}
}

func TestExtractLimitsAndUnsupported(t *testing.T) {
	tooBig := make([]byte, MaxFileSize+1)
	if _, err := Extract("big.txt", tooBig); err == nil {
		t.Fatal("expected error for oversized file")
	}
	if _, err := Extract("pic.png", []byte{0x89, 0x50, 0x4e, 0x47, 0xff}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("expected ErrUnsupported, got %v", err)
	}
}

func TestSafeFilenameAndSaveOriginal(t *testing.T) {
	safe := SafeFilename(`../../etc/passwd?v=1`)
	if strings.Contains(safe, "..") || strings.Contains(safe, "/") || strings.Contains(safe, `\`) {
		t.Fatalf("unsafe filename %q", safe)
	}
	if SafeFilename("..") != "cv" {
		t.Fatalf("expected fallback 'cv', got %q", SafeFilename(".."))
	}

	dir := t.TempDir()
	savedPath, err := SaveOriginal(dir, "app_1", `../../evil resume.txt`, []byte("hello"))
	if err != nil {
		t.Fatalf("SaveOriginal failed: %v", err)
	}
	if !strings.HasPrefix(savedPath, dir) {
		t.Fatalf("saved outside target dir: %s", savedPath)
	}
	if _, err := os.Stat(filepath.Clean(savedPath)); err != nil {
		t.Fatalf("saved file missing: %v", err)
	}

	foundPath, dlName, contentType, err := FindOriginal(dir, "app_1")
	if err != nil {
		t.Fatalf("FindOriginal failed: %v", err)
	}
	if foundPath != filepath.Clean(savedPath) || dlName == "" || contentType != "text/plain" {
		t.Fatalf("unexpected FindOriginal result: path=%q name=%q type=%q", foundPath, dlName, contentType)
	}
	if _, _, _, err := FindOriginal(dir, "missing_app"); !errors.Is(err, ErrOriginalNotFound) {
		t.Fatalf("expected ErrOriginalNotFound, got %v", err)
	}
}
