#include "bridge.h"

#include <stdlib.h>
#include <string.h>
#include <vips/arithmetic.h>
#include <vips/colour.h>
#include <vips/convolution.h>
#include <vips/conversion.h>
#include <vips/create.h>
#include <vips/header.h>
#include <vips/histogram.h>
#include <vips/memory.h>
#include <vips/operation.h>
#include <vips/resample.h>
#include <vips/vector.h>

int vipsx_init(const char *argv0) {
	return vips_init(argv0);
}

void vipsx_shutdown(void) {
	vips_shutdown();
}

const char *vipsx_version_string(void) {
	return vips_version_string();
}

int vipsx_version_major(void) { return VIPS_MAJOR_VERSION; }
int vipsx_version_minor(void) { return VIPS_MINOR_VERSION; }
int vipsx_version_micro(void) { return VIPS_MICRO_VERSION; }

int vipsx_concurrency_get(void) { return vips_concurrency_get(); }
void vipsx_set_concurrency(int concurrency) { vips_concurrency_set(concurrency); }
void vipsx_set_cache_max_mem(size_t bytes) { vips_cache_set_max_mem(bytes); }
void vipsx_set_cache_max_ops(int ops) { vips_cache_set_max(ops); }
void vipsx_set_cache_trace(int enable) { vips_cache_set_trace(enable ? TRUE : FALSE); }
void vipsx_set_vector_enabled(int enable) { vips_vector_set_enabled(enable ? TRUE : FALSE); }
size_t vipsx_tracked_mem(void) { return vips_tracked_get_mem(); }
size_t vipsx_tracked_mem_highwater(void) { return vips_tracked_get_mem_highwater(); }
size_t vipsx_tracked_allocs(void) { return vips_tracked_get_allocs(); }
const char *vipsx_error_buffer(void) { return vips_error_buffer(); }
void vipsx_error_clear(void) { vips_error_clear(); }
int vipsx_has_field(VipsImage *image, const char *name) {
	return image != NULL && name != NULL && vips_image_get_typeof(image, name) != 0;
}

int vipsx_keep_none(void) { return (int) VIPS_FOREIGN_KEEP_NONE; }
int vipsx_keep_all(void) { return (int) VIPS_FOREIGN_KEEP_ALL; }
void vipsx_free(void *ptr) { g_free(ptr); }

static const char *non_empty(const char *s) {
	return (s != NULL && s[0] != '\0') ? s : NULL;
}

VipsImage *vipsx_image_from_buffer(const void *buf, size_t len, const char *options) {
	if (buf == NULL || len == 0) {
		vips_error("vipsx", "image buffer is empty");
		return NULL;
	}
	return vips_image_new_from_buffer(buf, len, non_empty(options), NULL);
}

typedef struct {
	void *data;
	size_t len;
} VipsxSourceBuffer;

static void vipsx_source_buffer_free(gpointer data) {
	VipsxSourceBuffer *source = (VipsxSourceBuffer *) data;
	if (source != NULL) {
		g_free(source->data);
		g_free(source);
	}
}

VipsImage *vipsx_image_from_buffer_copy(const void *buf, size_t len, const char *options) {
	if (buf == NULL || len == 0) {
		vips_error("vipsx", "image buffer is empty");
		return NULL;
	}
	VipsxSourceBuffer *source = g_new0(VipsxSourceBuffer, 1);
	if (source == NULL) {
		vips_error("vipsx", "out of memory allocating buffer wrapper");
		return NULL;
	}
	source->data = g_malloc(len);
	if (source->data == NULL) {
		g_free(source);
		vips_error("vipsx", "out of memory copying image buffer");
		return NULL;
	}
	memcpy(source->data, buf, len);
	source->len = len;
	VipsImage *image = vips_image_new_from_buffer(source->data, len, non_empty(options), NULL);
	if (image == NULL) {
		vipsx_source_buffer_free(source);
		return NULL;
	}
	g_object_set_data_full(G_OBJECT(image), "vipsx-source-buffer", source, vipsx_source_buffer_free);
	return image;
}

