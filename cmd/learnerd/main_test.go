package main

import (
	"bytes"
	"testing"
)

func TestParseSeedFlagsRecognizesForceAssignment(t *testing.T) {
	dir := t.TempDir()
	var stderr bytes.Buffer
	dataDir, _, result, force := parseSeedFlags([]string{"--data-dir", dir, "--force=true"}, &stderr)
	if result != 0 || !force || dataDir != dir {
		t.Fatalf("parseSeedFlags() = (%q, result %d, force %t), want (%q, 0, true); stderr = %q", dataDir, result, force, dir, stderr.String())
	}
}
