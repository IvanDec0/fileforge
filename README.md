# FileForge Desktop

A local-first file workbench for Windows, macOS and Linux. FileForge wraps a growing set of conversion and editing tools in a single desktop app: image convert/crop/annotate/compress/watermark/OCR/background removal/object erase/face restoration/face anonymisation, PDF merge/split/crop/optimize/OCR/from-images/to-DOCX, Markdown and DOCX to PDF, a rich-text document editor that exports Markdown/DOCX/PDF, video convert/trim/enhance/merge/transcribe/subtitles/remux/face anonymisation, audio extract/convert/normalize/cleanup/trim-silence/merge/chapters/tags, URL downloads, and audio-in-video sync, plus curated recipes.

Everything runs on your machine. There are no uploads, no accounts, and no FileForge cloud service. Background removal, local upscaling, face restoration, object erase and face anonymisation install with the rest of the managed toolchain: the first-run setup (or Settings → Tools & Models) downloads their engines and models, and images never leave the machine. The upscale engine, the RestoreFormer++ face restoration model, the LaMa object erase model and both upscale models (photo and illustration) are checksum-verified downloads that share one ONNX environment with background removal and face detection; the illustration choice has an optional advanced override for your own ONNX file. See [docs/upscale.md](docs/upscale.md) and [docs/anonymize.md](docs/anonymize.md).

Insights, the dashboard in the navigation rail, reads a bounded local aggregate of terminal job outcomes — counts, sizes, timings and format pairs — and never records paths, file names or contents. Recording can be turned off, cleared or exported from Settings → Local statistics. See [docs/insights.md](docs/insights.md).

## Tools

