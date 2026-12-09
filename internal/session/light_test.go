package session

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The read command must return exactly the bytes at off, whatever the offset
// does to the block boundary: dd seeks by whole blocks, then the extra bytes
// are dropped. A wrong skip drops nothing or reads past the end.
func TestReadArgvBytes(t *testing.T) {
	data := make([]byte, 200<<10)
	for i := range data {
		data[i] = byte(i * 7)
	}
	p := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	const block = 64 << 10
	for _, c := range []struct{ off, size int }{
		{0, 1},
		{1, 10},
		{block - 1, 2},
		{block, block},
		{block + 123, block + 7},
		{2*block - 5, 3 * block},
		{len(data) - 1, 1},
		{len(data), 10},
	} {
		argv := readArgv(p, int64(c.off), c.size)
		out, err := exec.Command("sh", "-c", argv[0]).Output()
		if err != nil {
			t.Fatalf("off=%d size=%d: %v", c.off, c.size, err)
		}
		want := data[c.off:min(c.off+c.size, len(data))]
		if !bytes.Equal(out, want) {
			t.Errorf("off=%d size=%d: got %d bytes, want %d", c.off, c.size, len(out), len(want))
		}
	}
}
