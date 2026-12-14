package storage

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestDiskRoundTripAndEscape(t *testing.T) {
	d, ctx := NewDisk(t.TempDir()), context.Background()
	if err := d.Put(ctx, "p/a.pdf", strings.NewReader("hi"), 2, "application/pdf"); err != nil {
		t.Fatal(err)
	}
	rc, err := d.Get(ctx, "p/a.pdf")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "hi" {
		t.Errorf("got %q", b)
	}
	if err := d.Delete(ctx, "p/a.pdf"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Get(ctx, "p/a.pdf"); err == nil {
		t.Error("deleted file still readable")
	}
	if err := d.Put(ctx, "../escape", strings.NewReader("x"), 1, ""); err == nil {
		t.Error("key outside the folder must be refused")
	}
}