int vipsx_has_source_buffer(VipsImage *image) {
	if (image == NULL) return 0;
	return g_object_get_data(G_OBJECT(image), "vipsx-source-buffer") != NULL ? 1 : 0;
}

VipsImage *vipsx_reload_buffer(VipsImage *source, const char *options) {
	if (source == NULL) {
		vips_error("vipsx", "source image is NULL");
		return NULL;
	}
	VipsxSourceBuffer *buf = (VipsxSourceBuffer *) g_object_get_data(G_OBJECT(source), "vipsx-source-buffer");
	if (buf == NULL || buf->data == NULL || buf->len == 0) {
		vips_error("vipsx", "source image has no retained buffer");
		return NULL;
	}
	VipsImage *image = vips_image_new_from_buffer(buf->data, buf->len, non_empty(options), NULL);
	if (image == NULL) {
		return NULL;
	}
	g_object_set_data_full(G_OBJECT(image), "vipsx-source-owner", g_object_ref(source), g_object_unref);
	return image;
}

VipsImage *vipsx_image_from_file(const char *path, const char *options) {
	if (path == NULL || path[0] == '\0') {
		vips_error("vipsx", "image path is empty");
		return NULL;
	}
	const char *opts = non_empty(options);
	if (opts == NULL) {
		return vips_image_new_from_file(path, NULL);
	}
	char *name = g_strdup_printf("%s[%s]", path, opts);
	if (name == NULL) {
		vips_error("vipsx", "out of memory building filename");
		return NULL;
	}
	VipsImage *out = vips_image_new_from_file(name, NULL);
	g_free(name);
	return out;
}

int vipsx_thumbnail_buffer(const void *buf, size_t len, VipsImage **out,
	int width, int height, int size, int crop, int no_rotate, const char *options) {
	if (buf == NULL || len == 0) {
		vips_error("vipsx", "thumbnail buffer is empty");
		return -1;
	}
	VipsxSourceBuffer *source = g_new0(VipsxSourceBuffer, 1);
	if (source == NULL) {
		vips_error("vipsx", "out of memory allocating thumbnail buffer");
		return -1;
	}
	source->data = g_malloc(len);
	if (source->data == NULL) {
		g_free(source);
		vips_error("vipsx", "out of memory copying thumbnail buffer");
		return -1;
	}
	memcpy(source->data, buf, len);
	source->len = len;
	const void *copy = source->data;
	const char *opts = non_empty(options);
	int result = 0;
	if (height > 0 && opts != NULL) {
		result = vips_thumbnail_buffer((void *) copy, len, out, width,
			"height", height,
			"size", (VipsSize) size,
			"crop", (VipsInteresting) crop,
			"no_rotate", no_rotate ? TRUE : FALSE,
			"option_string", opts,
			NULL);
	} else if (height > 0) {
		result = vips_thumbnail_buffer((void *) copy, len, out, width,
			"height", height,
			"size", (VipsSize) size,
			"crop", (VipsInteresting) crop,
			"no_rotate", no_rotate ? TRUE : FALSE,
			NULL);
	} else if (opts != NULL) {
		result = vips_thumbnail_buffer((void *) copy, len, out, width,
			"size", (VipsSize) size,
			"crop", (VipsInteresting) crop,
			"no_rotate", no_rotate ? TRUE : FALSE,
			"option_string", opts,
			NULL);
	} else {
		result = vips_thumbnail_buffer((void *) copy, len, out, width,
			"size", (VipsSize) size,
			"crop", (VipsInteresting) crop,
			"no_rotate", no_rotate ? TRUE : FALSE,
			NULL);
	}
	if (result != 0 || out == NULL || *out == NULL) {
		vipsx_source_buffer_free(source);
		if (result == 0) {
			vips_error("vipsx", "thumbnail returned no image");
			return -1;
		}
		return result;
	}
	g_object_set_data_full(G_OBJECT(*out), "vipsx-source-buffer", source, vipsx_source_buffer_free);
	return 0;
}

