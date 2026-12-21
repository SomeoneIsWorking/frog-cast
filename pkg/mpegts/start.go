// Package mpegts reads timing from MPEG transport stream files.
package mpegts

import (
	"io"
	"os"

	"github.com/pkg/errors"
)

const (
	packetSize = 188
	syncByte   = 0x47
	// A segment's earliest presentation time is among its first frames; B-frame
	// reordering only moves it within the first group of pictures.
	scanBytes = 512 * 1024
	ptsClock  = 90000.0
)

// StartTime is the earliest presentation timestamp, in seconds, among the PES
// packets at the start of the transport stream file at path.
func StartTime(path string) (float64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	buffer := make([]byte, scanBytes)
	n, err := io.ReadFull(file, buffer)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return 0, err
	}
	start, found := earliestPTS(buffer[:n-n%packetSize])
	if !found {
		return 0, errors.Errorf("no PES timestamp in %s", path)
	}
	return float64(start) / ptsClock, nil
}

func earliestPTS(data []byte) (uint64, bool) {
	var earliest uint64
	found := false
	for offset := 0; offset+packetSize <= len(data); offset += packetSize {
		packet := data[offset : offset+packetSize]
		if packet[0] != syncByte || packet[1]&0x40 == 0 {
			continue
		}
		payload := 4
		if adaptation := packet[3] & 0x30; adaptation == 0x20 {
			continue
		} else if adaptation == 0x30 {
			payload += 1 + int(packet[4])
		}
		if pts, ok := pesPTS(packet[min(payload, packetSize):]); ok && (!found || pts < earliest) {
			earliest = pts
			found = true
		}
	}
	return earliest, found
}

// pesPTS is the PTS of the PES header that starts pes, if it carries one.
func pesPTS(pes []byte) (uint64, bool) {
	if len(pes) < 14 || pes[0] != 0 || pes[1] != 0 || pes[2] != 1 || pes[7]&0x80 == 0 {
		return 0, false
	}
	p := pes[9:14]
	return uint64(p[0]>>1&0x07)<<30 | uint64(p[1])<<22 | uint64(p[2]>>1)<<15 |
		uint64(p[3])<<7 | uint64(p[4]>>1), true
}
