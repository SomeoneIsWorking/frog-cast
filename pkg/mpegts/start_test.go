package mpegts

import (
	"os"
	"path/filepath"
	"testing"
)

// pesPacket is one transport stream packet that starts a PES carrying pts.
func pesPacket(pts uint64) []byte {
	packet := make([]byte, packetSize)
	packet[0], packet[1], packet[3] = syncByte, 0x40|0x01, 0x10
	pes := packet[4:]
	copy(pes, []byte{0, 0, 1, 0xe0, 0, 0, 0x80, 0x80, 5})
	pes[9] = byte(0x21 | (pts>>29)&0x0e)
	pes[10] = byte(pts >> 22)
	pes[11] = byte((pts>>14)&0xfe | 1)
	pes[12] = byte(pts >> 7)
	pes[13] = byte(pts<<1 | 1)
	return packet
}

func TestStartTimeIsTheEarliestPTS(t *testing.T) {
	var data []byte
	// Decode order with a reordered frame: the earliest PTS is not the first.
	for _, pts := range []uint64{37503000, 37495500, 37506000} {
		data = append(data, pesPacket(pts)...)
	}
	path := filepath.Join(t.TempDir(), "segment.ts")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	start, err := StartTime(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := 37495500 / ptsClock; start != want {
		t.Fatalf("start %f, want %f", start, want)
	}
}

func TestStartTimeRefusesAFileWithoutPES(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.ts")
	if err := os.WriteFile(path, make([]byte, packetSize), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := StartTime(path); err == nil {
		t.Fatal("a file with no PES has no start time")
	}
}
