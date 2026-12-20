#ifndef GROTZ_GUI_H
#define GROTZ_GUI_H

#include <stdint.h>
#include <stddef.h>

typedef struct GrotzWindow GrotzWindow;

enum GrotzChoice { GROTZ_OPEN, GROTZ_SAVE, GROTZ_RESTORE, GROTZ_RESOURCES };

int grotz_run(uintptr_t handle, const char *version, const unsigned char *resources, size_t resources_size);
void grotz_recent_clear(GrotzWindow *ui);
void grotz_recent_add(GrotzWindow *ui, const char *title, const char *path);
void grotz_recent_title(GrotzWindow *ui, uint32_t index, const char *title);
int grotz_confirm_open_story(GrotzWindow *ui);
void grotz_story_title(GrotzWindow *ui, const char *title);
void grotz_reset(GrotzWindow *ui, const char *title);
void grotz_append(GrotzWindow *ui, const char *text, int length);
void grotz_title_image(GrotzWindow *ui, int width, int height, const unsigned char *pixels);
void grotz_bitmap_text(GrotzWindow *ui, int width, int height, const unsigned char *pixels, const char *label);
void grotz_glyphs(GrotzWindow *ui, int width, int height, int cell_width, const unsigned char *pixels);
void grotz_status(GrotzWindow *ui, const char *text);
void grotz_command(GrotzWindow *ui, uint64_t id, const char *initial, int limit, uint32_t keys, int resume,
                   int x, int y, int width, int timed);
void grotz_key(GrotzWindow *ui, uint64_t id, int more, int timed);
void grotz_discard_input(GrotzWindow *ui);
void grotz_clear(GrotzWindow *ui);
void grotz_frame(GrotzWindow *ui, int width, int height, int cell_width, int cell_height, int positioned, int reset_art, const unsigned char *pixels);
void grotz_panel(GrotzWindow *ui, int x, int y, int width, int height, const char *text);
void grotz_show_frame(GrotzWindow *ui);
void grotz_finished(GrotzWindow *ui);
void grotz_choose(GrotzWindow *ui, enum GrotzChoice choice, uint64_t id, const char *initial_path);
void grotz_resource_notice(GrotzWindow *ui, const char *message, int offer_choice);
void grotz_error(GrotzWindow *ui, const char *message);
int grotz_story_information(GrotzWindow *ui, const char *path, int version, int release,
                            const char *serial, const char *checksum, const char *graphics,
                            const char *resources, const char *title);
void grotz_close_story_information(GrotzWindow *ui);
void grotz_story_metadata(GrotzWindow *ui, const char *text, const char *url, const char *status);

#endif
