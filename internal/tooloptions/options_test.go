package tooloptions

import "testing"

func TestImageRestoreAcceptsOnlyItsOptions(t *testing.T) {
	for _, options := range []map[string]any{
		{"blendPercent": 70},
		{"outputDir": "/tmp", "blendPercent": 0},
		{"outputDir": "/tmp", "blendPercent": 100},
	} {
		unknown, keys, found := UnknownKey("tool.image.restore", options)
		if !found {
			t.Fatal("tool.image.restore is not catalogued")
		}
		if unknown != "" {
			t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
		}
	}
	for _, key := range []string{"format", "quality", "modelPath", "outputPath"} {
		if unknown, _, _ := UnknownKey("tool.image.restore", map[string]any{key: "x"}); unknown != key {
			t.Fatalf("unknown key = %q, want %q", unknown, key)
		}
	}
	if !RememberOptions("tool.image.restore") {
		t.Fatal("tool.image.restore options are safe to remember")
	}
}

func TestImageEraseAcceptsOnlyItsOptions(t *testing.T) {
	regions := `[{"x":0.1,"y":0.2,"w":0.3,"h":0.4}]`
	for _, options := range []map[string]any{
		{"regions": regions},
		{"outputDir": "/tmp", "regions": regions},
	} {
		unknown, keys, found := UnknownKey("tool.image.erase", options)
		if !found {
			t.Fatal("tool.image.erase is not catalogued")
		}
		if unknown != "" {
			t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
		}
	}
	for _, key := range []string{"format", "quality", "blendPercent", "outputPath"} {
		if unknown, _, _ := UnknownKey("tool.image.erase", map[string]any{key: "x"}); unknown != key {
			t.Fatalf("unknown key = %q, want %q", unknown, key)
		}
	}
	if !RememberOptions("tool.image.erase") {
		t.Fatal("tool.image.erase options are safe to remember")
	}
}

func TestNewAudioToolsAcceptOnlyTheirOptions(t *testing.T) {
	cases := map[string]map[string]any{
		"tool.audio.cleanup": {
			"outputDir":       "/tmp",
			"preset":          "custom",
			"denoise":         true,
			"denoiseStrength": 50,
			"humFrequency":    "50",
			"noiseGate":       true,
			"declick":         true,
		},
		"tool.audio.trim_silence": {
			"outputDir":         "/tmp",
			"thresholdDb":       -50,
			"minSilenceSeconds": 0.5,
			"paddingSeconds":    0.1,
		},
		"tool.audio.merge": {
			"outputDir":      "/tmp",
			"mode":           "concat",
			"fadeInSeconds":  0.5,
			"fadeOutSeconds": 0.5,
		},
	}
	for toolID, options := range cases {
		unknown, keys, found := UnknownKey(toolID, options)
		if !found {
			t.Fatalf("%s is not catalogued", toolID)
		}
		if unknown != "" {
			t.Fatalf("%s unknown key %q (allowed: %v)", toolID, unknown, keys)
		}
		if unknown, _, _ := UnknownKey(toolID, map[string]any{"format": "mp3"}); unknown != "format" {
			t.Fatalf("%s unknown key = %q, want format", toolID, unknown)
		}
	}
}