int vipsx_thumbnail_image(VipsImage *in, VipsImage **out,
	int width, int height, int size, int crop, int no_rotate) {
	if (height > 0) {
		return vips_thumbnail_image(in, out, width,
			"height", height,
			"size", (VipsSize) size,
			"crop", (VipsInteresting) crop,
			"no_rotate", no_rotate ? TRUE : FALSE,
			NULL);
	}
	return vips_thumbnail_image(in, out, width,
		"size", (VipsSize) size,
		"crop", (VipsInteresting) crop,
		"no_rotate", no_rotate ? TRUE : FALSE,
		NULL);
}

VipsImage *vipsx_ref(VipsImage *image) {
	if (image == NULL) return NULL;
	return VIPS_IMAGE(g_object_ref(image));
}

void vipsx_unref(VipsImage *image) {
	if (image != NULL) g_object_unref(image);
}

int vipsx_copy_image(VipsImage *in, VipsImage **out) {
	return vips_copy(in, out, NULL);
}

int vipsx_copy_memory(VipsImage *in, VipsImage **out) {
	VipsImage *copy = vips_image_copy_memory(in);
	if (copy == NULL) return -1;
	*out = copy;
	return 0;
}

static int has_alpha(VipsImage *in) {
	int bands = vips_image_get_bands(in);
	VipsInterpretation interp = vips_image_get_interpretation(in);
	return ((bands == 2 && interp == VIPS_INTERPRETATION_B_W) ||
		(bands == 4 && interp != VIPS_INTERPRETATION_CMYK) ||
		(bands == 5 && interp == VIPS_INTERPRETATION_CMYK)) ? 1 : 0;
}

int vipsx_autorot(VipsImage *in, VipsImage **out) {
	return vips_autorot(in, out, NULL);
}

int vipsx_rot(VipsImage *in, VipsImage **out, int angle) {
	int normalized = angle % 360;
	if (normalized < 0) normalized += 360;
	VipsAngle rot = VIPS_ANGLE_D0;
	switch (normalized) {
		case 45:
			return vips_rot45(in, out, "angle", VIPS_ANGLE45_D45, NULL);
		case 90:
			rot = VIPS_ANGLE_D90;
			break;
		case 135:
			return vips_rot45(in, out, "angle", VIPS_ANGLE45_D135, NULL);
		case 180:
			rot = VIPS_ANGLE_D180;
			break;
		case 225:
			return vips_rot45(in, out, "angle", VIPS_ANGLE45_D225, NULL);
		case 270:
			rot = VIPS_ANGLE_D270;
			break;
		case 315:
			return vips_rot45(in, out, "angle", VIPS_ANGLE45_D315, NULL);
		default:
			rot = VIPS_ANGLE_D0;
			break;
	}
	return vips_rot(in, out, rot, NULL);
}

int vipsx_rotate(VipsImage *in, VipsImage **out, double angle) {
	return vips_rotate(in, out, angle, NULL);
}

int vipsx_flip(VipsImage *in, VipsImage **out, int direction) {
	VipsDirection dir = direction == 0 ? VIPS_DIRECTION_HORIZONTAL : VIPS_DIRECTION_VERTICAL;
	return vips_flip(in, out, dir, NULL);
}

int vipsx_extract_area(VipsImage *in, VipsImage **out, int left, int top, int width, int height) {
	if (left < 0 || top < 0 || width <= 0 || height <= 0) {
		vips_error("vipsx", "extract area requires non-negative origin and positive size");
		return -1;
	}
	return vips_extract_area(in, out, left, top, width, height, NULL);
}

int vipsx_smartcrop(VipsImage *in, VipsImage **out, int width, int height, int interesting) {
	if (width <= 0 || height <= 0) {
		vips_error("vipsx", "smartcrop requires positive width and height");
		return -1;
	}
	if (interesting < 0) {
		return vips_smartcrop(in, out, width, height, NULL);
	}
	return vips_smartcrop(in, out, width, height, "interesting", (VipsInteresting) interesting, NULL);
}

