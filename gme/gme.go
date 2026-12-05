// Package gme reads metadata from tiptoi GME files.
package gme

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// Header layout: https://github.com/entropia/tip-toi-reveng/blob/master/GME-Format.md
const magic = 0x238b

type Header struct{ ProductID uint32 }

func Parse(r io.Reader) (Header, error) {
	var header [0x18]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return Header{}, fmt.Errorf("read GME header: %w", err)
	}
	if value := binary.LittleEndian.Uint32(header[8:12]); value != magic {
		return Header{}, fmt.Errorf("invalid GME magic: %#x", value)
	}
	return Header{ProductID: binary.LittleEndian.Uint32(header[0x14:0x18])}, nil
}

func ReadFile(path string) (Header, error) {
	f, err := os.Open(path)
	if err != nil {
		return Header{}, err
	}
	defer f.Close()
	return Parse(f)
}