func TestVideoEnhanceAcceptsOnlyItsOptions(t *testing.T) {
	options := map[string]any{
		"outputDir":   "/tmp",
		"preset":      "custom",
		"stabilize":   true,
		"shakiness":   6,
		"smoothing":   15,
		"denoise":     "medium",
		"deband":      true,
		"deflicker":   true,
		"deinterlace": true,
	}
	unknown, keys, found := UnknownKey("tool.video.enhance", options)
	if !found {
		t.Fatal("tool.video.enhance is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}
	for _, key := range []string{"outputPath", "targetFormat", "format"} {
		if unknown, _, _ := UnknownKey("tool.video.enhance", map[string]any{key: "x"}); unknown != key {
			t.Fatalf("unknown key = %q, want %q", unknown, key)
		}
	}
}

func TestVideoSubtitlesAcceptsOnlyItsOptions(t *testing.T) {
	cases := []map[string]any{
		{"outputDir": "/tmp", "mode": "convert", "format": "vtt"},
		{"outputDir": "/tmp", "mode": "retime", "offsetSeconds": 1.5, "scaleFactor": 1.25},
		{"outputDir": "/tmp", "mode": "fix", "fixOverlaps": true, "dropEmpty": false},
	}
	for _, options := range cases {
		unknown, keys, found := UnknownKey("tool.video.subtitles", options)
		if !found {
			t.Fatal("tool.video.subtitles is not catalogued")
		}
		if unknown != "" {
			t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
		}
	}
	if unknown, _, _ := UnknownKey("tool.video.subtitles", map[string]any{"outputPath": "/tmp/out.srt"}); unknown != "outputPath" {
		t.Fatalf("unknown key = %q, want outputPath", unknown)
	}
	if !RememberOptions("tool.video.subtitles") {
		t.Fatal("tool.video.subtitles options are safe to remember")
	}
}

func TestVideoRemuxAcceptsOnlyItsOptions(t *testing.T) {
	cases := []map[string]any{
		{"outputDir": "/tmp", "container": "same", "tracks": "[]", "addSubtitles": "[]"},
		{"container": "mkv", "tracks": `[{"index":0,"keep":true,"language":"eng"}]`},
		{"container": "mp4", "addSubtitles": `[{"path":"/tmp/sub.srt","language":"spa"}]`},
	}
	for _, options := range cases {
		unknown, keys, found := UnknownKey("tool.video.remux", options)
		if !found {
			t.Fatal("tool.video.remux is not catalogued")
		}
		if unknown != "" {
			t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
		}
	}
	if unknown, _, _ := UnknownKey("tool.video.remux", map[string]any{"outputPath": "/tmp/out.mp4"}); unknown != "outputPath" {
		t.Fatalf("unknown key = %q, want outputPath", unknown)
	}
	if !RememberOptions("tool.video.remux") {
		t.Fatal("tool.video.remux options are safe to remember")
	}
}

func TestProtectIsNotRemembered(t *testing.T) {
	if RememberOptions("tool.pdf.protect") {
		t.Fatal("tool.pdf.protect must never have its options persisted")
	}
	if !RememberOptions("tool.pdf.forms") {
		t.Fatal("tool.pdf.forms options are safe to remember")
	}
	if !RememberOptions("tool.pdf.flatten") {
		t.Fatal("tool.pdf.flatten options are safe to remember")
	}
}

func TestSignIsNotRememberedAndAcceptsItsOptions(t *testing.T) {
	if RememberOptions("tool.pdf.sign") {
		t.Fatal("tool.pdf.sign must never have its options persisted")
	}
	if !RememberOptions("tool.pdf.verify_signature") {
		t.Fatal("tool.pdf.verify_signature options are safe to remember")
	}

	options := map[string]any{
		"outputDir":       "/tmp",
		"certificatePath": "/tmp/cert.p12",
		"privateKeyPath":  "/tmp/key.pem",
		"password":        "secret",
		"reason":          "Approval",
		"location":        "Buenos Aires",
		"name":            "Ada",
		"contactInfo":     "ada@example.test",
		"visible":         true,
		"page":            1,
		"x":               10,
		"y":               10,
		"width":           200,
		"height":          60,
		"fontSize":        10,
	}
	unknown, keys, found := UnknownKey("tool.pdf.sign", options)
	if !found {
		t.Fatal("tool.pdf.sign is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}
	if unknown, _, _ := UnknownKey("tool.pdf.sign", map[string]any{"mode": "sign"}); unknown != "mode" {
		t.Fatalf("unknown key = %q, want mode", unknown)
	}

	if unknown, keys, found := UnknownKey("tool.pdf.verify_signature", map[string]any{
		"outputDir":       "/tmp",
		"trustBundlePath": "/tmp/roots.pem",
	}); !found || unknown != "" {
		t.Fatalf("verify_signature options: found=%v unknown=%q keys=%v", found, unknown, keys)
	}
	if !IsPasswordKey("password") {
		t.Fatal("password must remain a secret option key")
	}
}

func TestPDFRedactAcceptsOnlyItsOptions(t *testing.T) {
	if RememberOptions("tool.pdf.redact") {
		t.Fatal("tool.pdf.redact must never have its terms or targets persisted")
	}
	options := map[string]any{
		"outputDir":                     "/tmp",
		"terms":                         "SECRET\nKEEP",
		"useRegex":                      false,
		"regions":                       "1,10,20,30,40",
		"pages":                         "1-2",
		"stripHiddenLayers":             true,
		"removeUnsupportedImages":       true,
		"removeUnsupportedInlineImages": true,
	}
	unknown, keys, found := UnknownKey("tool.pdf.redact", options)
	if !found {
		t.Fatal("tool.pdf.redact is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}
	if unknown, _, _ := UnknownKey("tool.pdf.redact", map[string]any{"password": "x"}); unknown != "password" {
		t.Fatalf("unknown key = %q, want password", unknown)
	}
}

func TestConformanceAcceptsOnlyItsOptions(t *testing.T) {
	options := map[string]any{
		"outputDir": "/tmp",
		"profile":   "pdfa-2b",
		"mode":      "readiness",
	}

	unknown, keys, found := UnknownKey("tool.pdf.conformance", options)
	if !found {
		t.Fatal("tool.pdf.conformance is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}

	if unknown, _, _ := UnknownKey("tool.pdf.conformance", map[string]any{"flavour": "2b"}); unknown != "flavour" {
		t.Fatalf("unknown key = %q, want flavour", unknown)
	}
}

func TestPDFAAcceptsOnlyProfile(t *testing.T) {
	options := map[string]any{
		"outputDir": "/tmp",
		"profile":   "pdfa-2b",
	}

	unknown, keys, found := UnknownKey("tool.pdf.pdfa", options)
	if !found {
		t.Fatal("tool.pdf.pdfa is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}

	if unknown, _, _ := UnknownKey("tool.pdf.pdfa", map[string]any{"mode": "readiness"}); unknown != "mode" {
		t.Fatalf("unknown key = %q, want mode", unknown)
	}
}

func TestPDFCompareAcceptsOnlyItsOptions(t *testing.T) {
	options := map[string]any{
		"outputDir":        "/tmp",
		"mode":             "both",
		"visualDpi":        120,
		"threshold":        24,
		"ignoreWhitespace": false,
	}

	unknown, keys, found := UnknownKey("tool.pdf.compare", options)
	if !found {
		t.Fatal("tool.pdf.compare is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}

	if unknown, _, _ := UnknownKey("tool.pdf.compare", map[string]any{"pages": "1-2"}); unknown != "pages" {
		t.Fatalf("unknown key = %q, want pages", unknown)
	}
}

func TestImageCompareAcceptsOnlyThresholdAndOutputDir(t *testing.T) {
	options := map[string]any{
		"outputDir": "/tmp",
		"threshold": 24,
	}

	unknown, keys, found := UnknownKey("tool.image.compare", options)
	if !found {
		t.Fatal("tool.image.compare is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}
	if unknown, _, _ := UnknownKey("tool.image.compare", map[string]any{"mode": "both"}); unknown != "mode" {
		t.Fatalf("unknown key = %q, want mode", unknown)
	}
	if !RememberOptions("tool.image.compare") {
		t.Fatal("tool.image.compare options are safe to remember")
	}
}

func TestPDFPageLabelsAcceptsModeRangesAndOutputDir(t *testing.T) {
	options := map[string]any{
		"outputDir": "/tmp",
		"mode":      "set",
		"ranges":    `[{"startPage":1,"style":"D","prefix":"","startNumber":1}]`,
	}

	unknown, keys, found := UnknownKey("tool.pdf.page_labels", options)
	if !found {
		t.Fatal("tool.pdf.page_labels is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}
	if unknown, _, _ := UnknownKey("tool.pdf.page_labels", map[string]any{"threshold": 10}); unknown != "threshold" {
		t.Fatalf("unknown key = %q, want threshold", unknown)
	}
	if !RememberOptions("tool.pdf.page_labels") {
		t.Fatal("tool.pdf.page_labels options are safe to remember")
	}
}

func TestRepairAcceptsOnlyOutputDir(t *testing.T) {
	unknown, keys, found := UnknownKey("tool.pdf.repair", map[string]any{"outputDir": "/tmp"})
	if !found {
		t.Fatal("tool.pdf.repair is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}

	if unknown, _, _ := UnknownKey("tool.pdf.repair", map[string]any{"profile": "pdfa-2b"}); unknown != "profile" {
		t.Fatalf("unknown key = %q, want profile", unknown)
	}
}

func TestEinvoiceAcceptsOnlyOutputDir(t *testing.T) {
	unknown, keys, found := UnknownKey("tool.pdf.einvoice", map[string]any{"outputDir": "/tmp"})
	if !found {
		t.Fatal("tool.pdf.einvoice is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}

	if unknown, _, _ := UnknownKey("tool.pdf.einvoice", map[string]any{"profile": "en16931"}); unknown != "profile" {
		t.Fatalf("unknown key = %q, want profile", unknown)
	}
}

func TestMetadataScrubAcceptsOnlyItsOptions(t *testing.T) {
	options := map[string]any{
		"outputDir":              "/tmp",
		"keepEXIF":               true,
		"keepXMP":                true,
		"keepIPTC":               true,
		"keepComments":           true,
		"stripICC":               true,
		"dropOrientation":        true,
		"keepAnnotations":        true,
		"keepAttachments":        true,
		"keepCoreProperties":     true,
		"keepExtendedProperties": true,
		"keepCustomProperties":   true,
		"keepRevisions":          true,
		"keepHiddenText":         true,
		"keepCustomXML":          false,
		"keepThumbnail":          false,
	}
	unknown, keys, found := UnknownKey("tool.metadata.scrub", options)
	if !found {
		t.Fatal("tool.metadata.scrub is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}

	if unknown, _, _ := UnknownKey("tool.metadata.scrub", map[string]any{"password": "secret"}); unknown != "password" {
		t.Fatalf("unknown key = %q, want password", unknown)
	}
	if unknown, _, _ := UnknownKey("tool.metadata.scrub", map[string]any{"outputPath": "/tmp/out.jpg"}); unknown != "outputPath" {
		t.Fatalf("unknown key = %q, want outputPath", unknown)
	}
	if !RememberOptions("tool.metadata.scrub") {
		t.Fatal("tool.metadata.scrub has no secrets and should be remembered")
	}
}

func TestSplitAndJoinAcceptOnlyTheirOptions(t *testing.T) {
	if unknown, keys, found := UnknownKey("tool.files.split", map[string]any{"outputDir": "/tmp", "partSizeBytes": 1048576}); !found || unknown != "" {
		t.Fatalf("split options: found=%v unknown=%q keys=%v", found, unknown, keys)
	}
	for _, key := range []string{"format", "quality", "passes", "confirm", "outputPath"} {
		if unknown, _, _ := UnknownKey("tool.files.split", map[string]any{key: "x"}); unknown != key {
			t.Fatalf("split unknown key = %q, want %q", unknown, key)
		}
	}
	if !RememberOptions("tool.files.split") {
		t.Fatal("tool.files.split options are safe to remember")
	}

	if unknown, keys, found := UnknownKey("tool.files.join", map[string]any{"outputDir": "/tmp"}); !found || unknown != "" {
		t.Fatalf("join options: found=%v unknown=%q keys=%v", found, unknown, keys)
	}
	for _, key := range []string{"partSizeBytes", "format", "outputPath"} {
		if unknown, _, _ := UnknownKey("tool.files.join", map[string]any{key: "x"}); unknown != key {
			t.Fatalf("join unknown key = %q, want %q", unknown, key)
		}
	}
	if !RememberOptions("tool.files.join") {
		t.Fatal("tool.files.join options are safe to remember")
	}
}

func TestShredEncryptDecryptAreNotRememberedAndAcceptTheirOptions(t *testing.T) {
	for _, toolID := range []string{"tool.files.shred", "tool.files.encrypt", "tool.files.decrypt"} {
		if RememberOptions(toolID) {
			t.Fatalf("%s must never have its options persisted", toolID)
		}
	}

	cases := []struct {
		toolID  string
		options map[string]any
		unknown map[string]any
		want    string
	}{
		{
			toolID:  "tool.files.shred",
			options: map[string]any{"passes": 2, "confirm": true, "confirmPlan": "hash"},
			unknown: map[string]any{"password": "secret"},
			want:    "password",
		},
		{
			toolID:  "tool.files.encrypt",
			options: map[string]any{"mode": "passphrase", "password": "secret", "recipient": "age1abc"},
			unknown: map[string]any{"identityPath": "/tmp/key.txt"},
			want:    "identityPath",
		},
		{
			toolID:  "tool.files.decrypt",
			options: map[string]any{"mode": "identity", "identityPath": "/tmp/key.txt"},
			unknown: map[string]any{"recipient": "age1abc"},
			want:    "recipient",
		},
	}

	for _, tt := range cases {
		unknown, keys, found := UnknownKey(tt.toolID, tt.options)
		if !found {
			t.Fatalf("%s is not catalogued", tt.toolID)
		}
		if unknown != "" {
			t.Fatalf("%s unknown key %q (allowed: %v)", tt.toolID, unknown, keys)
		}
		if unknown, _, _ := UnknownKey(tt.toolID, tt.unknown); unknown != tt.want {
			t.Fatalf("%s unknown key = %q, want %q", tt.toolID, unknown, tt.want)
		}
	}
	if !IsPasswordKey("password") {
		t.Fatal("password must remain a secret option key")
	}
}

func TestToMarkdownAcceptsEveryReadOption(t *testing.T) {
	options := map[string]any{
		"outputDir":     "/tmp",
		"outputPath":    "/tmp/page.md",
		"extractImages": true,
		"headingStyle":  "setext",
		"tableStyle":    "html",
		"frontMatter":   true,
		"ocrScannedPdf": false,
		"writeReport":   true,
		"maxPages":      500,
	}

	unknown, keys, found := UnknownKey("tool.doc.to_markdown", options)
	if !found {
		t.Fatal("tool.doc.to_markdown is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}

	if _, _, found := UnknownKey("tool.doc.to_markdown", map[string]any{"pages": 1}); !found {
		t.Fatal("tool must stay catalogued")
	}
	if unknown, _, _ := UnknownKey("tool.doc.to_markdown", map[string]any{"pages": 1}); unknown != "pages" {
		t.Fatalf("unknown key = %q, want pages", unknown)
	}
}
