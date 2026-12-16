package engine

import (
	"strings"

	"fileforge-desktop/vips/internal/core"
	"fileforge-desktop/vips/internal/native"
)

func buildLoaderOptions(opts []core.LoadOption) core.LoadOptions {
	var cfg core.LoadOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

func loaderOptionString(cfg core.LoadOptions) string {
	var parts []string
	switch cfg.Access {
	case core.AccessRandom:
		parts = append(parts, "access=random")
	case core.AccessSequential:
		parts = append(parts, "access=sequential")
	}
	switch cfg.FailOn {
	case core.FailOnNone:
		parts = append(parts, "fail_on=none")
	case core.FailOnTruncated:
		parts = append(parts, "fail_on=truncated")
	case core.FailOnError:
		parts = append(parts, "fail_on=error")
	case core.FailOnWarning:
		parts = append(parts, "fail_on=warning")
	}
	if cfg.Shrink > 1 {
		parts = append(parts, "shrink="+itoa(cfg.Shrink))
	}
	if cfg.Page > 0 {
		parts = append(parts, "page="+itoa(cfg.Page-1))
	}
	if cfg.OptionString != "" {
		parts = append(parts, cfg.OptionString)
	}
	return strings.Join(parts, ",")
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var buf [20]byte
	pos := len(buf)
	for value > 0 {
		pos--
		buf[pos] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

func detectLoaderName(data []byte) string {
	return native.ForeignFindLoadBufferName(data)
}

// OpenBuffer loads an image from encoded bytes. The bytes are copied into
// native memory so the caller may reuse or mutate the slice immediately.
func OpenBuffer(data []byte, options ...core.LoadOption) (*Image, error) {
	if len(data) == 0 {
		return nil, core.NewError("open buffer", "", core.ErrEmptyInput)
	}
	if err := ensureInit(); err != nil {
		return nil, err
	}
	cfg := buildLoaderOptions(options)
	optionString := loaderOptionString(cfg)
	detected := core.DetectFormat(data)
	loader := detectLoaderName(data)
	if loader == "" && detected == core.FormatUnknown {
		return nil, core.NewError("open buffer", "", core.ErrUnsupportedFormat)
	}
	nativeImg, err := native.OpenBufferCopy(data, optionString)
	if err != nil {
		if detected != core.FormatUnknown && !IsLoadSupported(detected) {
			return nil, core.NewError("open buffer", "no loader available for format "+detected.String(), core.ErrUnsupportedLoad)
		}
		return nil, err
	}
	loaderName := nativeImg.LoaderName()
	if detected == core.FormatUnknown {
		detected = core.FormatFromLoaderName(loaderName)
		if detected == core.FormatUnknown {
			detected = core.FormatFromLoaderName(loader)
		}
	}
	if loaderName == "" {
		loaderName = loader
	}
	return newImage(nativeImg, detected, loaderName), nil
}

// OpenFile loads the metadata and pixel pipeline from an image file. Loading
// is lazy, matching libvips: the file is read when pixels are evaluated.
func OpenFile(path string, options ...core.LoadOption) (*Image, error) {
	if strings.TrimSpace(path) == "" {
		return nil, core.NewError("open file", "path is empty", core.ErrInvalidOption)
	}
	if err := ensureInit(); err != nil {
		return nil, err
	}
	cfg := buildLoaderOptions(options)
	optionString := loaderOptionString(cfg)
	nativeImg, err := native.OpenFile(path, optionString)
	if err != nil {
		return nil, err
	}
	loaderName := nativeImg.LoaderName()
	format := core.FormatFromLoaderName(loaderName)
	if format == core.FormatUnknown {
		if detected, ok := core.FormatFromExtension(path); ok {
			format = detected
		}
	}
	return newImage(nativeImg, format, loaderName), nil
}