static VipsArrayDouble *new_background_array(double r, double g, double b, int alpha) {
	double values[4] = {r, g, b, 0.0};
	if (alpha) {
		values[3] = 255.0;
		return vips_array_double_new(values, 4);
	}
	return vips_array_double_new(values, 3);
}

int vipsx_embed(VipsImage *in, VipsImage **out, int left, int top, int width, int height,
	int extend, int alpha, double r, double g, double b) {
	if (width <= 0 || height <= 0) {
		vips_error("vipsx", "embed requires positive width and height");
		return -1;
	}
	VipsArrayDouble *bg = new_background_array(r, g, b, alpha);
	if (bg == NULL) return -1;
	int result = vips_embed(in, out, left, top, width, height,
		"extend", (VipsExtend) extend,
		"background", bg,
		NULL);
	vips_area_unref(VIPS_AREA(bg));
	return result;
}

int vipsx_find_trim(VipsImage *in, int *left, int *top, int *width, int *height,
	double r, double g, double b, double threshold) {
	if (left == NULL || top == NULL || width == NULL || height == NULL) return -1;
	VipsArrayDouble *bg = new_background_array(r, g, b, has_alpha(in));
	if (bg == NULL) return -1;
	int result = vips_find_trim(in, left, top, width, height,
		"background", bg,
		"threshold", threshold,
		NULL);
	vips_area_unref(VIPS_AREA(bg));
	return result;
}

int vipsx_flatten(VipsImage *in, VipsImage **out, double r, double g, double b) {
	VipsInterpretation interp = vips_image_get_interpretation(in);
	int sixteen = interp == VIPS_INTERPRETATION_RGB16 || interp == VIPS_INTERPRETATION_GREY16;
	double max_alpha = sixteen ? 65535.0 : 255.0;
	if (sixteen) {
		r = 65535.0 * r / 255.0;
		g = 65535.0 * g / 255.0;
		b = 65535.0 * b / 255.0;
	}
	VipsArrayDouble *bg = new_background_array(r, g, b, 0);
	if (bg == NULL) return -1;
	int result = vips_flatten(in, out,
		"background", bg,
		"max_alpha", max_alpha,
		NULL);
	vips_area_unref(VIPS_AREA(bg));
	return result;
}

int vipsx_shrink(VipsImage *in, VipsImage **out, double hshrink, double vshrink) {
	return vips_shrink(in, out, hshrink, vshrink, NULL);
}

int vipsx_reduce(VipsImage *in, VipsImage **out, double hshrink, double vshrink) {
	return vips_reduce(in, out, hshrink, vshrink, NULL);
}

int vipsx_affine(VipsImage *in, VipsImage **out, double a, double b, double c, double d,
	int extend, const char *interpolator) {
	const char *name = non_empty(interpolator);
	VipsInterpolate *interp = vips_interpolate_new(name != NULL ? name : "bicubic");
	if (interp == NULL) return -1;
	int result = vips_affine(in, out, a, b, c, d,
		"interpolate", interp,
		"extend", (VipsExtend) extend,
		NULL);
	g_object_unref(interp);
	return result;
}

int vipsx_zoom(VipsImage *in, VipsImage **out, int xfac, int yfac) {
	if (xfac <= 0 || yfac <= 0) {
		vips_error("vipsx", "zoom factors must be positive");
		return -1;
	}
	return vips_zoom(in, out, xfac, yfac, NULL);
}

double vipsx_interpolator_window_size(const char *name) {
	const char *n = non_empty(name);
	if (n == NULL) return 0.0;
	VipsInterpolate *interp = vips_interpolate_new(n);
	if (interp == NULL) return 0.0;
	double size = (double) vips_interpolate_get_window_size(interp);
	g_object_unref(interp);
	return size;
}

int vipsx_gaussblur(VipsImage *in, VipsImage **out, double sigma, double min_ampl) {
	return vips_gaussblur(in, out, sigma, "min_ampl", min_ampl, NULL);
}

