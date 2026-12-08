package session

import (
	"bytes"
	"testing"
)

func TestMountErrBuffer(t *testing.T) {
	var out bytes.Buffer
	b := &mountErrBuffer{out: &out}
	if _, err := b.Write([]byte("first\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Write([]byte("  fusermount3: mount failed: Operation not permitted \n")); err != nil {
		t.Fatal(err)
	}
	if got := b.last(); got != "fusermount3: mount failed: Operation not permitted" {
		t.Fatalf("last() = %q", got)
	}
	if out.String() != "first\n  fusermount3: mount failed: Operation not permitted \n" {
		t.Fatalf("stderr was not passed through: %q", out.String())
	}
	if got := (&mountErrBuffer{}).last(); got != "" {
		t.Fatalf("empty buffer last() = %q", got)
	}
}
