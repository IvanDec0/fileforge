#ifndef VIPSX_BRIDGE_H
#define VIPSX_BRIDGE_H

#include <stddef.h>
#include <stdint.h>
#include <vips/vips.h>
#include <vips/foreign.h>

#ifdef __cplusplus
extern "C" {
#endif

/* Initialization and process-global configuration. */
int vipsx_init(const char *argv0);
void vipsx_shutdown(void);
const char *vipsx_version_string(void);
int vipsx_version_major(void);
int vipsx_version_minor(void);
int vipsx_version_micro(void);
int vipsx_concurrency_get(void);
void vipsx_set_concurrency(int concurrency);
void vipsx_set_cache_max_mem(size_t bytes);
void vipsx_set_cache_max_ops(int ops);
void vipsx_set_cache_trace(int enable);
void vipsx_set_vector_enabled(int enable);
size_t vipsx_tracked_mem(void);
size_t vipsx_tracked_mem_highwater(void);
size_t vipsx_tracked_allocs(void);
const char *vipsx_error_buffer(void);
void vipsx_error_clear(void);
int vipsx_has_field(VipsImage *image, const char *name);
int vipsx_keep_none(void);
int vipsx_keep_all(void);
void vipsx_free(void *ptr);

/* Loading and lifecycle. */
VipsImage *vipsx_image_from_buffer(const void *buf, size_t len, const char *options);
VipsImage *vipsx_image_from_buffer_copy(const void *buf, size_t len, const char *options);
VipsImage *vipsx_reload_buffer(VipsImage *source, const char *options);
int vipsx_has_source_buffer(VipsImage *image);
VipsImage *vipsx_image_from_file(const char *path, const char *options);
int vipsx_thumbnail_buffer(const void *buf, size_t len, VipsImage **out,
	int width, int height, int size, int crop, int no_rotate, const char *options);
int vipsx_thumbnail_image(VipsImage *in, VipsImage **out,
	int width, int height, int size, int crop, int no_rotate);
VipsImage *vipsx_ref(VipsImage *image);
void vipsx_unref(VipsImage *image);
int vipsx_copy_image(VipsImage *in, VipsImage **out);
int vipsx_copy_memory(VipsImage *in, VipsImage **out);

/* Transformations. */
int vipsx_autorot(VipsImage *in, VipsImage **out);
int vipsx_rot(VipsImage *in, VipsImage **out, int angle);
int vipsx_rotate(VipsImage *in, VipsImage **out, double angle);
int vipsx_flip(VipsImage *in, VipsImage **out, int direction);
int vipsx_extract_area(VipsImage *in, VipsImage **out, int left, int top, int width, int height);
int vipsx_smartcrop(VipsImage *in, VipsImage **out, int width, int height, int interesting);
int vipsx_embed(VipsImage *in, VipsImage **out, int left, int top, int width, int height,
	int extend, int alpha, double r, double g, double b);
int vipsx_find_trim(VipsImage *in, int *left, int *top, int *width, int *height,
	double r, double g, double b, double threshold);
int vipsx_flatten(VipsImage *in, VipsImage **out, double r, double g, double b);
int vipsx_shrink(VipsImage *in, VipsImage **out, double hshrink, double vshrink);
int vipsx_reduce(VipsImage *in, VipsImage **out, double hshrink, double vshrink);
int vipsx_affine(VipsImage *in, VipsImage **out, double a, double b, double c, double d,
	int extend, const char *interpolator);
int vipsx_zoom(VipsImage *in, VipsImage **out, int xfac, int yfac);
double vipsx_interpolator_window_size(const char *name);

/* Effects and colour. */
int vipsx_gaussblur(VipsImage *in, VipsImage **out, double sigma, double min_ampl);
int vipsx_sharpen(VipsImage *in, VipsImage **out, int radius,
	double x1, double y2, double y3, double m1, double m2);
int vipsx_gamma(VipsImage *in, VipsImage **out, double exponent);
int vipsx_linear1(VipsImage *in, VipsImage **out, double a, double b);
int vipsx_invert(VipsImage *in, VipsImage **out);
int vipsx_hist_norm(VipsImage *in, VipsImage **out);
int vipsx_colourspace(VipsImage *in, VipsImage **out, int interpretation);
int vipsx_colourspace_supported(VipsImage *in);
int vipsx_icc_transform_embedded(VipsImage *in, VipsImage **out, const char *output_profile);
int vipsx_icc_transform_explicit(VipsImage *in, VipsImage **out,
	const char *output_profile, const char *input_profile);

/* Metadata helpers. */
int vipsx_image_get_bands(VipsImage *in);
int vipsx_image_get_interpretation(VipsImage *in);
int vipsx_image_interpretation_from_name(const char *name);
const char *vipsx_image_interpretation_nick(int interpretation);
int vipsx_image_get_orientation_meta(VipsImage *in);
int vipsx_image_get_page_height(VipsImage *in);
int vipsx_image_get_n_pages(VipsImage *in);
double vipsx_image_get_xres(VipsImage *in);
double vipsx_image_get_yres(VipsImage *in);
int vipsx_image_has_profile(VipsImage *in);
void vipsx_image_remove_profile(VipsImage *in);
int vipsx_image_has_alpha(VipsImage *in);
int vipsx_image_get_int(VipsImage *in, const char *name, int *out);
int vipsx_image_get_int_flexible(VipsImage *in, const char *name, int *out);
int vipsx_image_get_string_flexible(VipsImage *in, const char *name, const char **out);
int vipsx_image_remove_field(VipsImage *in, const char *name);
int vipsx_image_get_double(VipsImage *in, const char *name, double *out);
int vipsx_image_get_string(VipsImage *in, const char *name, const char **out);
int vipsx_image_remove(VipsImage *in, const char *name);

/* Encoding. */
int vipsx_save_jpeg(VipsImage *in, void **buf, size_t *len,
	int keep, int quality, int interlace, int optimize_coding);
int vipsx_save_png(VipsImage *in, void **buf, size_t *len,
	int keep, int compression, int quality, int interlace, int palette, int effort);
int vipsx_save_webp(VipsImage *in, void **buf, size_t *len,
	int keep, int quality, int lossless, int effort);
int vipsx_save_tiff(VipsImage *in, void **buf, size_t *len,
	int keep, int quality);
int vipsx_save_gif(VipsImage *in, void **buf, size_t *len, int keep);
int vipsx_save_heif(VipsImage *in, void **buf, size_t *len,
	int keep, int quality, int lossless);
int vipsx_save_avif(VipsImage *in, void **buf, size_t *len,
	int keep, int quality, int lossless, int effort);
int vipsx_save_jxl(VipsImage *in, void **buf, size_t *len,
	int keep, int quality, int lossless, int effort);
int vipsx_save_qoi(VipsImage *in, void **buf, size_t *len, int keep);
int vipsx_save_with_suffix(VipsImage *in, const char *suffix, void **buf, size_t *len);

/* Capability probing. */
int vipsx_type_find(const char *basename, const char *nickname);
int vipsx_foreign_find_load_buffer(const void *buf, size_t len);
const char *vipsx_foreign_find_load_buffer_name(const void *buf, size_t len);
int vipsx_foreign_find_save_buffer(const char *suffix);
int vipsx_image_loader_name(VipsImage *in, const char **out);

#ifdef __cplusplus
}
#endif

#endif
