package media

import (
	"mime/multipart"
	"testing"
)

func TestDetectUploadMIMEVideoFallbacks(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     string
	}{
		{name: "mp4", filename: "clip.mp4", want: "video/mp4"},
		{name: "webm", filename: "clip.webm", want: "video/webm"},
		{name: "mov", filename: "clip.mov", want: "video/quicktime"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := detectUploadMIME(&multipart.FileHeader{Filename: tt.filename}, "application/octet-stream")
			if got != tt.want {
				t.Fatalf("detectUploadMIME() = %q, want %q", got, tt.want)
			}
			if !isAllowedUploadMIME(got) {
				t.Fatalf("%q should be allowed", got)
			}
		})
	}
}

func TestDetectUploadMIMERejectsUnknownBinaryExtension(t *testing.T) {
	got := detectUploadMIME(&multipart.FileHeader{Filename: "tool.exe"}, "application/octet-stream")
	if got != "application/octet-stream" {
		t.Fatalf("detectUploadMIME() = %q, want application/octet-stream", got)
	}
	if isAllowedUploadMIME(got) {
		t.Fatalf("%q should not be allowed", got)
	}
}
