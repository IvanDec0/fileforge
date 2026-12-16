package vips

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"strconv"
	"strings"
	"unsafe"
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

func interpretationToNative(interp Interpretation) C.int {
	if interp == InterpretationUnspecified {
		interp = InterpretationSRGB
	}
	name := interpretationNames[interp]
	if name == "" {
		name = "srgb"
	}
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	return C.vipsx_image_interpretation_from_name(cName)
}

func interpretationFromNative(value C.int) Interpretation {
	nick := C.vipsx_image_interpretation_nick(value)
	if nick == nil {
		return InterpretationError
	}
	name := strings.ToLower(C.GoString(nick))
	switch name {
	case "error":
		return InterpretationError
	case "multiband":
		return InterpretationMultiband
	case "b-w", "bw":
		return InterpretationBW
	case "cmyk":
		return InterpretationCMYK
	case "rgb":
		return InterpretationRGB
	case "srgb":
		return InterpretationSRGB
	case "rgb16":
		return InterpretationRGB16
	case "grey16":
		return InterpretationGREY16
	case "scrgb":
		return InterpretationScRGB
	case "lab":
		return InterpretationLAB
	case "xyz":
		return InterpretationXYZ
	default:
		return InterpretationError
	}
}

func rawStringField(img *C.VipsImage, name string) string {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	var raw *C.char
	code := C.vipsx_image_get_string_flexible(img, cName, &raw)
	if code != 0 || raw == nil {
		clearNativeError()
		return ""
	}
	return C.GoString(raw)
}

func shortExifValue(value string) string {
	if index := strings.Index(value, " ("); index > 0 {
		return value[:index]
	}
	return value
}

func exifString(img *C.VipsImage, tag string) string {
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

func exifInt(img *C.VipsImage, tag string) int {
	cName := C.CString(tag)
	defer C.free(unsafe.Pointer(cName))
	var value C.int
	code := C.vipsx_image_get_int_flexible(img, cName, &value)
	if code == 0 {
		return int(value)
	}
	clearNativeError()
	return parseIntPrefix(rawStringField(img, tag))
}

func hasField(img *C.VipsImage, name string) bool {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	return C.vipsx_has_field(img, cName) != 0
}

func removeField(img *C.VipsImage, name string) {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	C.vipsx_image_remove_field(img, cName)
}

func readEXIF(img *C.VipsImage) (int, EXIF) {
	orientation := exifInt(img, exifOrientation)
	if orientation == 0 {
		if metaOrientation := int(C.vipsx_image_get_orientation_meta(img)); metaOrientation > 1 {
			orientation = metaOrientation
		}
	}
	exif := EXIF{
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

func metadataFromNative(img *C.VipsImage, format Format, loader string) ImageMetadata {
	orientation, exif := readEXIF(img)
	interp := C.vipsx_image_get_interpretation(img)
	space := ""
	if nick := C.vipsx_image_interpretation_nick(interp); nick != nil {
		space = C.GoString(nick)
	}
	width := int(C.vips_image_get_width(img))
	height := int(C.vips_image_get_height(img))
	formatName := format.String()
	if format == FormatUnknown && loader != "" {
		formatName = "unknown"
	}
	meta := ImageMetadata{
		Size:        Size{Width: width, Height: height},
		Channels:    int(C.vipsx_image_get_bands(img)),
		Alpha:       C.vipsx_image_has_alpha(img) != 0,
		Profile:     C.vipsx_image_has_profile(img) != 0,
		Type:        formatName,
		Format:      format,
		Space:       space,
		Colourspace: space,
		Orientation: orientation,
		Pages:       int(C.vipsx_image_get_n_pages(img)),
		PageHeight:  int(C.vipsx_image_get_page_height(img)),
		DensityX:    float64(C.vipsx_image_get_xres(img)),
		DensityY:    float64(C.vipsx_image_get_yres(img)),
		Loader:      loader,
		EXIF:        exif,
	}
	return meta
}

func (i *Image) metadataInternal(op string) (ImageMetadata, error) {
	native, err := i.native(op)
	if err != nil {
		return ImageMetadata{}, err
	}
	defer C.vipsx_unref(native)
	return metadataFromNative(native, i.format, i.loader), nil
}

// Metadata returns the header metadata of the opened image.
func (i *Image) Metadata() (ImageMetadata, error) {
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
func (i *Image) Interpretation() (Interpretation, error) {
	native, err := i.native("interpretation")
	if err != nil {
		return InterpretationError, err
	}
	defer C.vipsx_unref(native)
	return interpretationFromNative(C.vipsx_image_get_interpretation(native)), nil
}

// ColourspaceSupported reports whether libvips can convert the image's colour
// space to another interpretation.
func (i *Image) ColourspaceSupported() (bool, error) {
	native, err := i.native("colourspace support")
	if err != nil {
		return false, err
	}
	defer C.vipsx_unref(native)
	return C.vipsx_colourspace_supported(native) != 0, nil
}

// HasAlpha reports whether the image carries an alpha channel.
func (i *Image) HasAlpha() bool {
	native := i.peek()
	if native == nil {
		return false
	}
	defer C.vipsx_unref(native)
	return C.vipsx_image_has_alpha(native) != 0
}

// HasProfile reports whether the image carries an ICC profile.
func (i *Image) HasProfile() bool {
	native := i.peek()
	if native == nil {
		return false
	}
	defer C.vipsx_unref(native)
	return C.vipsx_image_has_profile(native) != 0
}

// ReadMetadata reads header metadata from encoded bytes without decoding the
// pixel data.
func ReadMetadata(data []byte, options ...LoadOption) (ImageMetadata, error) {
	img, err := OpenBuffer(data, options...)
	if err != nil {
		return ImageMetadata{}, err
	}
	defer img.Close()
	return img.Metadata()
}

// ReadSize reads the stored pixel dimensions from encoded bytes.
func ReadSize(data []byte, options ...LoadOption) (Size, error) {
	meta, err := ReadMetadata(data, options...)
	if err != nil {
		return Size{}, err
	}
	return meta.Size, nil
}

// ReadMetadataFile reads header metadata from an image file.
func ReadMetadataFile(path string, options ...LoadOption) (ImageMetadata, error) {
	img, err := OpenFile(path, options...)
	if err != nil {
		return ImageMetadata{}, err
	}
	defer img.Close()
	return img.Metadata()
}

// ReadSizeFile reads the stored pixel dimensions of an image file.
func ReadSizeFile(path string, options ...LoadOption) (Size, error) {
	meta, err := ReadMetadataFile(path, options...)
	if err != nil {
		return Size{}, err
	}
	return meta.Size, nil
}