| Domain | Tools |
| --- | --- |
| Image | Convert (PNG/JPG/WebP/AVIF; reads HEIC/HEIF), Crop, Annotate (text, arrow, box, blur, redact), Compress to target size (AVIF output; HEIC input), Resize (presets, percent, exact; AVIF output; HEIC input), Watermark (text/logo), OCR, Remove background, Upscale 2x/4x, Restore faces (RestoreFormer++ ONNX), Erase objects (LaMa inpainting), Anonymize faces (blur/mosaic), Compare (two images: pixel metrics, size-mismatch report, report.json and diff PNG) — single and batch (Compare is single-pair; Erase objects is single-image) |
| PDF | Merge (explicit order), Split (pages, ranges, page count or bookmarks), Crop (presets or margins), Optimize (compression + metadata), OCR (searchable PDF + text sidecar), Stamp (page numbers, Bates, watermark, image), N-up and booklet imposition, Forms (list/fill/lock, JSON and CSV), Protect (AES-128/256, decrypt, permissions), Flatten (field lock, visual annotation flatten), Conformance (PDF/A and PDF/UA readiness, optional veraPDF), PDF/A Converter (PDF/A-1b/2b/3b via Ghostscript, validated with readiness and veraPDF), Repair (bounded go-pdfgen recovery with optional Ghostscript fallback), E-Invoice (Factur-X/ZUGFeRD CII profile and arithmetic), Sign (PAdES B-B with a local PKCS#12 or PEM certificate, invisible or visible), Verify Signature (per-signature validity, coverage, warnings and optional trust bundle), Compare (two PDFs: line text diff, visual pixel metrics, report.json and diff PNGs), Redact (true content redaction of terms, regexes and page regions with preview, verification and optional pdftotext cross-check), Page Labels (set or clear viewer numbering with roman/alpha/decimal styles, prefixes and start numbers), Images → PDF, PDF → DOCX, Pages → PNG/JPEG (72–600 DPI) |
| Documents | Markdown → PDF (GFM tables, optional header/footer, single and batch), DOCX → PDF (bundled pure-Go renderer, single and batch), Document → Markdown (DOCX/PDF/HTML/EPUB/TXT with a per-feature fidelity report) |
| Files | Checksums (SHA-256, SHA-1, MD5: write `sha256sum`-compatible sidecars or verify files against them), Metadata Scrub (inspect EXIF/GPS/XMP/IPTC and PDF/DOCX metadata, scrub clean copies with re-inspection), Batch rename (template + counter + metadata tokens, in-place with preview and undo), Secure Shred (overwrite, truncate and remove regular files in place with a blocking confirmation; refuses symlinks and folders), Encrypt (age passphrase or X25519 recipient to `<stem>.age`), Decrypt (age passphrase or local identity file), Split File (numbered `.partNNN` pieces plus a deterministic SHA-256 manifest in `<stem>_parts/`), Join Parts (restore the original file from contiguous `.partNNN` pieces and verify the manifest SHA-256), Create archive (ZIP/TAR/TAR.GZ natively; 7z and AES-256 with 7-Zip), Extract archive (content-detected ZIP/TAR/TAR.GZ natively; 7z/RAR/split volumes with 7-Zip; integrity test) |
| Library | Exact duplicates (SHA-256), Similar images and videos (64-bit dHash + Hamming threshold), Big files (top N + folder rollup), Broken files (image/PDF/media decode probes), Empty files, Empty folders (deepest first), Temporary files (.tmp, .temp, .bak, .old, .part, .partial, .crdownload, .download, ~, .swp), Invalid symlinks (never followed), Wrong extension (leading-byte sniffer), Disk usage (read-only treemap of apparent file sizes with lazy folder drill-down) — read-only folder scans plus explicit, undoable cleanup to the app Trash |
| Video | Convert, Trim, Enhance (two-pass vidstab stabilization, denoise, deband, deflicker, deinterlace; presets + custom), Merge, Transcribe (Whisper), Subtitles (convert, retime and fix SRT/WebVTT/ASS), Remux (track selection, tag edits, subtitle embedding and container switch without re-encoding), Audio in Video (replace or section-based sync), GIF export (paletted clip), Contact sheet (sampled preview grid), Anonymize faces (blur/mosaic, audio preserved) |
| Audio | Extract (with optional time range), Convert, Normalize (EBU R128), Cleanup (adaptive denoise, 50/60 Hz hum notch, noise gate, declick, light/voice/podcast/custom presets), Trim Silence (silencedetect gaps with padding), Merge (concat or mix with fade in/out, multi-input single job), Chapters (silence, fixed interval or embedded marks, stream copy), Tags (read to JSON, edit text tags on a copy; MP3/M4A/FLAC/OGG) |
| Web | Download (links → MP4 at a real available resolution, or MP3 at a chosen bitrate) |
| Writing | Document Editor (rich text with headings, lists, tables, images, page setup → Markdown/DOCX/PDF) |

The Document Editor is a full-page workspace rather than a job: it keeps a self-contained `.ffdoc` project with embedded images and exports the same document to Markdown, DOCX and PDF through three exporters fed by one model. See [docs/editor.md](docs/editor.md) for the file format and an honest fidelity table per format.

Audio Chapters splits into a `<stem>_chapters/` folder and stream-copies cuts, so boundaries land on the nearest keyframe unless a format change forces a re-encode. Audio Tags reads metadata into `<stem>_tags.json` or writes `<stem>_tagged.<ext>`; the input is never modified and an unchanged file is skipped. See [docs/audio-chapters.md](docs/audio-chapters.md) and [docs/audio-tags.md](docs/audio-tags.md).

Audio Cleanup writes `<stem>_cleaned.<ext>`, Trim Silence writes `<stem>_trimmed.<ext>` and Audio Merge writes `<firstStem>_merged.<ext>`; all three always re-encode, never overwrite an input or existing output, and verify codec and duration with ffprobe before publishing. They probe the ffmpeg filter list and return typed `AUDIO_CLEANUP_FILTER_UNAVAILABLE`, `AUDIO_TRIM_SILENCE_FILTER_UNAVAILABLE` or `AUDIO_MERGE_FILTER_UNAVAILABLE` errors when a required filter is missing. Cleanup chains are deterministic: light `afftdn`, voice `highpass(80 Hz) + afftdn + acompressor`, podcast adds `agate`, and custom can combine `adeclick`, `bandreject` at 50/60 Hz, `afftdn` (strength 1..100 mapped to 1.0..30.0 dB noise reduction) and `agate`; each input is capped at 12 hours. Trim Silence uses silencedetect and a deterministic `atrim` + `asetpts` + `concat` graph with a 500-segment cap; when no silence is removable the file is still re-encoded unchanged with a `no_silence_removed` warning, and a fully silent file fails with `AUDIO_TRIM_SILENCE_NO_SPEECH`. Audio Merge takes 2–64 inputs in queue order (12-hour output cap) and decodes mixed formats into the first input's container: concat sums durations, mix uses `amix=...:duration=longest:normalize=0` (no automatic level normalization) and lasts as long as the longest input, with optional 0–60 s `afade` fades on the final stream.

Every batch-capable tool plans one output per input and reports partial success per item; PDF Merge, PDF Compare, PDF Page Labels, Image Compare, Video Merge, Images → PDF and PDF → DOCX are single-job operations. Download Media runs a link queue as one job: each link keeps its own kind and quality.

Video Enhance writes `<stem>_enhanced.<ext>` for each input and never overwrites the input or an existing output. WebM inputs stay WebM; MP4, MOV and MKV inputs save as MP4. Every frame is re-encoded with the shared video encoder defaults (x264 CRF 23 / VP9 CRF 32) and the audio stream is copied when the target container is compatible, otherwise it falls back to AAC or Opus re-encoding. Stabilization is a two-pass vidstab job: `vidstabdetect` writes a temporary `transforms.trf` inside a private workspace (removed on success, failure or cancellation) and the encode pass applies `vidstabtransform`, then denoise/deband/deflicker. Presets are fixed chains: `phone-shaky` = stabilize (shakiness 6, accuracy 15, smoothing 15) + light `hqdn3d`; `low-light` = strong `hqdn3d` + `deband`; `old-tape` = `yadif` + medium `hqdn3d` + `deflicker`; `banding` = light `hqdn3d` + `deband`; `custom` exposes stabilize/shakiness 1–10/smoothing 0–1000, denoise `off|light|medium|strong` (mapped to `hqdn3d`), deband, deflicker and deinterlace, and requires at least one effect. Each input is capped at 10 minutes and 1920 × 1080 (1080 × 1920 portrait). The ffmpeg filter list is probed before planning (`VIDEO_ENHANCE_FILTER_UNAVAILABLE` when a required filter is missing), every staged output is verified with ffprobe for duration and streams before publishing, and failures use typed `VIDEO_ENHANCE_*` codes without automatic retries; MCP exposes the tool through the `tool.video.` grant prefix.

Video Subtitles (`tool.video.subtitles`) runs fully in-process with no external tools and supports SRT, WebVTT and ASS/SSA inputs (`.ssa` normalizes to ASS output). Convert writes collision-safe `<stem>.<srt|vtt|ass>` (a `-2` suffix is used instead of overwriting, including same-format normalization); Retime writes `<stem>_retimed.<ext>` with `t' = t × scaleFactor + offsetSeconds` (offset ±3600 s, scale 0.1–10, at least one non-default, and any negative resulting timestamp is rejected with `VIDEO_SUBTITLE_RETIME_NEGATIVE`); Fix writes `<stem>_fixed.<ext>`, sorts cues by start, trims the earlier cue's end to the next cue's start on overlap, drops invalid/empty cues per option, and still writes a warned copy when nothing changed. Inputs are capped at 8 MiB, 100,000 cues and 16 KiB of text per cue; parsers tolerate UTF-8 BOM/CRLF and report malformed lines or ignored WebVTT NOTE blocks as per-cue warnings, while writers are deterministic UTF-8 with LF. Every output is re-parsed to verify validity before staged atomic publication, failures use typed `VIDEO_SUBTITLE_*` codes without automatic retries, and MCP exposes the tool through the `tool.video.` prefix. ASS formatting conversion is best-effort: ASS override tags are stripped for SRT/WebVTT, SRT/WebVTT styling tags stay as plain text in ASS, and ASS centisecond truncation is warned. There is no translation, no upload/cloud processing and no full subtitle editor in this version.

Video Remux (`tool.video.remux`) probes a video's streams with one ffprobe JSON call and rewrites the container without ever re-encoding video or audio: ffmpeg always uses `-c copy` for video and audio and only `mov_text` (MP4) or `webvtt` (WebM) can be used to convert subtitles. Options are strict JSON strings: `container` is `same` (default), `mkv` or `mp4`; `tracks` is `[{"index":0,"keep":true,"language":"eng","title":"..."}]` where indexes come from ffprobe (at most 64 streams; an omitted or empty `tracks` keeps every selectable stream, while a non-empty list keeps only the entries with `keep:true` in source index order; language/title overrides apply to video, audio and subtitle tracks and an omitted key inherits the source tag while an explicit empty string clears it); and `addSubtitles` is `[{"path":"/abs/sub.srt","language":"spa","title":"..."}]` for up to 16 `.srt`, `.vtt`, `.ass` or `.ssa` sidecars. The tool is single-job (one input video per run), writes collision-safe `<stem>_remux.<ext>` next to the input or in `outputDir`, maps every selected stream explicitly, preserves chapters with `-map_chapters 0` and global metadata with `-map_metadata 0`, and copies MKV attachments when the output stays MKV. Copy compatibility is checked before ffmpeg runs: MP4/MOV accepts h264, hevc, av1, mpeg4 and mjpeg video plus aac, mp3, ac3, eac3, alac, opus and flac audio; MKV accepts the common Matroska video codecs (h264, hevc, av1, vp8, vp9, mpeg4, mpeg2video, mjpeg, prores, theora, ffv1, vc1, wmv3, msmpeg4v3) and audio codecs (aac, mp3, ac3, eac3, alac, flac, opus, vorbis, dts, truehd, PCM) and copies SRT/ASS/VTT or bitmap subtitles; WebM (`same`) accepts vp8, vp9, av1 video plus opus and vorbis audio and converts subtitles to WebVTT; MP4 converts all text subtitles to mov_text (ASS/SSA styling is stripped with a warning) and rejects bitmap subtitles; MKV attachments are not available in MP4/MOV/WebM. Encrypted or unsupported inputs are rejected with typed `VIDEO_REMUX_*` errors. The output is staged beside the destination and verified with ffprobe (selected video/audio/subtitle/attachment counts and codecs, language/title tags, chapter count, and duration within tolerance) before atomic publication; verification failure never publishes a file. MCP exposes the tool through the `tool.video.` prefix and there is no automatic retry allowlist for remux failures.

Audio in Video measures the offset between a video and a separately recorded track instead of trusting a number: it reports confidence, the residual at head/middle/tail, and clock drift in ppm, and it offers section-based placement when a single offset cannot hold. Video is always stream-copied. See [docs/media-pack.md](docs/media-pack.md) for the sign convention, the measurement method and the limits.

Curated recipes compose the tools into outcomes: Email PDF, Web image set, Social clip, Clean scan, Burned-in subtitles, Archive document, ID photo and Scan to PDF. The ID photo recipe turns one portrait into a 300 DPI ID photo (AR, EU/Schengen or US) plus a 10 × 15 cm print sheet with cut guides; it is guidance, not a guarantee of acceptance by the issuing authority. See [docs/id-photo.md](docs/id-photo.md). Scan to PDF combines a set of scanned images into one searchable PDF, one image per page, and verifies the page count. Folder automations run an ordered chain of up to 10 recipe and organize steps when a matching file arrives; a rule can watch subfolders and filter by extension and file-name patterns.

DOCX → PDF renders with the bundled pure-Go engine, so no office suite is
installed or required. PDF/A export post-processes the rendered PDF with the
managed Ghostscript. Standard business documents convert with their text,
styles, tables and images; complex desktop-publishing layouts, exact
floating-shape wrapping and some SmartArt diagrams may differ from Word.

PDF Conformance inspects the same PDF/A claim without rewriting the file: the
built-in readiness check reports the XMP identifier, output intent, embedded
fonts, tagging, language and figure alt text, and veraPDF authoritative
validation runs the reference validator when it is installed. The built-in
result is not a certificate. See [docs/conformance.md](docs/conformance.md).

PDF/A Converter writes a new archival copy with Ghostscript for PDF/A-1b,
PDF/A-2b or PDF/A-3b, embedding an sRGB output intent, and validates the staged
result before publishing it: built-in readiness checks always run and veraPDF
authoritative validation runs when it is installed. Missing Ghostscript and
non-conformant output are typed failures; the input PDF is never modified.

PDF Redact writes a new `<stem>_redacted.pdf` copy with go-pdfgen's
content-level redaction engine. Terms, regexes and page regions
(`page,x,y,width,height` in unrotated page user space) are removed together
with metadata, annotations, forms, attachments, JavaScript and thumbnails; the
engine's verification must pass and the output is reopened before publishing.
Previews list bounded matches through `pdfedit.FindMatches` without writing any
file, and a blocking confirmation names the irreversible changes before a run.
A configured term or regex with no match fails that item with
`PDF_REDACT_NO_MATCHES` (a stripped hidden layer counts as effective redaction
for text targets; region-only jobs still run and warn when nothing
intersected). Encrypted PDFs, Type3 or vertical text, unsupported images or
inline images and hidden optional content (unless `stripHiddenLayers` is on)
fail closed with typed `PDF_REDACT_*` errors, and `tool.pdf.redact` is denied by
default in MCP. Redaction terms, regexes and page targets are never remembered,
persisted or written to presets or the last-request snapshot.

Image Compare compares two images (base first, revised second) with go-vips,
writes a deterministic `report.json` with MAE, RMSE, PSNR, SSIM, differing pixel
count, ratio and bounds, and writes `diff.png` (red changed pixels on white)
only when pixels exceed the threshold. A dimension mismatch is reported as
`sizeMismatch` with both dimensions and no metrics or diff image. The
collision-safe `<baseStem>_compare/` folder is verified before publishing and
never overwrites an existing folder.

### Photo restoration (faces)

`tool.image.restore` restores faces in PNG, JPG and WebP photos locally (single and batch, up to 64 MP). The embedded Python bridge runs in the shared managed ONNX environment, detects faces with the pinned YuNet model and its 5-point landmarks, aligns each 512×512 FFHQ crop, runs RestoreFormer++ and requests only output index 0 (clipping the unclipped `[-1, 1]` result), then inverse-warps the restored crop and composites it with a feathered mask scaled by `blendPercent` (0–100, default 70). Faces smaller than 32 px or below score 0.6 are skipped, at most 10 faces are restored per photo, original dimensions and alpha are preserved, and pixels outside the faces are left untouched. Outputs are collision-safe `<stem>_restored.<ext>` files staged and verified before atomic publication; failures use typed `IMAGE_RESTORE_*` codes with no automatic retry allowlist, and MCP exposes the tool through the `tool.image.` prefix.

The model is the pinned community ONNX export `restoreformer_pp_fp16w.onnx` from `Saimon8420/restoreformer-pp-web` at revision `9e5912e04026135bc1a7c8557a2da66f521a7b8e`: 147,524,528 bytes (about 148 MB), SHA-256 `1242189ac358f6eb05952f82c2a8ed01c0b03f2c0a6da1fe0f495128fe3d8d8a`. The toolchain downloads it only on consent, verifies size and checksum, and reuses the existing shared ONNX venv (onnxruntime, numpy and Pillow; no new Python dependencies). **License/dataset caveat:** RestoreFormer++ code is Apache-2.0, but the weights were trained on FFHQ, whose dataset terms are CC BY-NC-SA; the model is disclosed as non-commercial provenance and the pinned hash fixes exactly which community export is fetched. On CPU, expect roughly 4–6 seconds per face plus detection time and about 2.3 GB RSS while restoring. **Limits:** this slice restores faces only; denoising, scratch removal, object erase and colorization are not implemented yet. Restoration is generative and can change a person's identity or invent facial detail; check results and keep the original photo. `blendPercent` 0 keeps the original pixels and 70 is the conservative default.

### Photo object erase (LaMa inpainting)

`tool.image.erase` erases objects from a single PNG, JPG or WebP photo locally (up to 64 MP). The page shows the photo preview and lets you drag normalized rectangular regions (1–20 per image) over the objects to remove; the `regions` option is a strict JSON string array of `{x,y,w,h}` values in 0..1 that stay inside the image. Pixels outside the regions are left untouched. The embedded Python bridge runs in the shared managed ONNX environment, builds a full-resolution binary mask (rectangles dilated by 6 px; edge feathered inward by 8 px when compositing), then uses LaMa's fixed 512×512 input with a crop strategy: when the mask bounding box plus 64 px of context fits inside 512×512 it crops that region, runs LaMa and resizes the result back; otherwise it downscales the whole image to 512×512, runs LaMa and resizes back. The model input is RGB float32 NCHW in `[0, 1]` plus a mask with `1.0` = hole; the fixed output is RGB float32 in `0..255` (clipped and rounded to uint8). Alpha is preserved for PNG/WebP and flattened on white for JPEG. Outputs are collision-safe `<stem>_erased.<ext>` files staged, verified for dimensions/format and published atomically; failures use typed `IMAGE_ERASE_*` codes with no automatic retry allowlist, and MCP exposes the tool through the `tool.image.` prefix.

The model is the pinned LaMa fp32 ONNX export `lama_fp32.onnx` from `Carve/LaMa-ONNX` at revision `c3c0c9e468934d62e79c329e35d82dd09ff8c444`: 208,044,816 bytes (about 208 MB), SHA-256 `1faef5301d78db7dda502fe59966957ec4b79dd64e16f03ed96913c7a4eb68d6`. The toolchain downloads it only on consent, verifies size and checksum, and reuses the existing shared ONNX venv (onnxruntime, numpy and Pillow; no new Python dependencies). **License/dataset caveat:** LaMa code and weights are Apache-2.0, but the network was trained on Places2, whose dataset terms are academic/non-commercial; the pinned hash fixes exactly which community export is fetched. On CPU, expect roughly 4–6 seconds per pass and about 0.9 GB RSS while inpainting. **Limits:** rectangular regions only (brush/freehand masks are deferred), one image per job, no video erase yet, and the 512×512 model input means large photos are downscaled when the masked area with context does not fit in a 512 px crop. Erasing is generative: it can alter nearby texture or invent plausible surroundings; check every result and keep the original photo.

PDF Page Labels sets or clears the catalog `/PageLabels` number tree with
strict JSON ranges (`startPage` is 1-based, styles `D`, `R`, `r`, `A`, `a` or
empty for prefix-only, optional `startNumber`). The range list is capped at 100
entries and 64 KiB, validated against the real page count, written to a
collision-safe `<stem>_labels.pdf` copy and reopened to verify the stored labels
before publishing. Encrypted PDFs fail with `PDF_PAGE_LABELS_ENCRYPTED`.

PDF Repair opens readable files and copies them unchanged, recovers damaged
files with go-pdfgen's bounded repair parser and reports recovered pages,
objects and warnings, and falls back to a Ghostscript `pdfwrite` rewrite only
when native repair fails and Ghostscript is available. Encrypted and
zero-page inputs are refused with typed errors; the original file is never
overwritten.

PDF E-Invoice reads the Factur-X or ZUGFeRD CII XML inside a PDF, names the
profile, parses the parties, lines, tax breakdown and totals, and re-adds the
arithmetic. It is a structural and arithmetic inspection, not an EN 16931 or
Schematron certification, and it never rewrites the PDF. See
[docs/einvoice.md](docs/einvoice.md).

PDF Sign adds a PAdES B-B detached CMS signature with a local PKCS#12/PFX or
PEM certificate and private key, invisible or with a simple visible signature
box. The produced bytes are verified before publishing and the input PDF is
never modified. Passwords are used for the run only and never reach the plan,
results, events, history, logs or MCP audit. PAdES B-B has no trusted timestamp,
countersigning, certification signatures or network revocation check.

PDF Verify Signature inspects every signature in a PDF and writes a JSON report
next to it: signer subject and issuer, serial, signing time, digest algorithm,
SubFilter, signature and digest validity, signed attributes, certificate
validity at signing time, document coverage and trailing changes, structured
warnings, and chain trust against an optional PEM trust bundle. It never
rewrites the input PDF.

Secure Shred overwrites regular files with cryptographically random bytes in
bounded chunks, fsyncs each pass, truncates to zero, renames the file to a
random name in the same directory and removes it. It refuses symbolic links
without following them and refuses directories; the preview names every file
and the run requires a blocking confirmation and a strict `confirm` boolean
(`fileforge-cli run tool tool.files.shred --input FILE --option confirm=true`,
with optional `passes=1..3`, default 1). **No overwrite can guarantee erasure
on SSDs with TRIM, copy-on-write or journaled filesystems, RAID, snapshots or
backups**; the UI and README state that caveat. "Securely empty trash" in
Settings applies the same overwrite-before-remove to regular files in the app
trash, removes trashed symlinks and folders, clears trash references like Empty
Trash, and shows the same caveat.

Encrypt and Decrypt use `age` (`age-encryption.org/v1`) with streaming writes to
a staged temporary file and an atomic publish that never overwrites an existing
file. Encrypt takes a passphrase or an X25519 public key (`age1...`), writes a
collision-safe `<stem>.age`, and streams-decrypts the staged ciphertext to prove
it opens before publishing. Decrypt accepts `.age` files (or files with a valid
age header), writes the stripped name or `<stem>_decrypted` collision-safely,
uses a passphrase or the path to a local identity file containing
`AGE-SECRET-KEY-...` (the path only; the file is read during execution), and
verifies the published output. There is no passphrase recovery and no key
management: losing the passphrase or identity file makes the data unrecoverable.
age encrypts file contents only, so names and sizes stay visible. Passwords and
identity contents are never persisted, remembered, written to presets, history or
logs, and both tools are non-remembered; `tool.files.*` stays hidden from MCP.

Split File (`tool.files.split`) splits any regular file (single or batch, up to 100 inputs) into a collision-safe `<stem>_parts/` folder beside the input or inside `outputDir`. The strict `partSizeBytes` option defaults to 16 MiB, accepts whole bytes from 1 KiB to 8 GiB and caps each file at 10,000 parts. Parts are named `<stem>.partNNN` with a zero-padded width of at least three digits that widens when the part count needs more (`.part1000` for 1,000 parts), so lexical order always matches numeric order. A deterministic `<stem>.parts.json` manifest lists `format` (`fileforge-split-parts`), `version` (1), `originalName`, `sizeBytes`, `sha256`, `partSizeBytes`, `partCount` and `parts: [{name,sizeBytes}]`; no timestamps or host paths make it into the JSON. The source is streamed in 1 MiB chunks, parts and manifest are written to a private staging folder, fsynced, re-read to verify every part size, count, total size and the reassembled SHA-256, and only then renamed into place; failures or cancellation leave no partial output. Directories and symbolic links are refused with typed `FILES_SPLIT_*` codes, outputs never overwrite inputs or existing folders, and existing names get a `-2` suffix. Join Parts (`tool.files.join`) takes any one `.partNNN` file (typically `.part001`) and discovers sibling parts in the same folder, requiring contiguous numbering starting at 1. When `<stem>.parts.json` exists it is parsed strictly and must match the manifest format, expected part names and sizes, total size and combined SHA-256; the output name comes from the sanitized `originalName` (no path components). Without a manifest it still joins contiguous numeric parts, derives the output name by stripping `.partNNN`, and warns that no SHA-256 check is available. The output goes to the parts folder or `outputDir`, is collision-suffixed instead of overwriting, and is staged with 1 MiB streaming copies, fsynced, re-opened to verify size and SHA-256 (when the manifest is present) and published atomically; mismatches remove the staged file and fail with typed `FILES_JOIN_*` codes. Both tools are hidden from MCP through the `tool.files.` deny prefix and have no automatic retry allowlist.

Metadata Scrub inspects queued JPG/PNG/WebP images, PDFs and DOCX documents
with a read-only local report of EXIF/GPS/XMP/IPTC, PDF Info/XMP/JavaScript/
forms/annotations/attachments/thumbnails and DOCX properties/comments/
revisions/hidden text/rsids/customXml/thumbnails. The scrubber writes
`<name>_clean.<ext>` copies with privacy-max defaults, optional advanced keep
flags, staged atomic publishing, re-inspection of the produced bytes and a
per-file report; the input is never modified. Encrypted PDFs are refused
(decrypt them with PDF Protect first), TIFF/GIF are inspect-only, and video or
audio metadata is a deferred follow-up slice.

### Local content search

Library Search (`/search`, not a conversion tool) builds a local full-text
index of folders you choose with SQLite FTS5 through the pure-Go
`modernc.org/sqlite` driver. The index lives at
`os.UserConfigDir()/fileforge/search_index.db` (with the same repo-local
fallback as the other stores) in WAL mode. **Everything stays on this device:**
no content or path is uploaded, no network request is made, and source files
are never modified. **Clear index** deletes every configured root, indexed row,
extracted text and search metadata, then vacuums the database; it requires a
blocking confirmation and never touches the source files.

Supported text-layer formats: UTF-8 text (`.txt`, `.md`, `.markdown`, `.log`,
`.csv`, `.tsv`, `.tex`), HTML (`.html`, `.htm`, scripts/styles stripped), EPUB
(OPF spine order), DOCX (body text via `go-docx`), PDF text layer (via
`go-pdfgen/pdfedit` `ExtractText`) and subtitles (`.srt`, `.vtt`, `.ass` cue
text via `internal/subtitles`). Unknown extensions, binary files (NUL bytes or
invalid UTF-8), symlinks, hidden/temp names (`.*`, `~$*`, `*.tmp`, `*.part`,
`*.crdownload`, `*~`), system folders, and the index's own configuration
folder are skipped. Roots cannot duplicate or overlap each other; removing a
root deletes its indexed files and documents. Indexing is incremental by size
and modification time (unchanged indexed rows are not re-extracted; error rows
are retried), changed files replace their old document, deleted files are
removed, and a missing root is reported as a warning while its rows are kept.
Indexing and querying run in bounded batches on a single writer with WAL reader
connections, so search stays available during an index run. Per-file problems
(encrypted PDF, corrupt DOCX/EPUB/PDF, oversized or invalid subtitle) are stored
as typed skipped/error rows and never abort the run.

Limits: 50 MiB per source file, 2 MiB of searchable text per document (larger
texts are truncated and flagged), 500 PDF pages per document, 8 MiB/100,000
cues/16 KiB per cue for subtitle parsing, 200,000 files per run and depth 32.
Extraction uses up to `min(4, NumCPU/2)` workers and commits 250 rows per
transaction. Queries are bounded to 512 characters and 16 terms, combine terms
with AND by default, support `"exact phrases"` and leading `-` negation, return
at most 200 hits per page (default 50, offset capped at 10,000), and cap the
reported total at 10,000. FTS5 uses `unicode61` with `remove_diacritics 2` so
`cafe` matches `café`; prefix indexes are omitted because queries match whole
tokens, and snippets are capped at 600 visible runes with highlighted matches
rendered as text spans (never HTML). **OCR is deferred:** scanned PDFs with no
text layer are skipped with the recorded reason `SEARCH_PDF_NO_TEXT` instead of
running external OCR during indexing; make them searchable with PDF OCR first
if needed. **Corrupt or incompatible index recovery:** if SQLite cannot open or
migrate the file, the old file (and its WAL sidecars) is renamed to
`search_index.db.corrupt-<timestamp>` and a fresh empty index is created with a
visible warning in the status and page; the app never crashes on a bad index.

## Background tasks

Tool jobs and recipe runs keep running when you switch tools. The Activity button in the topbar shows how many tasks are running and opens a drawer with their stage, progress, elapsed time, ETA, cancel and open actions. When a task finishes, the app shows an in-app toast and, if the window is in the background, a desktop notification. Recently finished jobs survive an app restart.

The drawer is event-driven: it seeds once from `ListJobs` and then follows `jobs/progress`, `jobs/state`, `recipes/progress` and `recipes/state` events. Pages subscribe to the same events instead of polling, and the elapsed-time label ticks locally without touching the backend.

Closing the window while a job or recipe is running keeps the process alive in the tray instead of killing the work. The tray menu lists active tasks with show and cancel actions, and the window title and tray tooltip carry the running count. An idle close quits; quitting is always explicit from the tray or the app menu.

## Workbench capabilities

- **Trash and job history:** Settings → Trash and history lists finished jobs with open, reveal, undo and restore actions. It shows the trash size read from disk and empties the trash only after an explicit confirmation; a separate "Securely empty trash" confirmation overwrites trashed regular files before removal and warns that SSDs/TRIM, copy-on-write or journaled filesystems, RAID, snapshots and backups may retain copies.
- **Remembered options:** tool pages with durable options restore the last values used for that tool. The store is versioned per tool and validates the stored shape on read, so a corrupt or outdated payload falls back to defaults instead of breaking the form.
- **Named presets:** Image Compress, Image Resize, Video Convert and PDF Optimize save the current options as a named preset, then apply, rename, delete, export and import them (`.ffpreset.json`). Applying re-plans and never runs; every option key is validated against the tool catalog, passwords and destinations are refused, and the headless CLI can run a tool from a preset with `--preset`. See [docs/presets.md](docs/presets.md).
- **Automation step chains:** a folder rule is an ordered list of 1–10 steps. A `recipe` step runs through the recipe/jobs engine and replaces the current files with its outputs; an `organize` step moves each current file into its target folder, applying folder/name templates and a skip or `-2`/`-3` suffix collision policy. A failure, an organize skip or a step with no output stops the chain and keeps files already created or moved in place (there is no rollback); run history and `automation/run` events record the ordered per-step status, outputs, warnings and errors. `DeleteSource` deletes the watched source only after every step succeeds and the source fingerprint is unchanged. A rule with any organize step cannot be enabled until a preview of the exact configuration (steps, templates, tokens and conditions) is stored; the preview simulates recipe plans and organize moves without touching files, and the hash covers the whole functional rule. Persisted rules use one flat `automation_rules.json` shape without a version key or versioned filenames; a legacy single-action root rule is normalized once into a one-step rule and the file is rewritten in place.
- **Automation content conditions and naming tokens:** a folder rule can require size bounds, PDF text (`pdftotext`) or OCR text (`tesseract`, opt-in and capped at 20 pages per file). Matching is case-insensitive, every entry must match, caps are enforced in the editor and backend, and a missing binary is a typed dependency error in the rule and the run log instead of a silent no-match. Organize templates accept `{name}`, `{ext}`, `{year}`, `{month}`, `{date}`, `{title}` plus content-derived `{docTitle}` (first non-empty line), `{docDate}` (first recognizable date as `YYYY-MM-DD`) and `{firstLine}`, each capped at 80 characters and derived from the same cached extraction shared with content conditions and across organize steps; missing `pdftotext`/`tesseract`/`pdftoppm` is a typed dependency error when enabling, and preview defers tokens it cannot resolve yet. See [docs/automation-conditions.md](docs/automation-conditions.md).
- **Scanned-document template:** Automations → "Start from a template" installs two disabled multi-step rules into a chosen folder: images become a searchable PDF through `recipe.scan_to_pdf`, PDFs go through Clean scan, and each rule then organizes its outputs into `<watchDir>/scanned` without deleting the originals. The folder is validated, names are suffixed on a second install, and a missing tesseract is reported as a warning at install time and a typed dependency error when enabling. Scanner drivers (WIA/SANE/TWAIN) are an explicit non-goal. See [docs/scan-intake.md](docs/scan-intake.md).
- **Run again:** Image Compress, PDF Optimize, DOCX → PDF and Video Transcribe store the last submitted request and offer "Run again with the same settings", which re-plans the same inputs and produces a collision-safe new output.
- **Drag reorder:** PDF Merge, Video Merge and multi-input recipes accept drag reordering. The move-up/move-down buttons remain as the keyboard-accessible fallback.
- **Document thumbnails:** DOCX and Markdown inputs render a first-page thumbnail through the same in-process document engines as the conversion tools, then the shared PDF preview pipeline (`pdftoppm`). Oversized or corrupt documents degrade to the typed "no preview" state instead of failing the card.
- **Capability panel:** Settings → Tools & Models reports every dependency it can detect — `pdftoppm`, `tesseract`, `pdftotext`, `gs`, `7z`, `ffmpeg`, `ffprobe`, `libvips`, HEIC/HEIF read, AVIF read/write, `cwebp`, `pdf2docx`, `yt-dlp`, Deno, background removal, the upscale engine and both upscale models, the face detection pack, the face restoration pack, the object erase pack, and Whisper — with install guidance for each missing one.
- **Document editor:** write and lay out a document with headings, lists, tables, images, paragraph styles, a cover page, an automatic table of contents, section numbering, footnotes, page setup and a header/footer, then export it to Markdown, DOCX or PDF. It imports existing Markdown and DOCX files (reporting everything it cannot preserve), keeps self-contained `.ffdoc` projects with embedded images, and autosaves drafts locally (`docs/editor.md`).
- **Markdown export reports what it lost:** DOCX, HTML and EPUB convert through the canonical document model; PDF reads the `pdftotext` text layer and only OCRs a scanned page when the user enables it. The result carries per-feature counts parsed back with goldmark (headings, tables, images, links, lists, code blocks) plus explicit warnings for every dropped style, reconstructed table, detected column layout and OCR page. Images are content-hash deduped into `<name>_assets/` and every link is verified to resolve. See [docs/doc-to-markdown.md](docs/doc-to-markdown.md).
- **Archives stay honest:** ZIP, TAR and TAR.GZ create and extract natively; 7z, RAR, split volumes, AES-256 ZIP and `7z t` are detected from the host's 7-Zip binary and refused with a typed dependency error when it is absent. Extraction proves zip-slip safety, applies entry/size/ratio caps, never overwrites a file, and can test an archive without writing anything. Passwords never reach plans, results, events, history, logs or the MCP audit. See [docs/archive.md](docs/archive.md).
- **Library scans are read-only and bounded:** the Library page finds exact duplicates, perceptually similar images and videos, the largest files with a per-folder rollup, files that fail their decode probe, empty files (regular 0-byte files), empty folders (nested folders with no files or non-empty subfolders, deepest first; the scanned root itself is never reported), temporary files (conservative suffix list `.tmp`, `.temp`, `.bak`, `.old`, `.part`, `.partial`, `.crdownload`, `.download`, `~`, `.swp`), invalid symlinks (broken or looping links, never followed), wrong extensions (a small pure-Go magic sniffer reading at most 4096 leading bytes, only when both the format and extension are known) and disk usage (a read-only treemap of one folder at a time: sizes are apparent regular-file sizes from stat, hardlinks are counted once per path, sparse files use their apparent size, symlinks and special entries are skipped and never followed, hidden and temporary names follow the same rules as the other Library modes, unreadable paths become warnings, and the walk uses the 500,000-file cap while the stored tree is capped at 200,000 nodes). Each folder lists its 100 largest children (ties by path) and aggregates the rest into an "other" bucket; deeper folders are fetched lazily with `GetDiskUsageChildren` against the retained scan tree. The plan shows those limits before anything is read, and disk usage results do not use cleanup. Similarity uses a 64-bit dHash on a 9×8 thumbnail with an adjustable Hamming threshold; groups show every distance, the representative and the matched video timestamps. Broken files always carry a typed reason. The plan shows the caps (500,000 files walked, 5,000 images / 500 videos per run, 20 GiB hashed, 500,000 findings) before anything is read, and scans never delete, move or write. **Cleanup is a separate explicit step:** `PlanCleanup` is a read-only dry run with counts, bytes, a bounded preview and skip warnings; `ExecuteCleanup` re-checks size+mtime fingerprints and reference paths, moves selected files and symlinks to the app Trash (empty folders are removed only when still empty and recreated on restore), never overwrites trash collisions, caps one run at 10,000 items and records a single `library.cleanup` history entry so Trash and history restores it or Empty trash permanently removes it. Group keep policies (oldest/newest/largest/smallest/shortest path) and reference paths that are never trashed are supported. **Deferred:** hardlink/symlink replace actions, a permanent-delete cleanup action, and similar-audio grouping. See [docs/similarity.md](docs/similarity.md).
- **Open with FileForge:** the Windows installer and the Linux packages register the curated file types above, and an OS launch opens the matching tool with every selected path already queued. Unknown extensions fall back to the tool catalog. Linux intake is cold-start only, and macOS packaging is not shipped yet. See [docs/os-integration.md](docs/os-integration.md).
- **One run pipeline:** every tool page uses `ToolRunController` for plan → run → observe → verify → undo, and one shared status vocabulary (`frontend/src/app/utils/job-status.ts`) renders job states consistently in the job card, activity drawer, result card and Home.
- **Insights:** the dashboard charts files, bytes, speed, reliability and an estimated time saved from an aggregate kept on this machine. Settings → Local statistics turns recording off, clears the data after a blocking confirmation, and exports any range as JSON or CSV. The aggregate never stores paths, file names or contents.

## Stack

- **Backend:** Go 1.26 + Wails v3.1 (stable), typed Wails services and generated TypeScript bindings
- **Job engine:** one queue with per-class concurrency, cancellation, retries, persistence and typed events
- **Frontend:** Angular 22, standalone components, TypeScript 6 strict
- **Styling:** Tailwind CSS v4 + a token-based design system (`frontend/src/styles.css`)
- **Icons:** in-repo Lucide SVG renderer using bundled Lucide node data (ISC license, `frontend/src/app/ui/icons/LICENSE`)
- **Fonts:** Archivo Variable, Instrument Serif, IBM Plex Mono (bundled via `@fontsource`, no CDN)
- **Tests:** 2,569 Go test functions in the repository; Vitest browser mode (1,590 tests)

## Quick start

```bash
# Install frontend dependencies
cd frontend && npm install

# Run the desktop app in dev mode (frontend + Wails)
task dev

# Production build
task build

# Headless CLI for the host (bin/fileforge-cli)
task build:cli

# Optimized Windows installer + portable ZIP and Linux AppImage
task package

# Package only the current OS
task package-native

# Full Linux package set (AppImage, deb, rpm, aur)
task package-linux-full
```

### Version identity

`internal/version` holds `Version`, `Commit` and `BuiltAt`. Every build path
(`Taskfile.yml`, the Linux/Windows/macOS Taskfiles and
`scripts/build-windows.sh`) calls `go run ./scripts/versionflags` and passes the
printed `-X` flags to `go build`, so one helper stamps both the desktop app and
the CLI.

- **Version:** `git describe --tags --always --dirty` when git is available.
  A source tarball with no `.git` falls back to the `version` in `wails.json`.
- **Commit:** `git rev-parse --short HEAD`, or `none`.
- **Build time:** the current UTC time at build, in RFC 3339 format.

`wails.json` stays the release-facing version. `build/config.yml` and
`build/windows/info.json` mirror it for the Wails and Windows metadata; bump all
three together when cutting a release and let the git tag provide the compiled
identity. `internal/version` has a test that fails when those three copies
drift, and, when a release version is injected, when it does not match
`wails.json`. Development builds and dirty trees keep `dev`/`none`/`unknown`
and `version.IsRelease()` returns false, so a future updater can refuse to
compare them.

The Windows build and the Windows install layout are documented in
[docs/windows-build.md](docs/windows-build.md).

## Release artifacts

`task package` builds the Windows artifacts and the Linux AppImage from Linux
in one run: the optimized Windows installer and portable ZIP (both cross-built),
the optimized AppImage, and the headless CLI.

| Artifact | Size |
| --- | --- |
| `bin/fileforge-desktop-amd64-installer.exe` | ~25.5 MiB |
| `bin/fileforge-desktop-windows-amd64.zip` | ~41.9 MiB |
| `bin/fileforge-desktop-x86_64.AppImage` | ~121.8 MiB |
| `bin/fileforge-cli` | ~27.9 MiB |

`fileforge-cli` is the headless CLI built from `cmd/fileforge-cli`. It runs the
same tools and recipes as the desktop app without booting Wails. It ships per
platform:

| Platform | Where the CLI ships | Installed path |
| --- | --- | --- |
| Windows | inside the installer and the portable ZIP (`FileForge Desktop/fileforge-cli.exe`) | `%ProgramFiles%\FileForge\FileForge Desktop\fileforge-cli.exe` |
| Linux (AppImage) | `bin/fileforge-cli`, beside the AppImage | wherever the two files are copied together |
| Linux (deb/rpm/arch) | inside the package | `/usr/local/bin/fileforge-cli` |

The Linux CLI is deliberately **not** embedded in the AppImage: the generated
`AppRun` launches the desktop app only, so a second binary inside the bundle
would be unreachable. Run it from the extracted directory instead.

### MCP server

`fileforge-cli mcp serve` exposes the toolbox to MCP clients (Claude Desktop,
Cursor, OpenCode, any stdio client) with terminal-managed folder and per-tool
grants. The server offers eight tools — `list_tools`, `plan_job`, `run_job`,
`job_status`, `cancel_job`, `list_recipes`, `plan_recipe`, `run_recipe` — with
progress notifications and request cancellation on stdio. Nothing it exposes
moves or deletes existing files. Prefer `plan_*` before `run_*`: the plan shows
the exact destination without writing anything.

```bash
fileforge-cli mcp allow ~/Documents/Exports   # grant a folder first
fileforge-cli mcp list tools                  # review allow/deny tool grants
fileforge-cli mcp deny tool.pdf.protect       # deny a tool or domain
```

An empty allowlist denies everything, paths are resolved through symlinks before
the check, a deny entry wins over an allow entry, and `tool.files.*`,
`tool.pdf.protect`, `tool.pdf.redact` plus `tool.pdf.sign` are denied by default. Every run is appended to
`mcp_audit.log` without option values. No MCP tool can grant permissions; only
the terminal can, and clients must be restarted to reload grants. See
[docs/mcp.md](docs/mcp.md) for client configuration, the grant schema, progress
and cancellation, and the limitations.

The Windows build cross-compiles the pure-Go desktop exe and CLI with
`CGO_ENABLED=0` (no libvips or MinGW toolchain), writes the portable ZIP with
maximum deflate, and uses a 64 MB LZMA dictionary for the installer. The CLI is
staged next to the desktop exe, installed by NSIS into the same folder and
picked up by the portable ZIP. The Linux build post-processes the generated
AppImage (`scripts/optimize-appimage.sh`): it removes the unused GTK3/WebKit2GTK
4.1 stack and the GObject-introspection typelibs, then repacks with zstd. Set
`OPTIMIZE_APPIMAGE=0` to keep the generated AppImage unchanged.

### Windows installer

`bin/fileforge-desktop-amd64-installer.exe` is a branded NSIS wizard for
non-technical users: Welcome, Components, Destination Folder, Install and
Finish. It installs for all users, keeps the desktop and Start Menu shortcuts
optional (both selected by default), remembers the previous destination and
offers to launch the app on Finish. The welcome and header bitmaps are
generated by `scripts/generate-installer-assets.sh` from `build/appicon.png`;
the BMPs are committed, so ImageMagick is only needed when the artwork changes.

The uninstaller removes the application, shortcuts, the managed toolchain
(FFmpeg, Tesseract, Poppler, Ghostscript, Python, Whisper, models and the
background-removal pack), settings, job history, app trash, the preview cache
and the app's WebView2 profile for the current Windows user. Your converted
files are never deleted, and the shared Microsoft Edge WebView2 runtime stays
installed for other apps.

Builds are unsigned. Code signing with `signtool` is a release follow-up;
unsigned builds are fine for local testing and internal distribution.

`task dev` delegates to the `wails3` binary from `PATH`. Install the CLI once with:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

Then run it directly when needed:

```bash
wails3 dev -config ./build/config.yml -port 9245
```

### Frontend only

```bash
cd frontend
npm run dev        # Angular dev server on :4200
npm run build:dev  # development build
npm run build      # production build
```

The Angular dev server is useful for UI work, but Wails IPC is unavailable there. Pages fall back to the static tool registry and show a `Preview only` runtime state.

## Tests

```bash
task verify           # go build ./..., go vet ./..., go test ./...
task verify:frontend  # npm run build + Vitest browser suite (1,590 tests)
task verify:all       # both gates
```

The suite currently holds 2,569 `Test*` functions.

`task verify:frontend` runs `scripts/verify-frontend.sh`, which resolves a Chromium-based browser automatically: it honors `CHROME_BIN` when set and otherwise looks for `brave`, `brave-browser`, `chromium`, `chromium-browser`, `google-chrome`, or `google-chrome-stable` on `PATH`. Vitest browser mode runs on that executable through the Playwright provider.

Override the browser explicitly when needed:

```bash
CHROME_BIN=/usr/bin/brave task verify:frontend
```

Frontend only:

```bash
cd frontend
npm run build
npx ng test --watch=false
```

Run one spec:

```bash
cd frontend
npx ng test --watch=false --include src/app/components/home/home.spec.ts
```

Coverage with enforced thresholds (configured in `frontend/angular.json`):

```bash
cd frontend
npm run test:coverage
```

Go tests:

```bash
go test ./... -count=1
go test -race ./internal/app ./internal/jobs ./internal/pdf/... -count=1
```

### Audit

```bash
task audit
```

`task audit` runs `scripts/audit.sh`, which checks the Go app packages with `staticcheck` (`./cmd/...`, `./internal/...`, `./scripts/...`), runs `govulncheck ./...`, writes an informational `deadcode` report scoped to the application, and runs `npm run lint` (`oxlint src`) in `frontend/`.

It requires `staticcheck` and `govulncheck` on `PATH`; `deadcode` is optional and the report is skipped when it is absent. Install them with:

```bash
go install honnef.co/go/tools/cmd/staticcheck@latest
go install golang.org/x/vuln/cmd/govulncheck@latest
go install golang.org/x/tools/cmd/deadcode@latest
```

The deadcode report is informational because RTA reports interface implementations and test seams as unreachable. The standalone libraries (`github.com/IvanDec0/go-docx`, `github.com/IvanDec0/go-pdfgen` and `github.com/IvanDec0/go-vips`) are maintained in separate repositories and are outside this gate.

## UI architecture

The app is a single workbench shell with a persistent navigation rail, a command palette, and tool pages built from one composition recipe.

- **Design system:** `frontend/src/styles.css` — semantic tokens for dark/light themes, typography, surfaces, buttons, fields, banners, badges and page composition. Existing Tailwind gray/blue/amber/red/slate utilities are remapped to these tokens, so every screen follows the active theme.
- **Shell:** `frontend/src/app/app.ts|html` — brand rail grouped by domain, top bar with breadcrumb, `Ctrl/Cmd+K` palette trigger, theme toggle and runtime status.
- **Command palette:** `frontend/src/app/components/command-palette/` — recent tools, grouped results, full keyboard navigation.
- **Tool registry:** `frontend/src/app/config/tools.ts` + `services/tool-registry.service.ts` — the single source of truth for routes, names, descriptions, icons, formats and keywords.
- **Theme:** `frontend/src/app/services/theme.service.ts` — persists `ff-theme`, follows the OS on first load.
- **Recent tools:** `frontend/src/app/services/recent-tools.service.ts` — last four destinations, persisted locally.
- **Shared components:** `components/file-drop`, `components/tool-flow/file-queue`, `components/tool-flow/output-plan-card`, `components/tool-flow/result-card`, `components/job-card`, `components/activity-panel`, `components/settings/trash-history`, `components/toast-host`.
- **Run lifecycle:** `frontend/src/app/utils/tool-run-controller.ts` — one plan → run → observe → verify → undo pipeline, plus the intake, progress, cancellation and resume helpers that every tool page used to copy.
- **Status vocabulary:** `frontend/src/app/utils/job-status.ts` — the single mapping from backend job status to label and tone for the job card, activity drawer, result card and Home.
- **Option memory:** `frontend/src/app/utils/tool-options.ts` — versioned per-tool option stores on top of `PreferencesService`; `LastRequestService` keeps the last submitted request for "Run again" on the four tools that expose it.
- **File-first tool flow:** drop/choose files → file cards → preset or advanced outcome → `OutputPlanCard` with the exact destination → one primary action → `ResultCard` with open/reveal/retry and, where available, "Run again with the same settings". Backend `PlanJob` is the source of truth; there is no separate Validate step and no free-text output path.
- **Page recipe:** `.page` → `.page-head` (eyebrow, title, subtitle) → `.panel` sections → `.field`/`.input` forms → `.banner` messages → `.btn` actions.

See [`docs/ui-ux.md`](docs/ui-ux.md) for the token contract, page conventions and a checklist for adding a tool.

## Project structure

```
main.go                          Wails bootstrap, service registration, asset embedding
internal/
  app/                           Composition root + Wails services + desktop lifecycle
    tool_service.go              Catalog, plan, run, cancel, status, verify, history, undo/restore
    recipe_service.go            Recipe list, plan, run, status, cancel
    automation_service.go        Rules CRUD, enable/disable, status, runs, template install
    toolchain_service.go         Toolchain status, install, cancel
    preview_service.go           Image/PDF/video/document preview jobs
    system_service.go            Dialogs, open/reveal, inspect, media, notifications
    events.go, eventbus.go       Typed event registration and injection
    tray.go                      Tray menu, close-to-hide, running-task count
    tray_platform_linux.go       StatusNotifierWatcher availability probe
  jobs/                          Priority queue, class limits, job state machine, persistence
  services/                      Job execution facade: plan, run, verify, history, activity
  recipes/                       Curated recipes and step execution on the job engine
  automation/                    Watchers, recursive/pattern matching, templates and rule/run stores
  preview/                       Preview jobs, document thumbnails and cache
  toolchain/                     Installer, pinned downloads and layout
  capabilities/                  Runtime dependency detection for the Settings panel
  verify/                        Output verification and target-size checks
  jobhistory/                    Job history, undo/restore and app trash
  inspect/                       Input inspection for file cards
  outputplan/                    Collision-safe output naming
  registry/                      Tool registry instance
  media/                         Token registry and streaming server
  image|pdf|video|doc/           Per-domain tools, engines and tests
  tools/                         Tool contract and shared tool helpers
  platform/                      Shared adapters
    fsx/                         Atomic file ops, unique paths, probes, path keys
    execx/                       Bounded process runner, process groups, timeouts
    jsonstore/                   Atomic JSON store with a debounced writer
    logx/                        Structured logging and correlation IDs
    progress/                    Coalescing progress reporter
    eventbus/                    Event bus contract used below the Wails layer
  models/                        Wire DTOs
  testutil/, utils/              Test helpers and shared utilities
frontend/src/app/
  app.ts|html|css                Workbench shell
  config/tools.ts                Tool registry data
  services/                      IPC wrappers, job/recipe observers, preferences, theme, registry
  utils/                         Run controller, status vocabulary, option memory, formatting
  components/                    Shell palette, tool pages, shared tool-flow and settings panels
  styles.css                     Design system and global styles
frontend/bindings/               Generated Wails bindings (do not edit)
scripts/                         Build and verification helpers
docs/                            Product and UI documentation
odd/tasks/                       Organic development task tracking
```

## Known limitations

- **Markdown export is honest, not lossless.** DOCX headers/footers/footnotes, PDF images and PDF table structure, remote HTML images and links wrapped around images are not exported; each loss is a warning in the fidelity report. DOCX lists are read from Word numbering when the package exposes it; continuation paragraphs without numbering close the list. PDF tables and column detection are whitespace heuristics. See [docs/doc-to-markdown.md](docs/doc-to-markdown.md).
- **DOCX → PDF is standard fidelity, not Word-identical.** Complex desktop-publishing layouts, exact floating-shape wrapping and some SmartArt diagrams may differ. The tool manifest and the page both state "standard fidelity" (`internal/doc/tool_docx_to_pdf.go`, `doc-docx-to-pdf.spec.ts`).
- **DOCX rendering uses the standalone Go libraries.** `internal/doc/engine` renders DOCX through the standalone pure-Go `go-docx` parser and `go-pdfgen` library, with bundled Noto fonts and standard-fidelity layout. PDF/A export still requires Ghostscript, and a missing `gs` is a dependency error rather than a silent downgrade.
- **PDF/A conversion is a Ghostscript rewrite with post-validation.** Ghostscript is required for `tool.pdf.pdfa`; the output is validated with the built-in readiness checks and with veraPDF when it is installed. Readiness-only validation is not a certificate, and conversion rewrites the document, so interactive forms, JavaScript, comments and some annotations may be dropped.
- **PDF Repair never overwrites the input.** Clean files are copied, damaged files use go-pdfgen's bounded `WithRepair` parser, and Ghostscript `pdfwrite` is only an optional fallback when native repair fails. Encrypted or zero-page files return typed errors (`PDF_REPAIR_ENCRYPTED`, `PDF_REPAIR_NO_PAGES`, `PDF_REPAIR_UNREPAIRABLE`).
- **PDF Compare is bounded and positional.** `tool.pdf.compare` takes exactly two PDFs (original first, revised second), matches pages by page number and caps each input at 200 pages (12 MP per rendered page at 72–200 DPI). Text mode uses `pdftotext -layout` line hunks with an optional ignore-whitespace pass; visual mode renders with `pdftoppm` and compares with go-vips, padding a smaller page with white at the top-left when sizes differ and reporting `sizeMismatch`. Extra pages are reported as added or removed without comparison, and `diff/page-NNNN.png` is written only for pages with pixels over the threshold. The collision-safe `<stem>_compare/` folder contains `report.json`, validates before publishing, and never overwrites an existing folder or input. Encrypted PDFs are refused with `PDF_COMPARE_ENCRYPTED` (no password flow), missing poppler binaries are typed dependency errors only for the modes that need them, and stored hunks/text are capped with truncation warnings.
- **Image Compare is single-pair and threshold-defined.** `tool.image.compare` takes exactly two images (base first, revised second) and refuses unsupported extensions or unreadable/corrupt images with typed `IMAGE_COMPARE_*` codes. JPEG, PNG, GIF, WebP, BMP and TIFF inputs are decoded by go-vips; dimension mismatches produce `sizeMismatch: true` with no metrics or diff. A pixel counts as different only when its largest RGB channel difference exceeds `threshold` (0–255, default 24); `diff.png` is written only when at least one pixel exceeds it, and PSNR is `null` in JSON when identical (+Inf). The report contains base names and dimensions only, never absolute paths or timestamps, and the `<baseStem>_compare/` folder is verified before an atomic publish without overwriting an existing folder.
- **PDF Page Labels changes viewer numbering only.** `tool.pdf.page_labels` takes one PDF and writes `<stem>_labels.pdf`; ranges are a strict JSON array (at most 100 entries / 64 KiB) validated for 1-based start pages within the page count, ascending unique order, valid styles and non-negative start numbers. `mode=clear` rejects non-empty ranges. The input is never modified, encrypted PDFs fail with `PDF_PAGE_LABELS_ENCRYPTED`, every output is reopened and labels are compared before publishing, and existing outputs are never overwritten. Page labels do not renumber bookmarks, links or printed page content.
- **Metadata Scrub is format-bounded and fails closed.** JPEG/PNG/WebP scrubbing is lossless container metadata removal through go-vips (ICC profiles and EXIF orientation are kept unless `stripICC`/`dropOrientation` are enabled); TIFF and GIF are inspect-only and fail scrubbing with `METADATA_SCRUB_UNSUPPORTED`. PDFs are refused when encrypted (`METADATA_ENCRYPTED`) because this tool has no password flow, and PDF output intents/page labels are retained by the PDF scrubber. Every output is re-inspected and a residual removed category returns `METADATA_VERIFY_FAILED` without publishing. Video/audio metadata is not covered yet.
- **PDF Merge has no page-level progress.** `pdfcpu` merges in one call and exposes no page hook, so the job reports honest per-input stages instead of a percentage (`internal/pdf/tool_merge.go`, `internal/pdf/engine/merge.go`).
- **Target sizes cover images, PDFs and video, with different guarantees.** Image Compress bisects quality and PNG is best effort; PDF Optimize tries pdfcpu then Ghostscript tiers; the video tools compute a bitrate, apply a per-resolution floor and report "not met (best effort)" honestly when the floor binds (`internal/video/engine/target.go`, `internal/pdf/engine/optimize.go`).
- **Video targets always re-encode.** Copy and remux modes cannot honour a size, so the plan switches to a two-pass encode and says so; merging measures against the summed input duration, so crossfades can land above the target.
- **Video Enhance re-encodes and is bounded.** `tool.video.enhance` always re-encodes (stream copy cannot apply filters), does not overwrite inputs or existing outputs, and preserves WebM only for WebM inputs (MP4/MOV/MKV become MP4). Stabilization needs two ffmpeg passes, so it takes roughly twice as long as a normal encode and writes a temporary transforms file that is always removed. Inputs are capped at 10 minutes and 1920 × 1080 (1080 × 1920 portrait), and the tool fails early with `VIDEO_ENHANCE_FILTER_UNAVAILABLE` when this ffmpeg build lacks a required filter (`vidstabdetect`, `vidstabtransform`, `hqdn3d`, `deband`, `deflicker`, `yadif`). Audio is copied only when compatible with the target container and re-encoded otherwise. Outputs are verified with ffprobe for duration and streams before publishing; missing encoders/filters, invalid options, limits, verification failures and cancellation are deterministic and are not retried automatically (`internal/video/engine/enhance.go`).
- **Image target size is best effort.** JPEG and WebP use a quality search; PNG uses palette quantisation and cannot use the quality knob (`internal/image/tool_compress.go`).
- **The Linux tray needs a status-notifier host.** Wails exports a StatusNotifierItem, so a desktop without `org.kde.StatusNotifierWatcher` (KDE, or GNOME with the AppIndicator extension) gets no tray icon; close then quits instead of hiding (`internal/app/tray_platform_linux.go`).
- **Drag reorder is pointer-only.** The queues use native HTML5 drag events with no touch path; the move-up/move-down buttons remain the accessible and touch fallback (`components/tool-flow/file-queue.ts`).
- **Option memory covers the pages that have an option model.** Image Annotate, PDF Merge and PDF to DOCX keep per-input or per-run state by design. "Run again" is available on every tool page because the run controller stores the last request centrally (`utils/tool-options.ts`, `utils/tool-run-controller.ts`).
- **Redaction asks before it runs.** Any annotation set containing a `redact` operation goes through a blocking confirmation that states the change is irreversible (`components/image-annotate/`), and the PDF Redact page gates every run behind an irreversible confirmation dialog that names what the copy loses.
- **PDF Redact is verified but not magic.** `tool.pdf.redact` writes a new copy (`<stem>_redacted.pdf`) and never modifies the input; redaction is irreversible on the output. Raster text inside images is not recognized (run PDF OCR separately), embedded font subsets or fonts shared with non-targeted pages may keep glyph outlines, neutralized vector paths keep their construction coordinates, and pattern/Type3 content outside interpreted page/Form streams is not rewritten. Type3 or vertical text intersecting targets, unsupported image codecs, intersecting inline images unless their removal option is enabled, encrypted PDFs and undetermined optional content fail closed with typed `PDF_REDACT_*` codes. Hidden optional content is refused unless `stripHiddenLayers` is enabled, a term/regex target with no matching glyphs fails the item with `PDF_REDACT_NO_MATCHES`, and the optional `pdftotext` cross-check only rereads text output (it cannot prove the absence of pixel-identical raster text). The engine's limits cap pages, targets, glyphs, content bytes, tokens, form depth and image data; the tool and preview also cap input size, terms, regions, page selections and returned preview matches.
- **Local content search is text-layer only and bounded.** `internal/search` indexes the supported text-layer formats listed in the Local content search section; scanned PDFs need PDF OCR first, OCR is not run during indexing, and encrypted PDFs are recorded as typed errors. The index is a local SQLite FTS5 file (`fileforge/search_index.db`); a corrupt or future-version file is renamed to a `.corrupt-<timestamp>` backup and rebuilt with a warning. Queries match whole tokens (no prefix/wildcard index), cap totals at 10,000 and paginate up to offset 10,000; files/text/PDF/subtitle limits and per-run caps apply (`internal/search/`).
- **MCP reads its folder and tool grants at startup.** Changing either requires restarting the MCP client. Tool calls run in the server with progress notifications and `cancel_job`; there is no durable task handle, so a job cannot outlive the server process, and there is a 50-input cap (`internal/mcp/`).
- **The CLI is not inside the Linux AppImage.** The generated `AppRun` launches the app only, so the CLI ships beside the AppImage instead of being unreachable inside it.
- **Auto-update needs a public release feed and a pinned key.** Development builds and builds without an injected public key report updates as unavailable, an AppImage replaces itself, and a deb/rpm/arch install is told to use its package manager and is never offered a download (`internal/update/gate.go`).
- **Windows auto-update is unverified.** The path downloads the signed installer and runs it after consent, but it has not been exercised on a Windows host.
- **Undo skips outputs modified after the conversion.** The history records size and modification time and refuses to move a file that no longer matches, so a user edit is never trashed (`internal/jobhistory/history.go`).
- **Download Media needs a JavaScript runtime for full YouTube formats.** yt-dlp returns a reduced format list without Deno, so the downloader reports a degraded state until the toolchain is installed or repaired. There is no cookie, login or DRM support, and the tool is deliberately absent from MCP because it fetches from the network and the MCP contract is folder-allowlist based (`internal/web/engine/`, `internal/toolchain/service.go`).
- **The document editor exports honestly, not identically.** DOCX exports use real Word styles, numbering definitions and footnotes through `go-docx`; a DOCX table of contents needs a manual field update; PDF rowspans merge only within a page and links are split per wrapped line; PDF exports add heading outlines, viewer preferences and generator metadata; Markdown drops colour, alignment, the cover and the TOC. DOCX imports flatten multiple sections, ignore first/even header-footer variants and lose floating image positions, and Markdown imports reset document settings — every loss is listed in the warnings dialog. CJK is outside the bundled PDF fonts (`internal/document/`, `docs/editor.md`).
- **Audio Cleanup, Trim Silence and Audio Merge re-encode and are format-bounded.** Cleanup and Trim Silence preserve the input container convention used by Normalize (MP3/M4A/OPUS/WAV/FLAC stay, OGG becomes Opus, AAC becomes M4A, and WMA/AIFF fall back to MP3); Merge uses the first input's container and re-encodes every decoded input. Cleanup and Trim Silence are batch-capable with per-item partial results; Merge is a single-job multi-input operation (2–64 files). Cleanup and Trim Silence cap each file at 12 hours, Merge caps the expected output at 12 hours, Trim Silence caps kept segments at 500, and MCP exposed tools inherit the `tool.audio.` grant prefix. No retry allowlist entry is added: missing filters/encoders, invalid options, verification failures and cancellation are deterministic, while ffmpeg process failures surface as typed `AUDIO_*_FAILED` codes without automatic retries. See `internal/audio/engine/cleanup.go`, `internal/audio/engine/trim_silence.go` and `internal/audio/engine/merge.go`.
- **Audio-in-video sync measures, it does not guess.** Confidence below 0.5 means "could not measure" and the export asks for explicit confirmation; drift is reported in ppm but not corrected by stretching audio — section-based placement is the supported fix. Analysis refuses inputs longer than 6 hours per side and jobs are capped at 100 sections (`internal/media/analysis/`, `internal/video/engine/audiomix.go`).
- **Insights is an estimate over a bounded window.** Time saved multiplies successful items by documented manual baselines, so it is an order of magnitude, not a measurement. Daily history keeps at most 400 local-calendar days and previous-period deltas appear only when the previous window is fully covered (`internal/insights/`, `internal/metrics/store.go`, [docs/insights.md](docs/insights.md)).
- **HEIC is read-only, AVIF is probe-gated, JXL/QOI stay library-only.** HEIC/HEIF input works only when the user's libvips has a HEVC decoder; no HEVC encoder is ever bundled because of its patent licensing. AVIF read and write are probed at runtime (the shared `vips` package also confirms write support with a tiny AVIF encode, because the raw save probe aliases HEIF); the manifest stays static and the plan returns `IMAGE_FORMAT_UNSUPPORTED` with the reason. The standalone `vips` package supports JXL and QOI when libvips provides the codecs, while FileForge's tool manifests keep their documented format lists. See [docs/format-reach.md](docs/format-reach.md) and the [go-vips README](https://github.com/IvanDec0/go-vips).
- **Network use is visible, not assumed.** FileForge makes no network request during a job unless it updates itself, installs a tool or model, downloads media from a link you added, or fetches a remote image referenced by a Markdown document. Every terminal job carries a `network` receipt; Settings → Privacy shows the last 90 days of hosts and purposes (never URLs), and Offline mode blocks new requests, downloader spawns and tool-install spawns with a typed `NETWORK_OFFLINE` error (`internal/netguard/`, [docs/privacy.md](docs/privacy.md)).

## Generated bindings

`frontend/bindings/` is generated. Never edit it by hand. After changing a Go-exposed API:

```bash
wails3 generate bindings -clean=true -ts -i -names
```

## License

MIT — see [LICENSE](LICENSE). Copyright (c) 2026 IvanDec0.
