package apple

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/logfile"
)

// The CDP logger must never touch the terminal: anything on stdout/stderr
// while Bubble Tea owns the screen breaks the frame.
func TestEngineLoggerDoesNotWriteToTerminal(t *testing.T) {
	var buf bytes.Buffer
	oldLog := engineLog
	engineLog = logfile.NewWriter(&buf)
	defer func() { engineLog = oldLog }()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = writer, writer

	engineLog.Errorf("chromedp boom %d", 7)

	os.Stdout, os.Stderr = oldOut, oldErr
	_ = writer.Close()
	leaked, _ := io.ReadAll(reader)
	_ = reader.Close()

	if len(leaked) != 0 {
		t.Fatalf("engine logger leaked to the terminal: %q", leaked)
	}
	if !strings.Contains(buf.String(), "ERROR: chromedp boom 7") {
		t.Fatalf("engine logger did not reach its writer: %q", buf.String())
	}
}