int vipsx_sharpen(VipsImage *in, VipsImage **out, int radius,
	double x1, double y2, double y3, double m1, double m2) {
	return vips_sharpen(in, out,
		"radius", radius,
		"x1", x1,
		"y2", y2,
		"y3", y3,
		"m1", m1,
		"m2", m2,
		NULL);
}

int vipsx_gamma(VipsImage *in, VipsImage **out, double exponent) {
	if (exponent <= 0.0) {
		vips_error("vipsx", "gamma exponent must be positive");
		return -1;
	}
	return vips_gamma(in, out, "exponent", 1.0 / exponent, NULL);
}

int vipsx_linear1(VipsImage *in, VipsImage **out, double a, double b) {
	return vips_linear1(in, out, a, b, NULL);
}

int vipsx_invert(VipsImage *in, VipsImage **out) {
	return vips_invert(in, out, NULL);
}

int vipsx_hist_norm(VipsImage *in, VipsImage **out) {
	return vips_hist_norm(in, out, NULL);
}

int vipsx_colourspace(VipsImage *in, VipsImage **out, int interpretation) {
	return vips_colourspace(in, out, (VipsInterpretation) interpretation, NULL);
}

int vipsx_colourspace_supported(VipsImage *in) {
	return vips_colourspace_issupported(in) ? 1 : 0;
}

int vipsx_icc_transform_embedded(VipsImage *in, VipsImage **out, const char *output_profile) {
	return vips_icc_transform(in, out, output_profile, "embedded", TRUE, NULL);
}

int vipsx_icc_transform_explicit(VipsImage *in, VipsImage **out,
	const char *output_profile, const char *input_profile) {
	return vips_icc_transform(in, out, output_profile,
		"input_profile", input_profile,
		"embedded", FALSE,
		NULL);
}

int vipsx_image_get_bands(VipsImage *in) {
	if (in == NULL) return 0;
	return vips_image_get_bands(in);
}

int vipsx_image_get_interpretation(VipsImage *in) {
	if (in == NULL) return 0;
	return (int) vips_image_get_interpretation(in);
}

int vipsx_image_interpretation_from_name(const char *name) {
	if (name == NULL || name[0] == '\0') return -1;
	return vips_enum_from_nick("vipsx", VIPS_TYPE_INTERPRETATION, name);
}

const char *vipsx_image_interpretation_nick(int interpretation) {
	return vips_enum_nick(VIPS_TYPE_INTERPRETATION, interpretation);
}

int vipsx_image_get_orientation_meta(VipsImage *in) {
	if (in == NULL) return 0;
	return (int) vips_image_get_orientation(in);
}

int vipsx_image_get_page_height(VipsImage *in) {
	if (in == NULL) return 0;
	return vips_image_get_page_height(in);
}

int vipsx_image_get_n_pages(VipsImage *in) {
	if (in == NULL) return 0;
	return vips_image_get_n_pages(in);
}

double vipsx_image_get_xres(VipsImage *in) {
	if (in == NULL) return 0.0;
	return vips_image_get_xres(in);
}

double vipsx_image_get_yres(VipsImage *in) {
	if (in == NULL) return 0.0;
	return vips_image_get_yres(in);
}

int vipsx_image_has_profile(VipsImage *in) {
	if (in == NULL) return 0;
	return vips_image_get_typeof(in, VIPS_META_ICC_NAME) != 0 ? 1 : 0;
}

void vipsx_image_remove_profile(VipsImage *in) {
	if (in != NULL) vips_image_remove(in, VIPS_META_ICC_NAME);
}

int vipsx_image_has_alpha(VipsImage *in) {
	if (in == NULL) return 0;
	int bands = vips_image_get_bands(in);
	VipsInterpretation interp = vips_image_get_interpretation(in);
	if ((bands == 2 && interp == VIPS_INTERPRETATION_B_W) ||
		(bands == 4 && interp != VIPS_INTERPRETATION_CMYK) ||
		(bands == 5 && interp == VIPS_INTERPRETATION_CMYK)) {
		return 1;
	}
	return 0;
}

