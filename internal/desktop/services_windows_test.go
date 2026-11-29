package desktop

import (
	"os"
	"strings"
	"testing"
)

func TestWindowsOCR(t *testing.T) {
	file := os.Getenv("TODOX_OCR_TEST_IMAGE")
	if file == "" {
		t.Skip("requires a local image containing TODOX and an installed OCR recognizer")
	}
	pixels, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	text, err := OCR(t.Context(), pixels)
	if err != nil || !strings.Contains(strings.ToUpper(text), "TODOX") {
		t.Fatalf("unexpected OCR result %q: %v", text, err)
	}
}
