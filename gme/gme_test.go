package gme

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestParse(t *testing.T) {
	header := make([]byte, 24)
	binary.LittleEndian.PutUint32(header[8:12], magic)
	binary.LittleEndian.PutUint32(header[20:24], 49274)
	got, err := Parse(bytes.NewReader(header))
	if err != nil || got.ProductID != 49274 {
		t.Fatalf("Parse() = %+v, %v", got, err)
	}
}
func TestParseInvalid(t *testing.T) {
	for _, data := range [][]byte{nil, make([]byte, 24)} {
		if _, err := Parse(bytes.NewReader(data)); err == nil {
			t.Errorf("expected error for %x", data)
		}
	}
}
