package engine

import (
	"strconv"
	"strings"

	"fileforge-desktop/vips/internal/core"
	"fileforge-desktop/vips/internal/native"
)

// EXIF metadata field names used by libvips.
const (
	exifMake                    = "exif-ifd0-Make"
	exifModel                   = "exif-ifd0-Model"
	exifOrientation             = "exif-ifd0-Orientation"
	exifXResolution             = "exif-ifd0-XResolution"
	exifYResolution             = "exif-ifd0-YResolution"
	exifResolutionUnit          = "exif-ifd0-ResolutionUnit"
	exifSoftware                = "exif-ifd0-Software"
	exifDatetime                = "exif-ifd0-DateTime"
	exifYCbCrPositioning        = "exif-ifd0-YCbCrPositioning"
	exifCompression             = "exif-ifd1-Compression"
	exifExposureTime            = "exif-ifd2-ExposureTime"
	exifFNumber                 = "exif-ifd2-FNumber"
	exifExposureProgram         = "exif-ifd2-ExposureProgram"
	exifISOSpeedRatings         = "exif-ifd2-ISOSpeedRatings"
	exifExifVersion             = "exif-ifd2-ExifVersion"
	exifDateTimeOriginal        = "exif-ifd2-DateTimeOriginal"
	exifDateTimeDigitized       = "exif-ifd2-DateTimeDigitized"
	exifComponentsConfiguration = "exif-ifd2-ComponentsConfiguration"
	exifShutterSpeedValue       = "exif-ifd2-ShutterSpeedValue"
	exifApertureValue           = "exif-ifd2-ApertureValue"
	exifBrightnessValue         = "exif-ifd2-BrightnessValue"
	exifExposureBiasValue       = "exif-ifd2-ExposureBiasValue"
	exifMeteringMode            = "exif-ifd2-MeteringMode"
	exifFlash                   = "exif-ifd2-Flash"
	exifFocalLength             = "exif-ifd2-FocalLength"
	exifSubjectArea             = "exif-ifd2-SubjectArea"
	exifMakerNote               = "exif-ifd2-MakerNote"
	exifSubSecTimeOriginal      = "exif-ifd2-SubSecTimeOriginal"
	exifSubSecTimeDigitized     = "exif-ifd2-SubSecTimeDigitized"
	exifColorSpace              = "exif-ifd2-ColorSpace"
	exifPixelXDimension         = "exif-ifd2-PixelXDimension"
	exifPixelYDimension         = "exif-ifd2-PixelYDimension"
	exifSensingMethod           = "exif-ifd2-SensingMethod"
	exifSceneType               = "exif-ifd2-SceneType"
	exifExposureMode            = "exif-ifd2-ExposureMode"
	exifWhiteBalance            = "exif-ifd2-WhiteBalance"
	exifFocalLengthIn35mmFilm   = "exif-ifd2-FocalLengthIn35mmFilm"
	exifSceneCaptureType        = "exif-ifd2-SceneCaptureType"
	exifGPSLatitudeRef          = "exif-ifd3-GPSLatitudeRef"
	exifGPSLatitude             = "exif-ifd3-GPSLatitude"
	exifGPSLongitudeRef         = "exif-ifd3-GPSLongitudeRef"
	exifGPSLongitude            = "exif-ifd3-GPSLongitude"
	exifGPSAltitudeRef          = "exif-ifd3-GPSAltitudeRef"
	exifGPSAltitude             = "exif-ifd3-GPSAltitude"
	exifGPSSpeedRef             = "exif-ifd3-GPSSpeedRef"
	exifGPSSpeed                = "exif-ifd3-GPSSpeed"
	exifGPSImgDirectionRef      = "exif-ifd3-GPSImgDirectionRef"
	exifGPSImgDirection         = "exif-ifd3-GPSImgDirection"
	exifGPSDestBearingRef       = "exif-ifd3-GPSDestBearingRef"
	exifGPSDestBearing          = "exif-ifd3-GPSDestBearing"
	exifGPSDateStamp            = "exif-ifd3-GPSDateStamp"
)

func interpretationToNative(interp core.Interpretation) int {
	if interp == core.InterpretationUnspecified {
		interp = core.InterpretationSRGB
	}
	name := interp.String()
	if name == "" {
		name = "srgb"
	}
	return native.InterpretationFromName(name)
}