int vipsx_image_get_int_flexible(VipsImage *in, const char *name, int *out) {
	if (in == NULL || name == NULL || out == NULL) return -1;
	GType type = vips_image_get_typeof(in, name);
	if (type == 0) return 1;
	if (vips_image_get_int(in, name, out) == 0) return 0;
	vips_error_clear();
	if (type == G_TYPE_STRING || g_type_is_a(type, G_TYPE_STRING)) {
		const char *s = NULL;
		if (vips_image_get_string(in, name, &s) == 0 && s != NULL) {
			*out = atoi(s);
			return 0;
		}
		vips_error_clear();
	}
	return -1;
}

int vipsx_image_get_string_flexible(VipsImage *in, const char *name, const char **out) {
	if (in == NULL || name == NULL || out == NULL) return -1;
	GType type = vips_image_get_typeof(in, name);
	if (type == 0) return 1;
	if (type == G_TYPE_STRING || g_type_is_a(type, G_TYPE_STRING)) {
		return vips_image_get_string(in, name, out);
	}
	if (type == G_TYPE_INT || type == G_TYPE_DOUBLE || type == G_TYPE_UINT) {
		int value = 0;
		if (vips_image_get_int(in, name, &value) == 0) {
			// callers only use numeric EXIF via get_int_flexible; avoid temp strings
			*out = NULL;
			return 2;
		}
		vips_error_clear();
	}
	return vips_image_get_string(in, name, out);
}

int vipsx_image_remove_field(VipsImage *in, const char *name) {
	if (in == NULL || name == NULL) return 0;
	return vips_image_remove(in, name) ? 1 : 0;
}

int vipsx_image_get_int(VipsImage *in, const char *name, int *out) {
	if (in == NULL || name == NULL || out == NULL) return -1;
	return vips_image_get_int(in, name, out);
}

int vipsx_image_get_double(VipsImage *in, const char *name, double *out) {
	if (in == NULL || name == NULL || out == NULL) return -1;
	return vips_image_get_double(in, name, out);
}

int vipsx_image_get_string(VipsImage *in, const char *name, const char **out) {
	if (in == NULL || name == NULL || out == NULL) return -1;
	return vips_image_get_string(in, name, out);
}

int vipsx_image_remove(VipsImage *in, const char *name) {
	if (in == NULL || name == NULL) return 0;
	return vips_image_remove(in, name) ? 1 : 0;
}

int vipsx_save_jpeg(VipsImage *in, void **buf, size_t *len,
	int keep, int quality, int interlace, int optimize_coding) {
	return vips_jpegsave_buffer(in, buf, len,
		"keep", (VipsForeignKeep) keep,
		"Q", quality,
		"interlace", interlace ? TRUE : FALSE,
		"optimize_coding", optimize_coding ? TRUE : FALSE,
		NULL);
}

int vipsx_save_png(VipsImage *in, void **buf, size_t *len,
	int keep, int compression, int quality, int interlace, int palette, int effort) {
	if (effort > 0) {
		return vips_pngsave_buffer(in, buf, len,
			"keep", (VipsForeignKeep) keep,
			"compression", compression,
			"Q", quality,
			"interlace", interlace ? TRUE : FALSE,
			"filter", VIPS_FOREIGN_PNG_FILTER_ALL,
			"palette", palette ? TRUE : FALSE,
			"effort", effort,
			NULL);
	}
	return vips_pngsave_buffer(in, buf, len,
		"keep", (VipsForeignKeep) keep,
		"compression", compression,
		"Q", quality,
		"interlace", interlace ? TRUE : FALSE,
		"filter", VIPS_FOREIGN_PNG_FILTER_ALL,
		"palette", palette ? TRUE : FALSE,
		NULL);
}

int vipsx_save_webp(VipsImage *in, void **buf, size_t *len,
	int keep, int quality, int lossless, int effort) {
	if (effort >= 0) {
		return vips_webpsave_buffer(in, buf, len,
			"keep", (VipsForeignKeep) keep,
			"Q", quality,
			"lossless", lossless ? TRUE : FALSE,
			"effort", effort,
			NULL);
	}
	return vips_webpsave_buffer(in, buf, len,
		"keep", (VipsForeignKeep) keep,
		"Q", quality,
		"lossless", lossless ? TRUE : FALSE,
		NULL);
}

