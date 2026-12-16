package image

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"

	"fileforge-desktop/internal/models"

	"fileforge-desktop/vips"
)

// FormatSupport is the runtime answer for the formats that depend on how
// libvips was compiled. The manifest always declares the full static set; this
// probe drives RuntimeState, the plan error and the UI, never Manifest().
//
// libvips exposes AVIF through the same HEIF loader/saver as HEIC:
//   - IsLoadSupported(AVIF) reports the HEIF load operation, not the AV1
//     decoder itself.
//   - IsSaveSupported(AVIF) reports the HEIF save operation, which can be true
//     even when libheif was built without an AV1 encoder.
//
// The probes therefore use real work: a tiny embedded AVIF proves decoding,
// and a tiny in-memory AVIF encode confirms an AV1 encoder exists. Without
// that confirmation a HEIF-only build would be advertised as AVIF-capable and
// fail at run time, which R13/R14 forbid.
type FormatSupport struct {
	ReadHEIF  bool
	ReadAVIF  bool
	WriteAVIF bool
}

var (
	formatSupportOnce  sync.Once
	formatSupportValue FormatSupport
	// formatSupportProbe is replaced by tests so a machine without libheif can
	// be simulated. It is never called from init(): libvips may not be ready.
	formatSupportProbe = defaultFormatSupport
)

// ImageFormatSupport reports the cached runtime support. The first call is
// lazy; a panic inside the native library is contained and reported as "not
// supported" instead of taking the process down.
func ImageFormatSupport() FormatSupport {
	formatSupportOnce.Do(func() {
		defer func() {
			if recover() != nil {
				formatSupportValue = FormatSupport{}
			}
		}()

		formatSupportValue = formatSupportProbe()
	})

	return formatSupportValue
}

// CanReadHEIF reports whether the HEIF/HEIC loader is available.
func CanReadHEIF() bool { return ImageFormatSupport().ReadHEIF }

// CanReadAVIF reports whether AVIF decoding is available.
func CanReadAVIF() bool { return ImageFormatSupport().ReadAVIF }

// CanWriteAVIF reports whether an AVIF encoder is available.
func CanWriteAVIF() bool { return ImageFormatSupport().WriteAVIF }

func defaultFormatSupport() FormatSupport {
	support := FormatSupport{
		ReadHEIF: vips.IsLoadSupported(vips.FormatHEIF),
		// The HEIF loader is shared with AVIF, so the embedded AV1 sample is
		// the only honest proof of an AVIF decoder.
		ReadAVIF: canDecodeTinyAVIF(),
		// TrySaveSupport performs a real encode so an AV1-less libheif build
		// is not advertised as writable.
		WriteAVIF: vips.TrySaveSupport(vips.FormatAVIF),
	}
	return support
}

// tinyAVIF is a 2x2 AVIF written by libvips heifsave (AV1, Q 30, stripped).
// Decoding it is the only way to prove an AV1 decoder exists because the
// format probe reports the shared HEIF loader operation.
const tinyAVIFBase64 = "AAAAHGZ0eXBhdmlmAAAAAG1pZjFhdmlmbWlhZgAAANZtZXRhAAAAAAAAACFoZGxyAAAAAAAAAABwaWN0AAAAAAAAAAAAAAAAAAAAACJpbG9jAAAAAERAAAEAAQAAAAAA+gABAAAAAAAAAB8AAAAjaWluZgAAAAAAAQAAABVpbmZlAgAAAAABAABhdjAxAAAAAA5waXRtAAAAAAABAAAAVmlwcnAAAAA4aXBjbwAAAAxhdjFDgQAMAAAAABRpc3BlAAAAAAAAAAIAAAACAAAAEHBpeGkAAAAAAwgICAAAABZpcG1hAAAAAAAAAAEAAQOBAgMAAAAnbWRhdBIACggYADaICGg0IDIRHEeHhd3AACwAAJA1jjx+iFA="

// canDecodeTinyAVIF reports whether this libvips build can decode the AV1
// sample. A failure or a panic means "no".
func canDecodeTinyAVIF() (decodable bool) {
	defer func() {
		if recover() != nil {
			decodable = false
		}
	}()

	data, err := base64.StdEncoding.DecodeString(tinyAVIFBase64)
	if err != nil {
		return false
	}
	metadata, metaErr := vips.ReadMetadata(data)
	if metaErr != nil {
		return false
	}

	return metadata.Size.Width > 0 && metadata.Size.Height > 0
}

// tinyPNG builds a 2x2 transparent PNG without a file dependency.
func tinyPNG() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.Set(x, y, color.NRGBA{R: 40, G: 120, B: 200, A: 255})
		}
	}
	var buffer bytes.Buffer
	_ = png.Encode(&buffer, img)

	return buffer.Bytes()
}

// resetFormatSupportForTests swaps the probe and clears the cache. It returns a
// restore function so a test cannot leak its fake into another test.
func resetFormatSupportForTests(probe func() FormatSupport) func() {
	original := formatSupportProbe
	formatSupportProbe = probe
	formatSupportOnce = sync.Once{}

	return func() {
		formatSupportProbe = original
		formatSupportOnce = sync.Once{}
	}
}

// FormatUnsupportedError is the shared plan error for a format this build
// cannot read or write. The message names the missing piece and points at the
// capability panel.
func FormatUnsupportedError(format, reason string) *models.JobError {
	message := fmt.Sprintf("%s is not supported by this build: %s Check Settings → Tools & Models for the libvips/libheif row.",
		strings.ToUpper(strings.TrimSpace(format)), strings.TrimSpace(reason))

	return models.NewCanonicalJobError("IMAGE_FORMAT_UNSUPPORTED", message, map[string]any{
		"format": normalizeFormatName(format),
		"reason": strings.TrimSpace(reason),
	})
}

// CheckOutputFormatSupport rejects HEIC output always and AVIF output when no
// AV1 encoder is present.
func CheckOutputFormatSupport(format string) *models.JobError {
	switch normalizeFormatName(format) {
	case "heic", "heif":
		return FormatUnsupportedError(format, "HEIC/HEIF is decode-only; no HEVC encoder is bundled because of its patent licensing.")
	case "avif":
		if !CanWriteAVIF() {
			return FormatUnsupportedError(format, "this libvips build has no AV1 encoder (libheif with aom, rav1e or SVT-AV1).")
		}
	}

	return nil
}

// CheckInputFormatSupport rejects HEIC/HEIF and AVIF inputs when the loader is
// missing.
func CheckInputFormatSupport(extension string) *models.JobError {
	switch normalizeFormatName(extension) {
	case "heic", "heif":
		if !CanReadHEIF() {
			return FormatUnsupportedError(extension, "this libvips build has no libheif HEVC decoder.")
		}
	case "avif":
		if !CanReadAVIF() {
			return FormatUnsupportedError(extension, "this libvips build has no libheif AV1 decoder.")
		}
	}

	return nil
}