func interpretationFromNative(value int) core.Interpretation {
	name := strings.ToLower(native.InterpretationNick(value))
	switch name {
	case "error":
		return core.InterpretationError
	case "multiband":
		return core.InterpretationMultiband
	case "b-w", "bw":
		return core.InterpretationBW
	case "cmyk":
		return core.InterpretationCMYK
	case "rgb":
		return core.InterpretationRGB
	case "srgb":
		return core.InterpretationSRGB
	case "rgb16":
		return core.InterpretationRGB16
	case "grey16":
		return core.InterpretationGREY16
	case "scrgb":
		return core.InterpretationScRGB
	case "lab":
		return core.InterpretationLAB
	case "xyz":
		return core.InterpretationXYZ
	default:
		return core.InterpretationError
	}
}

func rawStringField(img *native.Image, name string) string {
	value, ok := img.FlexibleString(name)
	if !ok {
		return ""
	}
	return value
}

func shortExifValue(value string) string {
	if index := strings.Index(value, " ("); index > 0 {
		return value[:index]
	}
	return value
}

func exifString(img *native.Image, tag string) string {
	value := rawStringField(img, tag)
	if value == "" {
		return ""
	}
	return shortExifValue(value)
}

func parseIntPrefix(value string) int {
	value = strings.TrimSpace(shortExifValue(value))
	if value == "" {
		return 0
	}
	// Values can be fractions like "72/1"; take the leading integer.
	if slash := strings.IndexByte(value, '/'); slash >= 0 {
		value = value[:slash]
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return parsed
}

func exifInt(img *native.Image, tag string) int {
	if value, ok := img.FlexibleInt(tag); ok {
		return value
	}
	return parseIntPrefix(rawStringField(img, tag))
}

func readEXIF(img *native.Image) (int, core.EXIF) {
	orientation := exifInt(img, exifOrientation)
	if orientation == 0 {
		if metaOrientation := img.OrientationMeta(); metaOrientation > 1 {
			orientation = metaOrientation
		}
	}
	exif := core.EXIF{
		Make:                    exifString(img, exifMake),
		Model:                   exifString(img, exifModel),
		Orientation:             orientation,
		XResolution:             exifString(img, exifXResolution),
		YResolution:             exifString(img, exifYResolution),
		ResolutionUnit:          exifInt(img, exifResolutionUnit),
		Software:                exifString(img, exifSoftware),
		Datetime:                exifString(img, exifDatetime),
		YCbCrPositioning:        exifInt(img, exifYCbCrPositioning),
		Compression:             exifInt(img, exifCompression),
		ExposureTime:            exifString(img, exifExposureTime),
		FNumber:                 exifString(img, exifFNumber),
		ExposureProgram:         exifInt(img, exifExposureProgram),
		ISOSpeedRatings:         exifInt(img, exifISOSpeedRatings),
		ExifVersion:             exifString(img, exifExifVersion),
		DateTimeOriginal:        exifString(img, exifDateTimeOriginal),
		DateTimeDigitized:       exifString(img, exifDateTimeDigitized),
		ComponentsConfiguration: exifString(img, exifComponentsConfiguration),
		ShutterSpeedValue:       exifString(img, exifShutterSpeedValue),
		ApertureValue:           exifString(img, exifApertureValue),
		BrightnessValue:         exifString(img, exifBrightnessValue),
		ExposureBiasValue:       exifString(img, exifExposureBiasValue),
		MeteringMode:            exifInt(img, exifMeteringMode),
		Flash:                   exifInt(img, exifFlash),
		FocalLength:             exifString(img, exifFocalLength),
		SubjectArea:             exifString(img, exifSubjectArea),
		MakerNote:               exifString(img, exifMakerNote),
		SubSecTimeOriginal:      exifString(img, exifSubSecTimeOriginal),
		SubSecTimeDigitized:     exifString(img, exifSubSecTimeDigitized),
		ColorSpace:              exifInt(img, exifColorSpace),
		PixelXDimension:         exifInt(img, exifPixelXDimension),
		PixelYDimension:         exifInt(img, exifPixelYDimension),
		SensingMethod:           exifInt(img, exifSensingMethod),
		SceneType:               exifString(img, exifSceneType),
		ExposureMode:            exifInt(img, exifExposureMode),
		WhiteBalance:            exifInt(img, exifWhiteBalance),
		FocalLengthIn35mmFilm:   exifInt(img, exifFocalLengthIn35mmFilm),
		SceneCaptureType:        exifInt(img, exifSceneCaptureType),
		GPSLatitudeRef:          exifString(img, exifGPSLatitudeRef),
		GPSLatitude:             exifString(img, exifGPSLatitude),
		GPSLongitudeRef:         exifString(img, exifGPSLongitudeRef),
		GPSLongitude:            exifString(img, exifGPSLongitude),
		GPSAltitudeRef:          exifString(img, exifGPSAltitudeRef),
		GPSAltitude:             exifString(img, exifGPSAltitude),
		GPSSpeedRef:             exifString(img, exifGPSSpeedRef),
		GPSSpeed:                exifString(img, exifGPSSpeed),
		GPSImgDirectionRef:      exifString(img, exifGPSImgDirectionRef),
		GPSImgDirection:         exifString(img, exifGPSImgDirection),
		GPSDestBearingRef:       exifString(img, exifGPSDestBearingRef),
		GPSDestBearing:          exifString(img, exifGPSDestBearing),
		GPSDateStamp:            exifString(img, exifGPSDateStamp),
	}
	return orientation, exif
}

func metadataFromNative(img *native.Image, format core.Format, loader string) core.ImageMetadata {
	orientation, exif := readEXIF(img)
	space := native.InterpretationNick(img.Interpretation())
	formatName := format.String()
	if format == core.FormatUnknown && loader != "" {
		formatName = "unknown"
	}
	return core.ImageMetadata{
		Size:        core.Size{Width: img.Width(), Height: img.Height()},
		Channels:    img.Bands(),
		Alpha:       img.HasAlpha(),
		Profile:     img.HasProfile(),
		Type:        formatName,
		Format:      format,
		Space:       space,
		Colourspace: space,
		Orientation: orientation,
		Pages:       img.Pages(),
		PageHeight:  img.PageHeight(),
		DensityX:    img.DensityX(),
		DensityY:    img.DensityY(),
		Loader:      loader,
		EXIF:        exif,
	}
}

func (i *Image) metadataInternal(op string) (core.ImageMetadata, error) {
	img, err := i.native(op)
	if err != nil {
		return core.ImageMetadata{}, err
	}
	defer img.Unref()
	return metadataFromNative(img, i.format, i.loader), nil
}

// Metadata returns the header metadata of the opened image.
func (i *Image) Metadata() (core.ImageMetadata, error) {
	return i.metadataInternal("metadata")
}

// Orientation returns the EXIF orientation tag (0 when absent).
func (i *Image) Orientation() int {
	meta, err := i.Metadata()
	if err != nil {
		return 0
	}
	return meta.Orientation
}

// Interpretation returns the libvips interpretation of the image.
func (i *Image) Interpretation() (core.Interpretation, error) {
	img, err := i.native("interpretation")
	if err != nil {
		return core.InterpretationError, err
	}
	defer img.Unref()
	return interpretationFromNative(img.Interpretation()), nil
}

// ColourspaceSupported reports whether libvips can convert the image's colour
// space to another interpretation.
func (i *Image) ColourspaceSupported() (bool, error) {
	img, err := i.native("colourspace support")
	if err != nil {
		return false, err
	}
	defer img.Unref()
	return img.ColourspaceSupported(), nil
}

// HasAlpha reports whether the image carries an alpha channel.
func (i *Image) HasAlpha() bool {
	img := i.peek()
	if img == nil {
		return false
	}
	defer img.Unref()
	return img.HasAlpha()
}

// HasProfile reports whether the image carries an ICC profile.
func (i *Image) HasProfile() bool {
	img := i.peek()
	if img == nil {
		return false
	}
	defer img.Unref()
	return img.HasProfile()
}

// ReadMetadata reads header metadata from encoded bytes without decoding the
// pixel data.
func ReadMetadata(data []byte, options ...core.LoadOption) (core.ImageMetadata, error) {
	img, err := OpenBuffer(data, options...)
	if err != nil {
		return core.ImageMetadata{}, err
	}
	defer img.Close()
	return img.Metadata()
}

// ReadSize reads the stored pixel dimensions from encoded bytes.
func ReadSize(data []byte, options ...core.LoadOption) (core.Size, error) {
	meta, err := ReadMetadata(data, options...)
	if err != nil {
		return core.Size{}, err
	}
	return meta.Size, nil
}

// ReadMetadataFile reads header metadata from an image file.
func ReadMetadataFile(path string, options ...core.LoadOption) (core.ImageMetadata, error) {
	img, err := OpenFile(path, options...)
	if err != nil {
		return core.ImageMetadata{}, err
	}
	defer img.Close()
	return img.Metadata()
}

// ReadSizeFile reads the stored pixel dimensions of an image file.
func ReadSizeFile(path string, options ...core.LoadOption) (core.Size, error) {
	meta, err := ReadMetadataFile(path, options...)
	if err != nil {
		return core.Size{}, err
	}
	return meta.Size, nil
}
