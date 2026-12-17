package mimetype

import "testing"

func TestDetect(t *testing.T) {
	tests := []struct {
		name    string
		content []byte
		want    string
	}{
		{
			name:    "png signature",
			content: []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'},
			want:    "image/png",
		},
		{
			name: "jpeg signature",
			content: []byte{
				0xff,
				0xd8,
				0xff,
				0xe0,
				0x00,
				0x10,
				'J',
				'F',
				'I',
				'F',
				0x00,
				0x01,
			},
			want: "image/jpeg",
		},
		{
			name:    "pdf header",
			content: []byte("%PDF-1.7\n"),
			want:    "application/pdf",
		},
		{
			name:    "plain text",
			content: []byte("hello, fileforge\n"),
			want:    "text/plain; charset=utf-8",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Detect(tt.content); got != tt.want {
				t.Fatalf("Detect(%q) = %q, want %q", tt.content, got, tt.want)
			}
		})
	}
}
