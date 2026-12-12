package store

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
)

type thing struct {
	A string `json:"a"`
	B int    `json:"b"`
}

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "x.json")
	if err := Save(path, thing{"x", 2}); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, thing{"y", 3}); err != nil {
		t.Fatal(err)
	}
	var got thing
	if err := Load(path, &got); err != nil || got != (thing{"y", 3}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestMissing(t *testing.T) {
	v := thing{"keep", 1}
	err := Load(filepath.Join(t.TempDir(), "none.json"), &v)
	if !errors.Is(err, fs.ErrNotExist) || v.A != "keep" {
		t.Fatalf("err %v, v %+v", err, v)
	}
}
