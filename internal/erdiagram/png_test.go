package erdiagram

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

func TestPNGRendersScaledDiagram(t *testing.T) {
	t.Parallel()
	fontPath := filepath.Join(t.TempDir(), "test-font.ttf")
	if err := os.WriteFile(fontPath, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	theme, err := ThemeByName("light")
	if err != nil {
		t.Fatal(err)
	}
	layout := Build(testGraph(), theme)
	data, err := PNG(layout, 1.5, fontPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 8 || !bytes.Equal(data[:8], []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
		t.Fatalf("PNG signature = %v", data[:min(8, len(data))])
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	wantWidth := int(math.Ceil(layout.Width * 1.5))
	wantHeight := int(math.Ceil(layout.Height * 1.5))
	if config.Width != wantWidth || config.Height != wantHeight {
		t.Fatalf(
			"PNG size = %dx%d, want %dx%d",
			config.Width,
			config.Height,
			wantWidth,
			wantHeight,
		)
	}
}
