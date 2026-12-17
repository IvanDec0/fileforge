package fonts

import (
	"bytes"
	"strings"
	"testing"
)

func TestReadKnownFont(t *testing.T) {
	data, err := Read("NotoSans-Regular.ttf")
	if err != nil {
		t.Fatalf("Read(NotoSans-Regular.ttf) error = %v", err)
	}
	if len(data) == 0 {
		t.Fatal("Read(NotoSans-Regular.ttf) returned empty data")
	}
	// TrueType outlines start with the sfnt version 0x00010000.
	if !bytes.HasPrefix(data, []byte{0x00, 0x01, 0x00, 0x00}) {
		t.Fatalf(
			"Read(NotoSans-Regular.ttf) does not start with a TrueType header: % x",
			data[:min(4, len(data))],
		)
	}
}

func TestReadUnknownFont(t *testing.T) {
	if _, err := Read("DoesNotExist.ttf"); err == nil {
		t.Fatal("Read(DoesNotExist.ttf) error = nil, want error")
	} else if !strings.Contains(err.Error(), "DoesNotExist.ttf") {
		t.Fatalf("error %q does not mention the font name", err)
	}
}