int vipsx_save_tiff(VipsImage *in, void **buf, size_t *len,
	int keep, int quality) {
	return vips_tiffsave_buffer(in, buf, len,
		"keep", (VipsForeignKeep) keep,
		"Q", quality,
		NULL);
}

int vipsx_save_gif(VipsImage *in, void **buf, size_t *len, int keep) {
	return vips_gifsave_buffer(in, buf, len,
		"keep", (VipsForeignKeep) keep,
		NULL);
}

int vipsx_save_heif(VipsImage *in, void **buf, size_t *len,
	int keep, int quality, int lossless) {
	return vips_heifsave_buffer(in, buf, len,
		"keep", (VipsForeignKeep) keep,
		"Q", quality,
		"lossless", lossless ? TRUE : FALSE,
		NULL);
}

int vipsx_save_avif(VipsImage *in, void **buf, size_t *len,
	int keep, int quality, int lossless, int effort) {
	if (effort >= 0) {
		return vips_heifsave_buffer(in, buf, len,
			"keep", (VipsForeignKeep) keep,
			"Q", quality,
			"lossless", lossless ? TRUE : FALSE,
			"compression", VIPS_FOREIGN_HEIF_COMPRESSION_AV1,
			"effort", effort,
			NULL);
	}
	return vips_heifsave_buffer(in, buf, len,
		"keep", (VipsForeignKeep) keep,
		"Q", quality,
		"lossless", lossless ? TRUE : FALSE,
		"compression", VIPS_FOREIGN_HEIF_COMPRESSION_AV1,
		NULL);
}

int vipsx_save_jxl(VipsImage *in, void **buf, size_t *len,
	int keep, int quality, int lossless, int effort) {
	if (effort >= 0) {
		return vips_jxlsave_buffer(in, buf, len,
			"keep", (VipsForeignKeep) keep,
			"Q", quality,
			"lossless", lossless ? TRUE : FALSE,
			"effort", effort,
			NULL);
	}
	return vips_jxlsave_buffer(in, buf, len,
		"keep", (VipsForeignKeep) keep,
		"Q", quality,
		"lossless", lossless ? TRUE : FALSE,
		NULL);
}

int vipsx_save_qoi(VipsImage *in, void **buf, size_t *len, int keep) {
#if VIPS_MAJOR_VERSION > 8 || (VIPS_MAJOR_VERSION == 8 && VIPS_MINOR_VERSION >= 19)
	return vips_qoisave_buffer(in, buf, len,
		"keep", (VipsForeignKeep) keep,
		NULL);
#else
	(void) in; (void) buf; (void) len; (void) keep;
	vips_error("vipsx", "QOI encoding requires libvips 8.19 or newer");
	return -1;
#endif
}

int vipsx_save_with_suffix(VipsImage *in, const char *suffix, void **buf, size_t *len) {
	if (suffix == NULL || suffix[0] == '\0') {
		vips_error("vipsx", "save suffix is empty");
		return -1;
	}
	return vips_image_write_to_buffer(in, suffix, buf, len, NULL);
}

int vipsx_type_find(const char *basename, const char *nickname) {
	GType type = vips_type_find(basename, nickname);
	return type != 0 ? 1 : 0;
}

int vipsx_foreign_find_load_buffer(const void *buf, size_t len) {
	return vips_foreign_find_load_buffer(buf, len) != NULL ? 1 : 0;
}

const char *vipsx_foreign_find_load_buffer_name(const void *buf, size_t len) {
	return vips_foreign_find_load_buffer(buf, len);
}

int vipsx_foreign_find_save_buffer(const char *suffix) {
	return vips_foreign_find_save_buffer(suffix) != NULL ? 1 : 0;
}

int vipsx_image_loader_name(VipsImage *in, const char **out) {
	if (in == NULL || out == NULL) return -1;
	return vips_image_get_string(in, "vips-loader", out);
}
