package ui

import "testing"

func TestBuildNetWMIconPayloadFromEmbeddedLogo(t *testing.T) {
	sizes := []int{16, 32, 48, 128}
	payload, err := BuildNetWMIconPayload(LogoPNG(), sizes)
	if err != nil {
		t.Fatalf("BuildNetWMIconPayload failed: %v", err)
	}

	offset := 0
	nonZero := 0
	for _, sz := range sizes {
		if offset+2+sz*sz > len(payload) {
			t.Fatalf("payload truncated for size %d: len=%d offset=%d", sz, len(payload), offset)
		}
		w, h := int(payload[offset]), int(payload[offset+1])
		if w != sz || h != sz {
			t.Fatalf("frame header = (%d,%d), want (%d,%d)", w, h, sz, sz)
		}
		offset += 2
		for i := 0; i < sz*sz; i++ {
			if payload[offset+i]&0xFF000000 != 0 {
				nonZero++
			}
		}
		offset += sz * sz
	}
	if offset != len(payload) {
		t.Fatalf("unexpected trailing words: parsed=%d total=%d", offset, len(payload))
	}
	if nonZero == 0 {
		t.Fatal("expected non-transparent pixels in _NET_WM_ICON payload")
	}
}
