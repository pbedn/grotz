//go:build gnome && linux && cgo

#include <adwaita.h>
#include <pango/pangocairo.h>
#include <sys/xattr.h>
#include "gui.h"
#include "_cgo_export.h"

typedef struct {
    int x, y, width, height;
    char *text;
} Panel;

struct GrotzWindow {
    uintptr_t handle;
    const char *version;
    AdwApplication *application;
    GtkWindow *window;
    GtkWidget *header;
    GtkWidget *open;
    GtkWidget *recent_button;
    GtkMenuButton *menu_button;
    GtkListBox *recent_list;
    AdwWindowTitle *title;
    AdwToastOverlay *toasts;
    AdwToast *resource_notice;
    GtkLabel *status;
    GtkLabel *upper;
    GtkDrawingArea *canvas;
    GtkOverlay *screen_overlay;
    GtkStack *body;
    GtkPicture *title_image;
    GtkWidget *start;
    cairo_surface_t *glyphs;
    int glyph_cell_width;
    cairo_surface_t *art;
    GPtrArray *panels;
    int frame_width, frame_height, cell_width, cell_height;
    gboolean positioned;
    GtkWidget *reading;
    GtkTextView *story;
    GtkTextBuffer *transcript;
    GtkTextMark *turn_start;
    GtkTextMark *page_top;
    GtkAdjustment *vertical;
    GtkSearchBar *search;
    GtkSearchEntry *query;
    GtkEntry *command;
    GtkWidget *more;
    GtkWidget *page_more;
    guint page_check;
    gboolean paging;
    GtkWidget *key_hint;
    GtkWidget *input_widget;
    GtkTextChildAnchor *input_anchor;
    int prompt_x, prompt_y, prompt_width;
#if GTK_CHECK_VERSION(4, 10, 0)
    GCancellable *chooser;
#else
    GtkFileChooserNative *chooser;
#endif
    gboolean closing;
    enum GrotzChoice choice;
    uint64_t chooser_id;
    uint64_t input_id;
    uint32_t keys;
    gboolean waiting_key;
    GtkCssProvider *style;
    GPtrArray *history;
    char *draft;
    guint history_index;
    guint poll;
    guint focus_idle;
    guint scroll_tick;
    guint scroll_idle;
#if ADW_CHECK_VERSION(1, 5, 0)
    AdwDialog *preferences;
#else
    GtkWindow *preferences;
#endif
    GtkWidget *reference;
    GtkWidget *story_dialog;
    gboolean reload_graphics;
    gboolean loaded;
    GtkLabel *metadata_details;
    GtkLabel *metadata_status;
    GtkLinkButton *metadata_link;
    GtkLabel *font_preview;
    GtkWidget *cursor_preview;
    guint cursor_preview_tick;
    gint64 cursor_preview_start;
    gint64 cursor_preview_period;
    GtkTextTag *reading_font;
    PangoFontDescription *font;
    guint palette;
    GtkRange *cursor_width_slider;
    int cursor_width;
    int command_inset;
    guint cursor_blink;
    guint appearance_save;
    int font_zoom;
};

static gboolean graphics_enabled(GrotzWindow *ui);
static void ask_reload(GrotzWindow *ui, gboolean graphics);
static void apply_palette(AdwStyleManager *manager, GParamSpec *prop, GrotzWindow *ui);
static void queue_story_focus(GrotzWindow *ui);

static const char *command_text(GrotzWindow *ui) {
    return gtk_editable_get_text(GTK_EDITABLE(ui->command));
}

static void set_command(GrotzWindow *ui, const char *text) {
    gtk_editable_set_text(GTK_EDITABLE(ui->command), text);
    gtk_editable_set_position(GTK_EDITABLE(ui->command), -1);
}

static gboolean scroll_to_transcript_bottom(gpointer data) {
    GrotzWindow *ui = data;
    ui->scroll_idle = 0;
    if (!ui->closing && !ui->paging && ui->page_check == 0 &&
        !gtk_search_bar_get_search_mode(ui->search) && gtk_widget_get_mapped(ui->reading)) {
        GtkAdjustment *vertical = ui->vertical;
        double bottom = gtk_adjustment_get_upper(vertical) - gtk_adjustment_get_page_size(vertical);
        gtk_adjustment_set_value(vertical, MAX(gtk_adjustment_get_lower(vertical), bottom));
    }
    queue_story_focus(ui);
    return G_SOURCE_REMOVE;
}

static gboolean scroll_latest_after_layout(GtkWidget *reading, GdkFrameClock *clock, gpointer data) {
    GrotzWindow *ui = data;
    ui->scroll_tick = 0;
    /* A tick starts before layout. Use the resulting viewport and text bounds at idle. */
    ui->scroll_idle = g_idle_add(scroll_to_transcript_bottom, ui);
    return G_SOURCE_REMOVE;
}

static void scroll_latest(GrotzWindow *ui) {
    if (ui->scroll_tick == 0 && ui->scroll_idle == 0 && gtk_widget_get_mapped(ui->reading))
        ui->scroll_tick = gtk_widget_add_tick_callback(ui->reading, scroll_latest_after_layout, ui, NULL);
}

static void cancel_scroll_latest(GrotzWindow *ui) {
    if (ui->scroll_tick != 0) {
        gtk_widget_remove_tick_callback(ui->reading, ui->scroll_tick);
        ui->scroll_tick = 0;
    }
    g_clear_handle_id(&ui->scroll_idle, g_source_remove);
}

static void allow_open(GrotzWindow *ui, gboolean allowed) {
    GActionMap *actions = G_ACTION_MAP(ui->application);
    GSimpleAction *open = G_SIMPLE_ACTION(g_action_map_lookup_action(actions, "open"));
    g_simple_action_set_enabled(open, allowed);
    gtk_widget_set_sensitive(ui->recent_button,
                             allowed && gtk_widget_get_first_child(GTK_WIDGET(ui->recent_list)) != NULL);
}

void grotz_recent_clear(GrotzWindow *ui) {
    GtkWidget *child;
    while ((child = gtk_widget_get_first_child(GTK_WIDGET(ui->recent_list))) != NULL)
        gtk_list_box_remove(ui->recent_list, child);
    gtk_widget_set_sensitive(ui->recent_button, FALSE);
}

static char *story_display_path(const char *path) {
    const char *attribute = "user.document-portal.host-path";
    // Read the original filename bytes directly, since GIO escapes xattr values.
    ssize_t size = getxattr(path, attribute, NULL, 0);
    if (size > 0) {
        g_autofree char *host_path = g_malloc(size + 1);
        size = getxattr(path, attribute, host_path, size);
        if (size > 0 && *host_path != '\0') {
            host_path[size] = '\0';
            return g_filename_display_name(host_path);
        }
    }
    return g_filename_display_name(path);
}

void grotz_recent_add(GrotzWindow *ui, const char *title, const char *path) {
    g_autofree char *display_path = story_display_path(path);
    GtkWidget *row = gtk_list_box_row_new();
    GtkWidget *labels = gtk_box_new(GTK_ORIENTATION_VERTICAL, 2);
    gtk_widget_set_margin_start(labels, 12);
    gtk_widget_set_margin_end(labels, 12);
    gtk_widget_set_margin_top(labels, 8);
    gtk_widget_set_margin_bottom(labels, 8);

    GtkWidget *heading = gtk_label_new(title);
    gtk_label_set_xalign(GTK_LABEL(heading), 0);
    gtk_label_set_wrap(GTK_LABEL(heading), TRUE);
    gtk_label_set_wrap_mode(GTK_LABEL(heading), PANGO_WRAP_WORD_CHAR);
    gtk_widget_add_css_class(heading, "heading");
    gtk_box_append(GTK_BOX(labels), heading);
    GtkWidget *subtitle = gtk_label_new(display_path);
    gtk_label_set_xalign(GTK_LABEL(subtitle), 0);
    gtk_label_set_wrap(GTK_LABEL(subtitle), TRUE);
    gtk_label_set_wrap_mode(GTK_LABEL(subtitle), PANGO_WRAP_WORD_CHAR);
    gtk_widget_add_css_class(subtitle, "caption");
    gtk_widget_add_css_class(subtitle, "dim-label");
    gtk_box_append(GTK_BOX(labels), subtitle);

    gtk_widget_set_tooltip_text(row, display_path);
    gtk_list_box_row_set_child(GTK_LIST_BOX_ROW(row), labels);
    gtk_list_box_append(ui->recent_list, row);
    GAction *open = g_action_map_lookup_action(G_ACTION_MAP(ui->application), "open");
    gtk_widget_set_sensitive(ui->recent_button, g_action_get_enabled(open));
}

void grotz_recent_title(GrotzWindow *ui, uint32_t index, const char *title) {
    GtkListBoxRow *row = gtk_list_box_get_row_at_index(ui->recent_list, index);
    if (row != NULL) {
        GtkWidget *labels = gtk_list_box_row_get_child(row);
        gtk_label_set_text(GTK_LABEL(gtk_widget_get_first_child(labels)), title);
    }
}

static void open_recent(GtkListBox *list, GtkListBoxRow *row, GrotzWindow *ui) {
    if (ui->chooser != NULL || ui->story_dialog != NULL || !gtk_widget_is_sensitive(ui->recent_button))
        return;
    gtk_menu_button_popdown(GTK_MENU_BUTTON(ui->recent_button));
    grotzOpenRecent(ui->handle, ui, gtk_list_box_row_get_index(row));
}

static gboolean menu_visible(GtkMenuButton *button) {
    GtkPopover *menu = gtk_menu_button_get_popover(button);
    return menu != NULL && gtk_widget_get_mapped(GTK_WIDGET(menu));
}

static gboolean story_input_blocked(GrotzWindow *ui) {
#if ADW_CHECK_VERSION(1, 5, 0)
    if (adw_application_window_get_visible_dialog(ADW_APPLICATION_WINDOW(ui->window)) != NULL)
        return TRUE;
#endif
    return ui->closing || ui->chooser != NULL || ui->preferences != NULL || ui->reference != NULL ||
           ui->story_dialog != NULL || gtk_search_bar_get_search_mode(ui->search) ||
           menu_visible(ui->menu_button) || menu_visible(GTK_MENU_BUTTON(ui->recent_button));
}

static gboolean restore_story_focus(gpointer data) {
    GrotzWindow *ui = data;
    ui->focus_idle = 0;
    GtkWidget *input = ui->paging ? ui->page_more : ui->input_widget;
    if (ui->page_check != 0 || (!ui->paging && (ui->scroll_tick != 0 || ui->scroll_idle != 0)) ||
        ui->input_id == 0 ||
        (input != GTK_WIDGET(ui->command) && input != ui->more && input != ui->page_more) ||
        !gtk_window_is_active(ui->window) || story_input_blocked(ui) ||
        !gtk_widget_get_mapped(input) || !gtk_widget_is_sensitive(input))
        return G_SOURCE_REMOVE;

    GtkWidget *focus = gtk_window_get_focus(ui->window);
    if (focus != input && (focus == NULL || !gtk_widget_is_ancestor(focus, input))) {
        if (input == GTK_WIDGET(ui->command))
            gtk_entry_grab_focus_without_selecting(ui->command);
        else
            gtk_widget_grab_focus(input);
    }
    return G_SOURCE_REMOVE;
}

static void queue_story_focus(GrotzWindow *ui) {
    /* Let GTK finish the click or dismiss the transient before moving focus. */
    if (!ui->closing && ui->focus_idle == 0)
        ui->focus_idle = g_idle_add(restore_story_focus, ui);
}

static gboolean story_pointer_event(GtkEventControllerLegacy *controller, GdkEvent *event, GrotzWindow *ui) {
    if (gdk_event_get_event_type(event) == GDK_BUTTON_RELEASE &&
        gdk_button_event_get_button(event) == GDK_BUTTON_PRIMARY)
        queue_story_focus(ui);
    return GDK_EVENT_PROPAGATE;
}

static void story_menu_unmapped(GtkWidget *menu, GrotzWindow *ui) {
    queue_story_focus(ui);
}

static void story_window_changed(GtkWindow *window, GParamSpec *prop, GrotzWindow *ui) {
    if (gtk_window_is_active(window))
        queue_story_focus(ui);
}

static void set_command_ready(GrotzWindow *ui, gboolean ready) {
    allow_open(ui, ready);
    gtk_widget_set_sensitive(GTK_WIDGET(ui->command), ready);
    if (ready)
        queue_story_focus(ui);
}

static int transcript_end_y(GrotzWindow *ui) {
    GtkTextIter end;
    GdkRectangle line;
    gtk_text_buffer_get_end_iter(ui->transcript, &end);
    gtk_text_view_get_iter_location(ui->story, &end, &line);
    return line.y + line.height;
}

static void finish_page(GrotzWindow *ui) {
    ui->paging = FALSE;
    gtk_widget_set_visible(ui->page_more, FALSE);
    if (ui->input_widget == GTK_WIDGET(ui->command))
        gtk_widget_set_sensitive(GTK_WIDGET(ui->command), TRUE);
    if (!gtk_search_bar_get_search_mode(ui->search))
        scroll_latest(ui);
    queue_story_focus(ui);
}

static gboolean check_output_page(gpointer data) {
    GrotzWindow *ui = data;
    ui->page_check = 0;
    if (gtk_search_bar_get_search_mode(ui->search)) {
        queue_story_focus(ui);
        return G_SOURCE_REMOVE;
    }

    GdkRectangle visible, start_line;
    GtkTextIter start;
    gtk_text_view_get_visible_rect(ui->story, &visible);
    gtk_text_buffer_get_iter_at_mark(ui->transcript, &start, ui->turn_start);
    gtk_text_view_get_iter_location(ui->story, &start, &start_line);
    if (visible.height > 0 && transcript_end_y(ui) - start_line.y > visible.height) {
        cancel_scroll_latest(ui);
        ui->paging = TRUE;
        gtk_widget_set_sensitive(GTK_WIDGET(ui->command), FALSE);
        gtk_widget_set_visible(ui->page_more, TRUE);
        gtk_text_buffer_move_mark(ui->transcript, ui->page_top, &start);
        gtk_text_view_scroll_to_mark(ui->story, ui->page_top, 0, TRUE, 0, 0);
        queue_story_focus(ui);
    } else {
        finish_page(ui);
    }
    return G_SOURCE_REMOVE;
}

static void show_input_page(GrotzWindow *ui, gboolean timed) {
    if (ui->positioned || timed) {
        finish_page(ui);
        return;
    }
    if (ui->page_check == 0)
        ui->page_check = g_idle_add_full(GTK_TEXT_VIEW_PRIORITY_VALIDATE + 1, check_output_page, ui, NULL);
}

static void advance_output_page(GtkButton *button, GrotzWindow *ui) {
    if (!ui->paging || story_input_blocked(ui))
        return;
    GdkRectangle visible, line;
    GtkTextIter top;
    gtk_text_view_get_visible_rect(ui->story, &visible);
    gtk_text_view_get_iter_at_location(ui->story, &top, gtk_text_view_get_left_margin(ui->story), visible.y);
    gtk_text_view_get_iter_location(ui->story, &top, &line);
    int step = MAX(visible.height / 2, visible.height - line.height);
    if (transcript_end_y(ui) <= visible.y + visible.height + step) {
        finish_page(ui);
        return;
    }
    gtk_adjustment_set_value(ui->vertical, gtk_adjustment_get_value(ui->vertical) + MAX(1, step));
}

static void reset_output_page(GrotzWindow *ui) {
    g_clear_handle_id(&ui->page_check, g_source_remove);
    ui->paging = FALSE;
    gtk_widget_set_visible(ui->page_more, FALSE);
}

static void mark_turn_start(GrotzWindow *ui) {
    GtkTextIter end;
    gtk_text_buffer_get_end_iter(ui->transcript, &end);
    gtk_text_buffer_move_mark(ui->transcript, ui->turn_start, &end);
}

static void detach_input(GrotzWindow *ui) {
    if (ui->input_anchor != NULL) {
        GtkTextIter start, end;
        gtk_text_view_remove(ui->story, ui->input_widget);
        gtk_text_buffer_get_iter_at_child_anchor(ui->transcript, &start, ui->input_anchor);
        end = start;
        gtk_text_iter_forward_char(&end);
        gtk_text_buffer_delete(ui->transcript, &start, &end);
        g_clear_object(&ui->input_anchor);
    } else if (ui->input_widget != NULL) {
        gtk_overlay_remove_overlay(ui->screen_overlay, ui->input_widget);
    }
    ui->input_widget = NULL;
}

static void size_command(GrotzWindow *ui) {
    GtkWidget *command = GTK_WIDGET(ui->command);
    if (ui->positioned || ui->input_widget != command) {
        gtk_widget_set_size_request(command, -1, -1);
        return;
    }

    GdkRectangle visible;
    gtk_text_view_get_visible_rect(ui->story, &visible);
    int available = visible.width - gtk_text_view_get_left_margin(ui->story)
                    - gtk_text_view_get_right_margin(ui->story);
    if (available <= 0)
        return;

    GtkWidget *editor = GTK_WIDGET(gtk_editable_get_delegate(GTK_EDITABLE(ui->command)));
    g_autoptr(PangoLayout) layout = gtk_widget_create_pango_layout(editor, command_text(ui));
    pango_layout_set_attributes(layout, gtk_entry_get_attributes(ui->command));
    int text_width, minimum_width;
    pango_layout_get_pixel_size(layout, &text_width, NULL);
    pango_layout_set_text(layout, "000000000000", -1);
    pango_layout_get_pixel_size(layout, &minimum_width, NULL);

    // Fit the whole command when possible, leaving space for the caret at the end.
    int desired = MAX(text_width, minimum_width) + 2 * ui->command_inset + 4;
    int requested, width = MIN(desired, available);
    gtk_widget_get_size_request(command, &requested, NULL);
    if (requested != width) {
        gtk_widget_set_size_request(command, width, -1);
        gtk_widget_queue_resize(GTK_WIDGET(ui->story));
    }
}

static void command_viewport_changed(GtkAdjustment *adjustment, GParamSpec *property, GrotzWindow *ui) {
    size_command(ui);
}

static void align_command(GtkEditable *editable, GrotzWindow *ui) {
    size_command(ui);
    int descent = 0;
    if (!ui->positioned && ui->input_widget == GTK_WIDGET(ui->command)) {
        GtkWidget *text = GTK_WIDGET(gtk_editable_get_delegate(editable));
        int height, baseline;
        gtk_widget_measure(text, GTK_ORIENTATION_VERTICAL, -1, &height, NULL, &baseline, NULL);
        /* Text anchors sit entirely above the baseline. Let the editor use the line's descent. */
        if (baseline >= 0)
            descent = height - baseline;
    }
    gtk_widget_set_margin_bottom(GTK_WIDGET(ui->command), -descent);
}

static void mount_input(GrotzWindow *ui, GtkWidget *widget) {
    detach_input(ui);
    ui->input_widget = widget;
    if (ui->positioned) {
        gtk_overlay_add_overlay(ui->screen_overlay, widget);
        if (widget == GTK_WIDGET(ui->command))
            align_command(GTK_EDITABLE(ui->command), ui);
        return;
    }
    GtkTextIter end;
    gtk_text_buffer_get_end_iter(ui->transcript, &end);
    if (widget == GTK_WIDGET(ui->command)) {
        if (gtk_text_iter_starts_line(&end)) {
            gtk_text_buffer_insert_with_tags(ui->transcript, &end, "> ", -1, ui->reading_font, NULL);
        } else {
            GtkTextIter prev = end;
            gtk_text_iter_backward_char(&prev);
            if (!g_unichar_isspace(gtk_text_iter_get_char(&prev)))
                gtk_text_buffer_insert_with_tags(ui->transcript, &end, " ", 1, ui->reading_font, NULL);
        }
    }
    ui->input_anchor = g_object_ref(gtk_text_buffer_create_child_anchor(ui->transcript, &end));
    gtk_text_view_add_child_at_anchor(ui->story, widget, ui->input_anchor);
    if (widget == GTK_WIDGET(ui->command))
        align_command(GTK_EDITABLE(ui->command), ui);
}

void grotz_discard_input(GrotzWindow *ui) {
    reset_output_page(ui);
    ui->input_id = 0;
    ui->waiting_key = FALSE;
    set_command(ui, "");
    detach_input(ui);
    set_command_ready(ui, FALSE);
}

void grotz_command(GrotzWindow *ui, uint64_t id, const char *initial, int limit, uint32_t keys, int resume,
                   int x, int y, int width, int timed) {
    (void)limit;
    gboolean already_editing = ui->input_id != 0 && !ui->waiting_key;
    ui->input_id = id;
    ui->keys = keys;
    ui->waiting_key = FALSE;
    ui->prompt_x = x;
    ui->prompt_y = y;
    ui->prompt_width = width;
    gtk_entry_set_max_length(ui->command, 255);
    if (!resume || !already_editing)
        set_command(ui, initial);
    if (ui->input_widget != GTK_WIDGET(ui->command)) {
        mount_input(ui, GTK_WIDGET(ui->command));
        show_input_page(ui, timed);
        set_command_ready(ui, TRUE);
    } else if (ui->positioned) {
        gtk_widget_queue_allocate(GTK_WIDGET(ui->screen_overlay));
    }
}

void grotz_key(GrotzWindow *ui, uint64_t id, int more, int timed) {
    gboolean already_waiting = ui->waiting_key;
    ui->input_id = id;
    ui->waiting_key = TRUE;
    GtkWidget *control = more ? ui->more : ui->key_hint;
    if (ui->input_widget != control) {
        mount_input(ui, control);
        show_input_page(ui, timed || more);
    }
    if (!already_waiting) {
        set_command_ready(ui, FALSE);
        allow_open(ui, TRUE);
    }
    if (more)
        queue_story_focus(ui);
}

void grotz_clear(GrotzWindow *ui) {
    cancel_scroll_latest(ui);
    reset_output_page(ui);
    detach_input(ui);
    gtk_text_buffer_set_text(ui->transcript, "", 0);
    mark_turn_start(ui);
}

void grotz_finished(GrotzWindow *ui) {
    grotz_discard_input(ui);
    allow_open(ui, TRUE);
    if (!gtk_search_bar_get_search_mode(ui->search))
        scroll_latest(ui);
}

void grotz_status(GrotzWindow *ui, const char *text) {
    gtk_label_set_text(ui->status, text);
    gtk_widget_set_visible(GTK_WIDGET(ui->status), *text != '\0');
}

void grotz_error(GrotzWindow *ui, const char *message) {
    char *escaped = g_markup_escape_text(message, -1);
    adw_toast_overlay_add_toast(ui->toasts, adw_toast_new(escaped));
    g_free(escaped);
}

static void choose_graphics(AdwToast *toast, GrotzWindow *ui) {
    grotz_choose(ui, GROTZ_RESOURCES, 0, NULL);
}

void grotz_resource_notice(GrotzWindow *ui, const char *message, int offer_choice) {
    char *escaped = g_markup_escape_text(message, -1);
    AdwToast *toast = adw_toast_new(escaped);
    g_free(escaped);
    g_clear_object(&ui->resource_notice);
    ui->resource_notice = g_object_ref(toast);
    if (offer_choice) {
        adw_toast_set_button_label(toast, "Restart with Graphics…");
        adw_toast_set_timeout(toast, 0);
        g_signal_connect(toast, "button-clicked", G_CALLBACK(choose_graphics), ui);
    }
    adw_toast_overlay_add_toast(ui->toasts, toast);
}

static void allow_story_actions(GrotzWindow *ui, gboolean allowed) {
    const char *names[] = { "story-info", "close-story", "reset-game", "find", "latest" };
    for (guint i = 0; i < G_N_ELEMENTS(names); i++) {
        GAction *action = g_action_map_lookup_action(G_ACTION_MAP(ui->application), names[i]);
        g_simple_action_set_enabled(G_SIMPLE_ACTION(action), allowed);
    }
}

void grotz_story_title(GrotzWindow *ui, const char *title) {
    adw_window_title_set_title(ui->title, title);
    gtk_window_set_title(ui->window, title);
}

void grotz_reset(GrotzWindow *ui, const char *title) {
    if (ui->story_dialog != NULL) {
        GtkWidget *dialog = g_steal_pointer(&ui->story_dialog);
        g_signal_handlers_disconnect_by_data(dialog, ui);
#if ADW_CHECK_VERSION(1, 6, 0)
        adw_dialog_force_close(ADW_DIALOG(dialog));
#else
        gtk_window_destroy(GTK_WINDOW(dialog));
#endif
    }
    if (ui->resource_notice != NULL) {
        adw_toast_dismiss(ui->resource_notice);
        g_clear_object(&ui->resource_notice);
    }
    ui->loaded = title != NULL;
    allow_story_actions(ui, ui->loaded);
    grotz_story_title(ui, ui->loaded ? title : "Grotz");
    grotz_status(ui, "");
    grotz_title_image(ui, 0, 0, NULL);
    gtk_search_bar_set_search_mode(ui->search, FALSE);
    gtk_editable_set_text(GTK_EDITABLE(ui->query), "");
    grotz_clear(ui);
    g_ptr_array_set_size(ui->history, 0);
    g_clear_pointer(&ui->draft, g_free);
    ui->history_index = 0;
    grotz_discard_input(ui);
    grotz_frame(ui, 0, 0, 1, 1, FALSE, TRUE, NULL);
    grotz_show_frame(ui);
    if (!ui->loaded) {
        gtk_stack_set_visible_child_name(ui->body, "empty");
        allow_open(ui, TRUE);
        gtk_widget_grab_focus(ui->open);
    }
}

static gboolean follows_story(GrotzWindow *ui) {
    double visible_end = gtk_adjustment_get_value(ui->vertical) + gtk_adjustment_get_page_size(ui->vertical);
    return ui->input_id != 0 && !ui->paging && ui->page_check == 0 &&
           visible_end >= gtk_adjustment_get_upper(ui->vertical) - 24 &&
           !gtk_search_bar_get_search_mode(ui->search);
}

void grotz_append(GrotzWindow *ui, const char *text, int length) {
    gboolean follow = follows_story(ui);
    GtkTextIter end;
    if (ui->input_anchor != NULL)
        gtk_text_buffer_get_iter_at_child_anchor(ui->transcript, &end, ui->input_anchor);
    else
        gtk_text_buffer_get_end_iter(ui->transcript, &end);
    gtk_text_buffer_insert_with_tags(ui->transcript, &end, text, length, ui->reading_font, NULL);
    if (follow)
        scroll_latest(ui);
}

static void submit_command(GrotzWindow *ui, uint16_t key) {
    g_autofree char *text = g_strdup(command_text(ui));
    g_autofree char *normalized = g_strdup(text);
    gboolean restart = key == 13 && g_ascii_strcasecmp(g_strstrip(normalized), ":restart") == 0;
    gboolean help = key == 13 && g_ascii_strcasecmp(normalized, ":help") == 0;
    if (restart || help) {
        set_command(ui, "");
        ui->history_index = ui->history->len;
        g_clear_pointer(&ui->draft, g_free);
        if (restart)
            ask_reload(ui, graphics_enabled(ui));
        else
            grotzShowStoryInfo(ui->handle, ui);
        return;
    }
    if (key == 13 && *text && (ui->history->len == 0 ||
                  g_strcmp0(g_ptr_array_index(ui->history, ui->history->len - 1), text) != 0)) {
        if (ui->history->len >= 100)
            g_ptr_array_remove_index(ui->history, 0);
        g_ptr_array_add(ui->history, g_strdup(text));
    }
    uint64_t id = ui->input_id;
    ui->history_index = ui->history->len;
    g_clear_pointer(&ui->draft, g_free);
    grotz_discard_input(ui);
    mark_turn_start(ui);
    scroll_latest(ui);
    grotzSubmit(ui->handle, id, text, key);
}

static void submit(GtkEntry *entry, GrotzWindow *ui) {
    if (ui->input_id && !ui->paging && ui->page_check == 0 &&
        gtk_widget_is_sensitive(GTK_WIDGET(entry)) && ui->chooser == NULL)
        submit_command(ui, 13);
}

static uint16_t function_key(guint key) {
    switch (key) {
    case GDK_KEY_Up: return 129;
    case GDK_KEY_Down: return 130;
    case GDK_KEY_Left: return 131;
    case GDK_KEY_Right: return 132;
    case GDK_KEY_F10:
    case GDK_KEY_F11:
        return 0;
    default:
        if (key >= GDK_KEY_F1 && key <= GDK_KEY_F12)
            return 133 + key - GDK_KEY_F1;
        if (key >= GDK_KEY_KP_0 && key <= GDK_KEY_KP_9)
            return 145 + key - GDK_KEY_KP_0;
        return 0;
    }
}

static void submit_key(GrotzWindow *ui, const char *text, uint16_t key) {
    uint64_t id = ui->input_id;
    grotz_discard_input(ui);
    mark_turn_start(ui);
    grotzSubmit(ui->handle, id, (char *)text, key);
}

static void continue_page(GtkButton *button, GrotzWindow *ui) {
    if (ui->waiting_key && ui->input_widget == ui->more)
        submit_key(ui, "", 13);
}

static gboolean game_key(GtkEventControllerKey *keys, guint key, guint code,
                         GdkModifierType modifiers, GrotzWindow *ui) {
    if (story_input_blocked(ui) ||
        (modifiers & (GDK_CONTROL_MASK | GDK_ALT_MASK | GDK_SUPER_MASK)))
        return FALSE;
    if (ui->paging) {
        if (key == GDK_KEY_Return || key == GDK_KEY_KP_Enter || key == GDK_KEY_space ||
            key == GDK_KEY_Page_Down) {
            advance_output_page(NULL, ui);
            return TRUE;
        }
        return FALSE;
    }
    if (!ui->waiting_key || ui->page_check != 0)
        return FALSE;
    uint16_t special = function_key(key);
    gunichar unicode = gdk_keyval_to_unicode(key);
    if (key == GDK_KEY_Return || key == GDK_KEY_KP_Enter)
        special = 13;
    if (!special && !g_unichar_isprint(unicode))
        return FALSE;
    char text[8] = {0};
    if (!special)
        g_unichar_to_utf8(unicode, text);
    submit_key(ui, text, special);
    return TRUE;
}

static gboolean history_key(GtkEventControllerKey *keys, guint key, guint code,
                            GdkModifierType modifiers, GrotzWindow *ui) {
    if (ui->page_check != 0 || ui->paging ||
        (modifiers & (GDK_CONTROL_MASK | GDK_ALT_MASK | GDK_SHIFT_MASK)))
        return FALSE;
    uint16_t special = function_key(key);
    if (ui->input_id && special && (ui->keys & (1u << (special - 129)))) {
        submit_command(ui, special);
        return TRUE;
    }
    if (key == GDK_KEY_Up && ui->history_index > 0) {
        if (ui->history_index == ui->history->len) {
            g_free(ui->draft);
            ui->draft = g_strdup(command_text(ui));
        }
        ui->history_index--;
    } else if (key == GDK_KEY_Down && ui->history_index < ui->history->len) {
        ui->history_index++;
    } else {
        return FALSE;
    }
    set_command(ui, ui->history_index == ui->history->len
                    ? ui->draft : g_ptr_array_index(ui->history, ui->history_index));
    return TRUE;
}

static void find_text(GrotzWindow *ui, gboolean next) {
    const char *query = gtk_editable_get_text(GTK_EDITABLE(ui->query));
    GtkTextIter start, match_start, match_end;
    gtk_text_buffer_get_start_iter(ui->transcript, &start);
    if (!*query) {
        gtk_text_buffer_place_cursor(ui->transcript, &start);
        return;
    }
    if (next)
        gtk_text_buffer_get_selection_bounds(ui->transcript, NULL, &start);
    gboolean found = gtk_text_iter_forward_search(&start, query, GTK_TEXT_SEARCH_CASE_INSENSITIVE,
                                                  &match_start, &match_end, NULL);
    if (!found && next) {
        gtk_text_buffer_get_start_iter(ui->transcript, &start);
        found = gtk_text_iter_forward_search(&start, query, GTK_TEXT_SEARCH_CASE_INSENSITIVE,
                                             &match_start, &match_end, NULL);
    }
    if (found) {
        gtk_text_buffer_select_range(ui->transcript, &match_start, &match_end);
        gtk_text_view_scroll_to_iter(ui->story, &match_start, 0.1, TRUE, 0, 0.35);
    } else {
        gtk_text_buffer_place_cursor(ui->transcript, &start);
    }
}

static void search_changed(GtkSearchEntry *entry, GrotzWindow *ui) {
    find_text(ui, FALSE);
}

static void search_next(GtkSearchEntry *entry, GrotzWindow *ui) {
    find_text(ui, TRUE);
}

static void search_toggled(GtkSearchBar *bar, GParamSpec *prop, GrotzWindow *ui) {
    grotz_show_frame(ui);
    if (gtk_search_bar_get_search_mode(bar)) {
        cancel_scroll_latest(ui);
        if (ui->paging) {
            GdkRectangle visible;
            GtkTextIter top;
            gtk_text_view_get_visible_rect(ui->story, &visible);
            gtk_text_view_get_iter_at_location(ui->story, &top, gtk_text_view_get_left_margin(ui->story), visible.y);
            gtk_text_buffer_move_mark(ui->transcript, ui->page_top, &top);
            gtk_widget_set_visible(ui->page_more, FALSE);
        }
        gtk_widget_grab_focus(GTK_WIDGET(ui->query));
    } else {
        if (ui->paging) {
            gtk_widget_set_visible(ui->page_more, TRUE);
            gtk_text_view_scroll_to_mark(ui->story, ui->page_top, 0, TRUE, 0, 0);
        } else {
            scroll_latest(ui);
        }
        queue_story_focus(ui);
    }
}

static void complete_file_choice(GrotzWindow *ui, enum GrotzChoice choice, uint64_t id, GFile *file) {
    char *path = file ? g_file_get_path(file) : NULL;
    if (file != NULL && path == NULL)
        grotz_error(ui, "Select a file on this computer.");
    grotzFileChosen(ui->handle, ui, choice, id, path);
    g_free(path);
    queue_story_focus(ui);
}

static gboolean story_dropped(GtkDropTarget *target, const GValue *value,
                              double x, double y, GrotzWindow *ui) {
    GAction *open = g_action_map_lookup_action(G_ACTION_MAP(ui->application), "open");
    if (!g_action_get_enabled(open) || ui->chooser != NULL ||
        ui->story_dialog != NULL || ui->preferences != NULL || ui->reference != NULL)
        return FALSE;

    GFile *file = NULL;
#if GTK_CHECK_VERSION(4, 6, 0)
    if (G_VALUE_HOLDS(value, GDK_TYPE_FILE_LIST)) {
        GdkFileList *file_list = g_value_get_boxed(value);
        g_autoptr(GSList) files = file_list ? gdk_file_list_get_files(file_list) : NULL;
        if (files != NULL && files->next != NULL) {
            grotz_error(ui, "Drop one story file at a time.");
            return TRUE;
        }
        file = files ? G_FILE(files->data) : NULL;
    }
#endif
    if (G_VALUE_HOLDS(value, G_TYPE_FILE))
        file = g_value_get_object(value);
    if (file == NULL)
        return FALSE;

    complete_file_choice(ui, GROTZ_OPEN, 0, file);
    return TRUE;
}

#if GTK_CHECK_VERSION(4, 10, 0)
static void file_selected(GObject *source, GAsyncResult *result, gpointer data) {
    GrotzWindow *ui = data;
    GtkFileDialog *dialog = GTK_FILE_DIALOG(source);
    GError *error = NULL;
    GFile *file = ui->choice == GROTZ_SAVE
        ? gtk_file_dialog_save_finish(dialog, result, &error)
        : gtk_file_dialog_open_finish(dialog, result, &error);
    g_clear_object(&ui->chooser);
    if (!ui->closing) {
        if (error != NULL &&
            !g_error_matches(error, GTK_DIALOG_ERROR, GTK_DIALOG_ERROR_DISMISSED) &&
            !g_error_matches(error, GTK_DIALOG_ERROR, GTK_DIALOG_ERROR_CANCELLED) &&
            !g_error_matches(error, G_IO_ERROR, G_IO_ERROR_CANCELLED))
            grotz_error(ui, error->message);
        complete_file_choice(ui, ui->choice, ui->chooser_id, file);
    }
    g_clear_object(&file);
    g_clear_error(&error);
    g_application_release(G_APPLICATION(ui->application));
}
#else
static void file_selected(GtkNativeDialog *dialog, int response, GrotzWindow *ui) {
    GFile *file = response == GTK_RESPONSE_ACCEPT
        ? gtk_file_chooser_get_file(GTK_FILE_CHOOSER(dialog)) : NULL;
    g_clear_object(&ui->chooser);
    complete_file_choice(ui, ui->choice, ui->chooser_id, file);
    g_clear_object(&file);
}
#endif

void grotz_choose(GrotzWindow *ui, enum GrotzChoice choice, uint64_t id, const char *initial_path) {
    if (ui->chooser != NULL) {
        if (choice == GROTZ_SAVE || choice == GROTZ_RESTORE)
            grotzFileChosen(ui->handle, ui, choice, id, NULL);
        return;
    }

    const char *title = "Open Story";
    if (choice == GROTZ_SAVE)
        title = "Save Game";
    else if (choice == GROTZ_RESTORE)
        title = "Restore Game";
    else if (choice == GROTZ_RESOURCES)
        title = "Choose Graphics File";
    gboolean saving = choice == GROTZ_SAVE;
    g_autoptr(GFile) initial = initial_path ? g_file_new_for_path(initial_path) : NULL;
    g_autoptr(GFile) folder = initial ? g_file_get_parent(initial) : NULL;
    g_autofree char *basename = initial ? g_file_get_basename(initial) : NULL;
    ui->choice = choice;
    ui->chooser_id = id;
#if GTK_CHECK_VERSION(4, 10, 0)
    GtkFileDialog *dialog = gtk_file_dialog_new();
    gtk_file_dialog_set_title(dialog, title);
    gtk_file_dialog_set_modal(dialog, TRUE);
    if (folder != NULL)
        gtk_file_dialog_set_initial_folder(dialog, folder);
    if (saving && basename != NULL)
        gtk_file_dialog_set_initial_name(dialog, basename);
    else if (initial != NULL && g_file_query_exists(initial, NULL))
        gtk_file_dialog_set_initial_file(dialog, initial);
    ui->chooser = g_cancellable_new();
    // Closing the window can cancel the chooser. Keep the application alive
    // until the completion callback has released its reference to this state.
    g_application_hold(G_APPLICATION(ui->application));
    if (saving) {
        gtk_file_dialog_save(dialog, ui->window, ui->chooser, file_selected, ui);
    } else {
        gtk_file_dialog_open(dialog, ui->window, ui->chooser, file_selected, ui);
    }
    g_object_unref(dialog);
#else
    ui->chooser = gtk_file_chooser_native_new(title, ui->window,
            saving ? GTK_FILE_CHOOSER_ACTION_SAVE : GTK_FILE_CHOOSER_ACTION_OPEN,
            saving ? "_Save" : "_Open", "_Cancel");
    GtkFileChooser *chooser = GTK_FILE_CHOOSER(ui->chooser);
    if (folder != NULL)
        gtk_file_chooser_set_current_folder(chooser, folder, NULL);
    if (saving && basename != NULL)
        gtk_file_chooser_set_current_name(chooser, basename);
    else if (initial != NULL && g_file_query_exists(initial, NULL))
        gtk_file_chooser_set_file(chooser, initial, NULL);
    gtk_native_dialog_set_modal(GTK_NATIVE_DIALOG(ui->chooser), TRUE);
    g_signal_connect(ui->chooser, "response", G_CALLBACK(file_selected), ui);
    gtk_native_dialog_show(GTK_NATIVE_DIALOG(ui->chooser));
#endif
}

static GdkTexture *texture_from_rgba(const unsigned char *pixels, int width, int height) {
    GBytes *bytes = g_bytes_new(pixels, (gsize)width * height * 4);
    GdkTexture *texture = gdk_memory_texture_new(width, height, GDK_MEMORY_R8G8B8A8, bytes, width * 4);
    g_bytes_unref(bytes);
    return texture;
}

void grotz_title_image(GrotzWindow *ui, int width, int height, const unsigned char *pixels) {
    if (pixels == NULL) {
        gtk_picture_set_paintable(ui->title_image, NULL);
        gtk_stack_set_visible_child_name(ui->body, "game");
        return;
    }
    GdkTexture *texture = texture_from_rgba(pixels, width, height);
    gtk_picture_set_paintable(ui->title_image, GDK_PAINTABLE(texture));
    gtk_stack_set_visible_child_name(ui->body, "title");
    allow_open(ui, TRUE);
    gtk_widget_grab_focus(ui->start);
    g_object_unref(texture);
}

static void start_playing(GtkButton *button, GrotzWindow *ui) {
    grotz_title_image(ui, 0, 0, NULL);
    grotzStartPlaying(ui->handle);
}

static cairo_surface_t *bitmap_surface(const unsigned char *pixels, int width, int height) {
    cairo_surface_t *surface = cairo_image_surface_create(CAIRO_FORMAT_A8, width, height);
    if (cairo_surface_status(surface) == CAIRO_STATUS_SUCCESS) {
        cairo_surface_flush(surface);
        unsigned char *dest = cairo_image_surface_get_data(surface);
        int stride = cairo_image_surface_get_stride(surface);
        for (int y = 0; y < height; y++)
            memcpy(dest + y * stride, pixels + y * width, width);
        cairo_surface_mark_dirty(surface);
    }
    return surface;
}

static void set_foreground(GtkWidget *widget, cairo_t *cr) {
    GdkRGBA fg;
#if GTK_CHECK_VERSION(4, 10, 0)
    gtk_widget_get_color(widget, &fg);
#else
    gtk_style_context_get_color(gtk_widget_get_style_context(widget), &fg);
#endif
    gdk_cairo_set_source_rgba(cr, &fg);
}

static void draw_inline_bitmap(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
    cairo_surface_t *mask = data;
    set_foreground(GTK_WIDGET(area), cr);
    cairo_mask_surface(cr, mask, 0, 0);
}

static void free_bitmap(gpointer data) {
    cairo_surface_destroy(data);
}

void grotz_bitmap_text(GrotzWindow *ui, int width, int height, const unsigned char *pixels, const char *label) {
    gboolean follow = follows_story(ui);
    GtkTextIter end;
    if (ui->input_anchor != NULL)
        gtk_text_buffer_get_iter_at_child_anchor(ui->transcript, &end, ui->input_anchor);
    else
        gtk_text_buffer_get_end_iter(ui->transcript, &end);
    GtkTextChildAnchor *anchor = gtk_text_buffer_create_child_anchor(ui->transcript, &end);
    GtkWidget *bitmap = gtk_drawing_area_new();
    GtkDrawingArea *area = GTK_DRAWING_AREA(bitmap);
    gtk_drawing_area_set_content_width(area, width);
    gtk_drawing_area_set_content_height(area, height);
    gtk_drawing_area_set_draw_func(area, draw_inline_bitmap, bitmap_surface(pixels, width, height), free_bitmap);
    gtk_accessible_update_property(GTK_ACCESSIBLE(bitmap), GTK_ACCESSIBLE_PROPERTY_LABEL, label, -1);
    gtk_text_view_add_child_at_anchor(ui->story, bitmap, anchor);
    if (follow)
        scroll_latest(ui);
}

void grotz_glyphs(GrotzWindow *ui, int width, int height, int cell_width, const unsigned char *pixels) {
    ui->glyphs = bitmap_surface(pixels, width, height);
    ui->glyph_cell_width = cell_width;
}

static void free_panel(gpointer data) {
    Panel *p = data;
    g_free(p->text);
    g_free(p);
}

static cairo_surface_t *art_surface(const unsigned char *pixels, int width, int height) {
    cairo_surface_t *surface = cairo_image_surface_create(CAIRO_FORMAT_ARGB32, width, height);
    if (cairo_surface_status(surface) != CAIRO_STATUS_SUCCESS) {
        cairo_surface_destroy(surface);
        return NULL;
    }

    GdkTexture *texture = texture_from_rgba(pixels, width, height);
    cairo_surface_flush(surface);
    gdk_texture_download(texture, cairo_image_surface_get_data(surface),
                         cairo_image_surface_get_stride(surface));
    cairo_surface_mark_dirty(surface);
    g_object_unref(texture);
    return surface;
}

void grotz_frame(GrotzWindow *ui, int width, int height, int cell_width, int cell_height,
                 int positioned, int reset_art, const unsigned char *pixels) {
    g_clear_pointer(&ui->glyphs, cairo_surface_destroy);
    ui->frame_width = width;
    ui->frame_height = height;
    ui->cell_width = cell_width;
    ui->cell_height = cell_height;
    ui->positioned = positioned;
    g_ptr_array_set_size(ui->panels, 0);
    if (reset_art || pixels != NULL)
        g_clear_pointer(&ui->art, cairo_surface_destroy);
    if (pixels != NULL)
        ui->art = art_surface(pixels, width, height);
}

void grotz_panel(GrotzWindow *ui, int x, int y, int width, int height, const char *text) {
    Panel *panel = g_new(Panel, 1);
    *panel = (Panel){x, y, width, height, g_strdup(text)};
    g_ptr_array_add(ui->panels, panel);
}

void grotz_show_frame(GrotzWindow *ui) {
    if (ui->canvas == NULL || ui->reading == NULL)
        return;

    gboolean show_canvas = ui->positioned && !gtk_search_bar_get_search_mode(ui->search);
    gtk_widget_set_vexpand(GTK_WIDGET(ui->screen_overlay), ui->positioned);
    gtk_widget_set_visible(ui->reading, !show_canvas);
    if (ui->positioned) {
        gtk_widget_set_visible(GTK_WIDGET(ui->upper), FALSE);
        gtk_drawing_area_set_content_height(ui->canvas, 160);
        gtk_widget_set_visible(GTK_WIDGET(ui->screen_overlay), show_canvas);
        gtk_widget_queue_draw(GTK_WIDGET(ui->canvas));
        return;
    }
    if (ui->frame_width == 0) {
        const Panel *upper = ui->panels->len ? g_ptr_array_index(ui->panels, 0) : NULL;
        gtk_label_set_text(ui->upper, upper ? upper->text : "");
        gtk_widget_set_visible(GTK_WIDGET(ui->upper), upper && *upper->text);
        gtk_widget_set_visible(GTK_WIDGET(ui->screen_overlay), FALSE);
        return;
    }
    gtk_widget_set_visible(GTK_WIDGET(ui->upper), FALSE);
    gboolean visible = ui->art != NULL;
    for (guint i = 0; i < ui->panels->len; i++) {
        const Panel *panel = g_ptr_array_index(ui->panels, i);
        if (*panel->text) {
            visible = TRUE;
            break;
        }
    }
    gtk_drawing_area_set_content_height(ui->canvas, ui->glyphs ? MIN(ui->frame_height, 230) : 230);
    gtk_widget_set_visible(GTK_WIDGET(ui->screen_overlay), visible || ui->glyphs != NULL);
    gtk_widget_queue_draw(GTK_WIDGET(ui->canvas));
}

static void draw_canvas(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
    GrotzWindow *ui = data;
    if (!ui->frame_width || !ui->frame_height)
        return;

    double scale = MIN((double)width / ui->frame_width, (double)height / ui->frame_height);
    cairo_translate(cr, (width - ui->frame_width * scale)/2, (height - ui->frame_height * scale)/2);
    cairo_scale(cr, scale, scale);
    if (ui->art) {
        cairo_set_source_surface(cr, ui->art, 0, 0);
        cairo_paint(cr);
    }

    set_foreground(GTK_WIDGET(area), cr);
    if (ui->glyphs)
        cairo_mask_surface(cr, ui->glyphs, 0, 0);
    PangoLayout *layout = pango_cairo_create_layout(cr);
    PangoFontDescription *font = pango_font_description_from_string("Monospace");
    pango_font_description_set_absolute_size(font, MAX(1, ui->cell_height - 1) * PANGO_SCALE);
    pango_layout_set_font_description(layout, font);
    pango_font_description_free(font);
    double text_scale = 1.0;
    if (ui->positioned || ui->glyphs) {
        int char_width;
        pango_layout_set_text(layout, "M", 1);
        pango_layout_get_pixel_size(layout, &char_width, NULL);
        int cell_width = ui->positioned ? ui->cell_width : ui->glyph_cell_width;
        text_scale = (double)cell_width / MAX(1, char_width);
    }
    for (guint i = 0; i < ui->panels->len; i++) {
        const Panel *p = g_ptr_array_index(ui->panels, i);
        cairo_save(cr);
        cairo_rectangle(cr, p->x, p->y, p->width, p->height);
        cairo_clip(cr);
        char **lines = g_strsplit(p->text, "\n", -1);
        for (guint row = 0; lines[row]; row++) {
            cairo_save(cr);
            cairo_translate(cr, p->x, p->y + row * ui->cell_height);
            cairo_scale(cr, text_scale, 1);
            cairo_move_to(cr, 0, 0);
            pango_layout_set_text(layout, lines[row], -1);
            pango_cairo_show_layout(cr, layout);
            cairo_restore(cr);
        }
        g_strfreev(lines);
        cairo_restore(cr);
    }
    g_object_unref(layout);
}

static gboolean place_canvas_input(GtkOverlay *overlay, GtkWidget *child, GdkRectangle *allocation, GrotzWindow *ui) {
    int width = gtk_widget_get_width(GTK_WIDGET(overlay));
    int height = gtk_widget_get_height(GTK_WIDGET(overlay));
    if (width <= 0 || height <= 0 || ui->frame_width <= 0 || ui->frame_height <= 0)
        return FALSE;
    double scale = MIN((double)width / ui->frame_width, (double)height / ui->frame_height);
    double left = (width - ui->frame_width * scale) / 2;
    double top = (height - ui->frame_height * scale) / 2;
    gboolean at_prompt = child == GTK_WIDGET(ui->command) && ui->prompt_width > 0;
    int natural_width, natural_height;
    gtk_widget_measure(child, GTK_ORIENTATION_HORIZONTAL, -1, NULL, &natural_width, NULL, NULL);
    allocation->width = CLAMP(at_prompt ? (int)(ui->prompt_width * scale) : natural_width, 1, width);
    gtk_widget_measure(child, GTK_ORIENTATION_VERTICAL, allocation->width, NULL, &natural_height, NULL, NULL);
    allocation->height = CLAMP(natural_height, 1, height);
    int x = at_prompt ? (int)(left + ui->prompt_x * scale) : (width - allocation->width) / 2;
    int y = at_prompt ? (int)(top + (ui->prompt_y + ui->cell_height / 2.0) * scale - allocation->height / 2.0)
                      : (int)(top + ui->frame_height * scale) - allocation->height - 4;
    allocation->x = CLAMP(x, 0, width - allocation->width);
    allocation->y = CLAMP(y, 0, height - allocation->height);
    return TRUE;
}

typedef struct {
    const char *fg, *bg, *accent;
    const char *swatches[4];
} PaletteColors;

typedef struct {
    const char *name;
    PaletteColors light, dark;
} Palette;

static const Palette palettes[] = {
    { "System", {0}, {0} },
    { "Parchment",
      { "#392c20", "#f7edd8", "#754b2d", { "#ae6947", "#d0a860", "#7d8452", "#99585e" } },
      { "#f4dfbb", "#30251a", "#e7ae6f", { "#c57a53", "#d6b271", "#a2a46d", "#d38e94" } } },
    { "Slate",
      { "#263746", "#e7eef4", "#345d7e", { "#527894", "#79a6bb", "#828da4", "#ab738d" } },
      { "#e2edf6", "#202933", "#9dcbeb", { "#617f9d", "#78afbd", "#9faeff", "#c08ba6" } } },
    { .name = "Cobalt Neon",
      .light = { "#8ff586", "#142838", "#3ba5ff", { "#ff2320", "#e9e75c", "#8ff586", "#ba46b2" } } },
    { .name = "Adventure Time",
      .light = { "#f8dcc0", "#1f1d45", "#efc11a", { "#fc5f5a", "#9eff6e", "#1997c6", "#c8faf4" } } },
    { .name = "C64",
      .light = { "#cdc3ff", "#40318d", "#bfce72", { "#883932", "#55a049", "#8b3f96", "#67b6bd" } } },
    { .name = "Amiga Workbench",
      .light = { "#f8f8f8", "#0055aa", "#ffd18a", { "#ff8800", "#eeeeee", "#111111", "#77aadd" } } },
    { .name = "Atari ST",
      .light = { "#102415", "#e2efde", "#175539", { "#299447", "#ffffff", "#111111", "#d93636" } } },
    { .name = "ZX Spectrum",
      .light = { "#171717", "#dedede", "#0000b5", { "#d70000", "#d700d7", "#00d7d7", "#d7d700" } } },
    { .name = "Apple II",
      .light = { "#82ff88", "#050b05", "#d2ffd0", { "#0d3a13", "#14691e", "#36bc3d", "#a9fda7" } } },
    { .name = "Classic Macintosh",
      .light = { "#121212", "#fcfcfc", "#454545", { "#000000", "#777777", "#bcbcbc", "#eeeeee" } } },
    { .name = "MS-DOS",
      .light = { "#aaaaaa", "#000000", "#ffffff", { "#aa0000", "#00aa00", "#aa5500", "#5555ff" } } },
    { .name = "IBM CGA",
      .light = { "#55ffff", "#08070e", "#ff55ff", { "#00aaaa", "#aa00aa", "#ffffff", "#aaaaaa" } } },
    { .name = "Windows 95",
      .light = { "#181818", "#c0c0c0", "#000080", { "#008080", "#ffffff", "#808080", "#0000ff" } } },
    { .name = "Amstrad CPC",
      .light = { "#ffff55", "#11117e", "#66ffff", { "#ff0000", "#00ff00", "#ff00ff", "#0000ff" } } },
    { .name = "BBC Micro",
      .light = { "#fafaf0", "#090909", "#ffff00", { "#ff0000", "#00ff00", "#ff00ff", "#00ffff" } } },
    { .name = "Green Screen",
      .light = { "#a9f3a5", "#15241a", "#77d783", { "#1f6534", "#3d9b4d", "#7ddc7c", "#c5ffb4" } } },
    { .name = "Amber CRT",
      .light = { "#ffc979", "#21180d", "#ffa850", { "#703a22", "#b56331", "#ffae58", "#ffe4a8" } } },
    { "Solarized",
      { "#586e75", "#fdf6e3", "#8b5800", { "#dc322f", "#859900", "#268bd2", "#6c71c4" } },
      { "#a9b9ba", "#002b36", "#e6bc50", { "#dc322f", "#859900", "#268bd2", "#6c71c4" } } },
    { .name = "Nord",
      .light = { "#eceff4", "#2e3440", "#88c0d0", { "#bf616a", "#ebcb8b", "#a3be8c", "#b48ead" } } },
    { .name = "Dracula",
      .light = { "#f8f8f2", "#282a36", "#bd93f9", { "#ff5555", "#f1fa8c", "#50fa7b", "#ff79c6" } } },
    { "Gruvbox",
      { "#3c3836", "#fbf1c7", "#8f3f12", { "#cc241d", "#d79921", "#98971a", "#458588" } },
      { "#ebdbb2", "#282828", "#fabd2f", { "#fb4934", "#fe8019", "#b8bb26", "#83a598" } } },
    { "Catppuccin",
      { "#4c4f69", "#eff1f5", "#5a38ac", { "#d20f39", "#df8e1d", "#40a02b", "#1e66f5" } },
      { "#cdd6f4", "#1e1e2e", "#cba6f7", { "#f38ba8", "#f9e2af", "#a6e3a1", "#89b4fa" } } },
};

static const PaletteColors *palette_colors(const Palette *palette, gboolean dark) {
    return dark && palette->dark.fg != NULL ? &palette->dark : &palette->light;
}

static char *config_path(void) {
    return g_build_filename(g_get_user_config_dir(), "grotz", "appearance.ini", NULL);
}

static GSimpleAction *graphics_action(GrotzWindow *ui) {
    return G_SIMPLE_ACTION(g_action_map_lookup_action(G_ACTION_MAP(ui->application), "graphics"));
}

static gboolean graphics_enabled(GrotzWindow *ui) {
    GVariant *state = g_action_get_state(G_ACTION(graphics_action(ui)));
    gboolean enabled = g_variant_get_boolean(state);
    g_variant_unref(state);
    return enabled;
}

enum { CURSOR_WIDTH_SYSTEM = -1, CURSOR_WIDTH_MAX = 40 };
static const char *const cursor_blink_options[] = { "System Default", "Blinking", "Steady", NULL };

static double cursor_aspect_ratio(GtkWidget *widget) {
    double ratio;
    g_object_get(gtk_widget_get_settings(widget), "gtk-cursor-aspect-ratio", &ratio, NULL);
    return ratio;
}

static int cursor_stem_width(int height, double ratio) {
    return 1 + (int)(height * ratio / PANGO_SCALE);
}

static void cursor_location(PangoLayout *layout, int index, PangoRectangle *cursor) {
#if PANGO_VERSION_CHECK(1, 50, 0)
    pango_layout_get_caret_pos(layout, index, cursor, NULL);
#else
    pango_layout_get_cursor_pos(layout, index, cursor, NULL);
#endif
}

static void draw_cursor_preview(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
    GtkLabel *label = GTK_LABEL(data);
    PangoLayout *layout = gtk_label_get_layout(label);
    PangoRectangle cursor;
    cursor_location(layout, strlen(gtk_label_get_text(label)), &cursor);
    int x, y;
    gtk_label_get_layout_offsets(label, &x, &y);

    int caret_height = MAX(1, PANGO_PIXELS(cursor.height));
    int caret_width = cursor_stem_width(cursor.height, cursor_aspect_ratio(GTK_WIDGET(area)));
    set_foreground(GTK_WIDGET(area), cr);
    cairo_rectangle(cr, x + PANGO_PIXELS(cursor.x) - caret_width / 2,
                    y + PANGO_PIXELS(cursor.y), caret_width, caret_height);
    cairo_fill(cr);
}

static gboolean blink_cursor_preview(GtkWidget *preview, GdkFrameClock *clock, gpointer data) {
    GrotzWindow *ui = data;
    gint64 elapsed = MAX(0, gdk_frame_clock_get_frame_time(clock) - ui->cursor_preview_start);
    gtk_widget_set_opacity(preview, elapsed % ui->cursor_preview_period < ui->cursor_preview_period / 2);
    return G_SOURCE_CONTINUE;
}

static void update_cursor_preview(GrotzWindow *ui) {
    GtkWidget *preview = ui->cursor_preview;
    if (preview == NULL)
        return;
    if (ui->cursor_preview_tick != 0) {
        gtk_widget_remove_tick_callback(preview, ui->cursor_preview_tick);
        ui->cursor_preview_tick = 0;
    }

    gboolean blink;
    int period;
    GtkSettings *settings = gtk_widget_get_settings(preview);
    g_object_get(settings, "gtk-cursor-blink", &blink, "gtk-cursor-blink-time", &period, NULL);
    gtk_widget_set_opacity(preview, 1);
    gtk_widget_queue_draw(preview);
    if (blink) {
        ui->cursor_preview_period = MAX(1, period) * G_TIME_SPAN_MILLISECOND;
        ui->cursor_preview_start = g_get_monotonic_time();
        ui->cursor_preview_tick = gtk_widget_add_tick_callback(preview, blink_cursor_preview, ui, NULL);
    }
}

static void apply_cursor(GrotzWindow *ui) {
    GtkWidget *window = GTK_WIDGET(ui->window);
    GtkSettings *settings = gtk_widget_get_settings(window);
    double previous_ratio = cursor_aspect_ratio(window);
    if (ui->cursor_width == CURSOR_WIDTH_SYSTEM)
        gtk_settings_reset_property(settings, "gtk-cursor-aspect-ratio");
    else
        g_object_set(settings, "gtk-cursor-aspect-ratio", ui->cursor_width / 100.0, NULL);
    if (ui->cursor_blink == 0)
        gtk_settings_reset_property(settings, "gtk-cursor-blink");
    else
        g_object_set(settings, "gtk-cursor-blink", ui->cursor_blink == 1, NULL);
    if (previous_ratio != cursor_aspect_ratio(window))
        apply_palette(adw_style_manager_get_default(), NULL, ui);
    GtkWidget *editor = GTK_WIDGET(gtk_editable_get_delegate(GTK_EDITABLE(ui->command)));
    gtk_widget_queue_draw(editor);
    update_cursor_preview(ui);
}

static int load_cursor_width(GKeyFile *settings) {
    if (g_key_file_has_key(settings, "Appearance", "CursorWidth", NULL)) {
        g_autoptr(GError) error = NULL;
        int width = g_key_file_get_integer(settings, "Appearance", "CursorWidth", &error);
        return error == NULL && width >= CURSOR_WIDTH_SYSTEM && width <= CURSOR_WIDTH_MAX
            ? width : CURSOR_WIDTH_SYSTEM;
    }

    static const int preset_widths[] = { CURSOR_WIDTH_SYSTEM, 0, 10, 20 };
    guint preset = g_key_file_get_integer(settings, "Appearance", "CursorThickness", NULL);
    return preset < G_N_ELEMENTS(preset_widths) ? preset_widths[preset] : CURSOR_WIDTH_SYSTEM;
}

static void load_appearance(GrotzWindow *ui) {
    GKeyFile *settings = g_key_file_new();
    char *path = config_path();
    g_key_file_load_from_file(settings, path, G_KEY_FILE_NONE, NULL);
    GError *graphics_error = NULL;
    gboolean graphics = g_key_file_get_boolean(settings, "Display", "Graphics", &graphics_error);
    if (graphics_error != NULL) {
        g_clear_error(&graphics_error);
        graphics = TRUE;
    }
    if (grotzReload(ui->handle, ui, graphics))
        g_simple_action_set_state(graphics_action(ui), g_variant_new_boolean(graphics));
    char *font = g_key_file_get_string(settings, "Appearance", "Font", NULL);
    ui->font = pango_font_description_from_string(font && *font ? font : "Serif 14");
    ui->cursor_width = load_cursor_width(settings);
    guint blink = g_key_file_get_integer(settings, "Appearance", "CursorBlink", NULL);
    if (blink < G_N_ELEMENTS(cursor_blink_options) - 1)
        ui->cursor_blink = blink;
    char *palette = g_key_file_get_string(settings, "Appearance", "Palette", NULL);
    for (guint i = 0; i < G_N_ELEMENTS(palettes); i++) {
        if (g_strcmp0(palettes[i].name, palette) == 0) {
            ui->palette = i;
            break;
        }
    }
    g_free(palette);
    g_free(font);
    g_free(path);
    g_key_file_unref(settings);
}

static void save_appearance(GrotzWindow *ui) {
    g_clear_handle_id(&ui->appearance_save, g_source_remove);
    GKeyFile *settings = g_key_file_new();
    char *font = pango_font_description_to_string(ui->font);
    g_key_file_set_string(settings, "Appearance", "Font", font);
    g_key_file_set_string(settings, "Appearance", "Palette", palettes[ui->palette].name);
    g_key_file_set_integer(settings, "Appearance", "CursorWidth", ui->cursor_width);
    g_key_file_set_integer(settings, "Appearance", "CursorBlink", ui->cursor_blink);
    g_key_file_set_boolean(settings, "Display", "Graphics", graphics_enabled(ui));
    char *path = config_path();
    char *directory = g_path_get_dirname(path);
    if (g_mkdir_with_parents(directory, 0700) != 0 ||
        !g_key_file_save_to_file(settings, path, NULL))
        grotz_error(ui, "Appearance could not be saved.");
    g_free(directory);
    g_free(path);
    g_free(font);
    g_key_file_unref(settings);
}

static gboolean save_appearance_after_drag(gpointer data) {
    GrotzWindow *ui = data;
    ui->appearance_save = 0;
    save_appearance(ui);
    return G_SOURCE_REMOVE;
}

static PangoFontDescription *reading_font(GrotzWindow *ui) {
    PangoFontDescription *font = pango_font_description_copy(ui->font);
    int base = pango_font_description_get_size(font);
    if (base == 0)
        base = 14 * PANGO_SCALE;
    int size = CLAMP(base + ui->font_zoom * PANGO_SCALE, 8 * PANGO_SCALE, 48 * PANGO_SCALE);
    if (pango_font_description_get_size_is_absolute(font))
        pango_font_description_set_absolute_size(font, size);
    else
        pango_font_description_set_size(font, size);
    return font;
}

static void apply_font(GrotzWindow *ui) {
    g_autoptr(PangoFontDescription) font = reading_font(ui);
    g_object_set(ui->reading_font, "font-desc", font, NULL);
    PangoAttrList *command_attrs = pango_attr_list_new();
    pango_attr_list_insert(command_attrs, pango_attr_font_desc_new(font));
    gtk_entry_set_attributes(ui->command, command_attrs);
    pango_attr_list_unref(command_attrs);
    if (ui->font_preview != NULL) {
        PangoAttrList *attrs = pango_attr_list_new();
        pango_attr_list_insert(attrs, pango_attr_font_desc_new(font));
        gtk_label_set_attributes(ui->font_preview, attrs);
        pango_attr_list_unref(attrs);
    }
    apply_palette(adw_style_manager_get_default(), NULL, ui);
}

static void apply_palette(AdwStyleManager *manager, GParamSpec *prop, GrotzWindow *ui) {
    const Palette *palette = &palettes[ui->palette];
    gboolean dark = adw_style_manager_get_dark(manager);
    gboolean custom = palette->light.fg != NULL && !adw_style_manager_get_high_contrast(manager);
    GString *css = g_string_new(
        ".grotz-game {padding-bottom: 16px; background-color: @view_bg_color;}"
        ".grotz-upper {font-family: monospace; padding: 8px 20px;}"
        "entry.grotz-command, entry.grotz-command:focus-within, entry.grotz-command > text {"
        " min-height: 0; min-width: 0; margin: 0; padding: 0; border: 0;"
        " outline: none; border-radius: 0; box-shadow: none; background: transparent;}"
        ".grotz-preview {padding: 20px; border-radius: 12px;}"
        ".grotz-palette-card {padding: 7px; border-radius: 12px;}");

    /* GtkText uses its CSS font metrics for the caret in an empty command. */
    g_autoptr(PangoFontDescription) font = reading_font(ui);
    const char *family = pango_font_description_get_family(font);
    g_auto(GStrv) families = g_strsplit(family ? family : "Serif", ",", -1);
    g_string_append(css, "entry.grotz-command > text { font-family: ");
    for (guint i = 0; families[i] != NULL; i++) {
        if (i > 0)
            g_string_append(css, ", ");
        g_string_append_c(css, '"');
        for (const char *p = g_strstrip(families[i]); *p != '\0'; p++) {
            if (*p == '"' || *p == '\\' || (guchar)*p < 0x20)
                g_string_append_printf(css, "\\%02x ", (guchar)*p);
            else
                g_string_append_c(css, *p);
        }
        g_string_append_c(css, '"');
    }
    char size[G_ASCII_DTOSTR_BUF_SIZE];
    g_ascii_dtostr(size, sizeof size, (double)pango_font_description_get_size(font) / PANGO_SCALE);
    PangoStyle style = pango_font_description_get_style(font);
    /* GtkText clips at its padding box, including when the caret is at either edge. */
    g_autoptr(PangoLayout) layout = gtk_widget_create_pango_layout(GTK_WIDGET(ui->window), "");
    pango_layout_set_font_description(layout, font);
    PangoRectangle caret;
    cursor_location(layout, 0, &caret);
    ui->command_inset = (cursor_stem_width(caret.height, cursor_aspect_ratio(GTK_WIDGET(ui->window))) + 1) / 2;
    g_string_append_printf(css, "; font-size: %s%s; font-weight: %d; font-style: %s; padding: 0 %dpx;}",
        size, pango_font_description_get_size_is_absolute(font) ? "px" : "pt",
        pango_font_description_get_weight(font),
        style == PANGO_STYLE_ITALIC ? "italic" : style == PANGO_STYLE_OBLIQUE ? "oblique" : "normal", ui->command_inset);
    if (custom) {
        const PaletteColors *colors = palette_colors(palette, dark);
        g_string_append_printf(css,
            ".grotz-game, .grotz-reading-pane, .grotz-story, .grotz-story text, .grotz-upper, "
            ".grotz-canvas, .grotz-preview"
            " {color: %s; background-color: %s;}"
            "entry.grotz-command > text {color: %s; caret-color: %s;}"
            ".grotz-preview-cursor {color: %s;}"
            ".grotz-story text selection, .grotz-command selection"
            " {color: %s; background-color: %s;}",
            colors->fg, colors->bg, colors->fg, colors->accent, colors->accent, colors->bg, colors->accent);
    }
#if GTK_CHECK_VERSION(4, 12, 0)
    gtk_css_provider_load_from_string(ui->style, css->str);
#else
    gtk_css_provider_load_from_data(ui->style, css->str, css->len);
#endif
    g_string_free(css, TRUE);
    if (ui->cursor_preview != NULL)
        gtk_widget_queue_draw(ui->cursor_preview);
    align_command(GTK_EDITABLE(ui->command), ui);
    gtk_widget_queue_draw(GTK_WIDGET(ui->canvas));
}

#if GTK_CHECK_VERSION(4, 10, 0)
static void font_selected(GtkFontDialogButton *button, GParamSpec *prop, GrotzWindow *ui) {
    const PangoFontDescription *font = gtk_font_dialog_button_get_font_desc(button);
    PangoFontDescription *chosen = font ? pango_font_description_copy(font) : NULL;
#else
static void font_selected(GtkFontButton *button, GrotzWindow *ui) {
    PangoFontDescription *chosen = gtk_font_chooser_get_font_desc(GTK_FONT_CHOOSER(button));
#endif
    if (chosen == NULL)
        return;
    pango_font_description_free(ui->font);
    ui->font = chosen;
    ui->font_zoom = 0;
    apply_font(ui);
    save_appearance(ui);
}

static void set_preview_color(cairo_t *cr, const char *color) {
    GdkRGBA rgba;
    if (gdk_rgba_parse(&rgba, color))
        gdk_cairo_set_source_rgba(cr, &rgba);
}

static const PaletteColors *preview_colors(const Palette *palette, gboolean dark) {
    const PaletteColors *colors = palette_colors(palette, dark);
    static const PaletteColors system_light = { "#202020", "#f7f7f7", "#3584e4",
        { "#e66100", "#f6d32d", "#33d17a", "#9141ac" } };
    static const PaletteColors system_dark = { "#eeeeec", "#242424", "#78aeed",
        { "#ff7800", "#f8e45c", "#57e389", "#c061cb" } };
    return colors->fg != NULL ? colors : (dark ? &system_dark : &system_light);
}

static void paint_palette_preview(cairo_t *cr, int width, int height, const PaletteColors *colors) {
    cairo_save(cr);
    const double radius = MIN(7.0, MIN(width, height) / 2.0);
    const double quarter_turn = G_PI / 2;
    cairo_new_sub_path(cr);
    cairo_arc(cr, width - radius, radius, radius, -quarter_turn, 0);
    cairo_arc(cr, width - radius, height - radius, radius, 0, quarter_turn);
    cairo_arc(cr, radius, height - radius, radius, quarter_turn, G_PI);
    cairo_arc(cr, radius, radius, radius, G_PI, 3 * quarter_turn);
    cairo_close_path(cr);
    cairo_clip(cr);
    set_preview_color(cr, colors->bg);
    cairo_paint(cr);

    const int strip = 9;
    const int n = 1 + G_N_ELEMENTS(colors->swatches);
    for (int i = 0; i < n; i++) {
        const int left = width * i / n;
        const int right = width * (i + 1) / n;
        set_preview_color(cr, i == 0 ? colors->accent : colors->swatches[i - 1]);
        cairo_rectangle(cr, left, height - strip, right - left, strip);
        cairo_fill(cr);
    }

    set_preview_color(cr, colors->fg);
    PangoLayout *layout = pango_cairo_create_layout(cr);
    PangoFontDescription *font = pango_font_description_from_string("Monospace Bold 13");
    pango_layout_set_font_description(layout, font);
    pango_layout_set_text(layout, "Aa", -1);
    int line_height;
    pango_layout_get_pixel_size(layout, NULL, &line_height);
    cairo_move_to(cr, 10, MAX(0, (height - strip - line_height) / 2));
    pango_cairo_show_layout(cr, layout);
    pango_font_description_free(font);
    g_object_unref(layout);
    cairo_restore(cr);
}

static void draw_palette_preview(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer data) {
    gboolean dark = adw_style_manager_get_dark(adw_style_manager_get_default());
    paint_palette_preview(cr, width, height, preview_colors(data, dark));
}

static void redraw_palette_preview(AdwStyleManager *manager, GParamSpec *prop, GtkWidget *preview) {
    gtk_widget_queue_draw(preview);
}

static void palette_selected(GtkToggleButton *button, GrotzWindow *ui) {
    gboolean active = gtk_toggle_button_get_active(button);
    GtkWidget *check = g_object_get_data(G_OBJECT(button), "selected-indicator");
    gtk_widget_set_opacity(check, active ? 1 : 0);
    if (!active)
        return;
    ui->palette = GPOINTER_TO_UINT(g_object_get_data(G_OBJECT(button), "palette-index"));
    apply_palette(adw_style_manager_get_default(), NULL, ui);
    save_appearance(ui);
}

static GtkWidget *make_palette_gallery(GrotzWindow *ui) {
    GtkFlowBox *gallery = GTK_FLOW_BOX(gtk_flow_box_new());
    gtk_flow_box_set_selection_mode(gallery, GTK_SELECTION_NONE);
    gtk_flow_box_set_homogeneous(gallery, TRUE);
    gtk_flow_box_set_column_spacing(gallery, 8);
    gtk_flow_box_set_row_spacing(gallery, 8);
    gtk_flow_box_set_min_children_per_line(gallery, 1);
    gtk_flow_box_set_max_children_per_line(gallery, 3);

    AdwStyleManager *manager = adw_style_manager_get_default();
    GtkToggleButton *first = NULL;
    for (guint i = 0; i < G_N_ELEMENTS(palettes); i++) {
        GtkToggleButton *button = GTK_TOGGLE_BUTTON(gtk_toggle_button_new());
        if (first == NULL)
            first = button;
        else
            gtk_toggle_button_set_group(button, first);

        GtkWidget *card = gtk_box_new(GTK_ORIENTATION_VERTICAL, 5);
        gtk_widget_add_css_class(GTK_WIDGET(button), "grotz-palette-card");
        gtk_widget_set_tooltip_text(GTK_WIDGET(button), palettes[i].name);
        gtk_accessible_update_property(GTK_ACCESSIBLE(button),
                                       GTK_ACCESSIBLE_PROPERTY_LABEL, palettes[i].name, -1);

        GtkWidget *preview = gtk_drawing_area_new();
        gtk_drawing_area_set_content_width(GTK_DRAWING_AREA(preview), 104);
        gtk_drawing_area_set_content_height(GTK_DRAWING_AREA(preview), 42);
        gtk_drawing_area_set_draw_func(GTK_DRAWING_AREA(preview), draw_palette_preview,
                                       (gpointer)&palettes[i], NULL);
        g_signal_connect_object(manager, "notify::dark", G_CALLBACK(redraw_palette_preview), preview, 0);
        gtk_box_append(GTK_BOX(card), preview);

        GtkWidget *label = gtk_label_new(palettes[i].name);
        gtk_label_set_xalign(GTK_LABEL(label), 0);
        gtk_label_set_ellipsize(GTK_LABEL(label), PANGO_ELLIPSIZE_END);
        gtk_widget_set_hexpand(label, TRUE);
        GtkWidget *caption = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 3);
        gtk_box_append(GTK_BOX(caption), label);
        GtkWidget *check = gtk_image_new_from_icon_name("object-select-symbolic");
        gtk_widget_set_opacity(check, i == ui->palette ? 1 : 0);
        gtk_box_append(GTK_BOX(caption), check);
        gtk_box_append(GTK_BOX(card), caption);
        gtk_button_set_child(GTK_BUTTON(button), card);
        gtk_flow_box_insert(gallery, GTK_WIDGET(button), -1);

        g_object_set_data(G_OBJECT(button), "palette-index", GUINT_TO_POINTER(i));
        g_object_set_data(G_OBJECT(button), "selected-indicator", check);
        if (i == ui->palette)
            gtk_toggle_button_set_active(button, TRUE);
        g_signal_connect(button, "toggled", G_CALLBACK(palette_selected), ui);
    }
    return GTK_WIDGET(gallery);
}

static void clear_preferences(GrotzWindow *ui) {
    if (ui->appearance_save != 0)
        save_appearance(ui);
    if (ui->cursor_preview_tick != 0)
        gtk_widget_remove_tick_callback(ui->cursor_preview, ui->cursor_preview_tick);
    ui->font_preview = NULL;
    ui->cursor_preview = NULL;
    ui->cursor_preview_tick = 0;
    ui->cursor_width_slider = NULL;
    ui->preferences = NULL;
    queue_story_focus(ui);
}

#if ADW_CHECK_VERSION(1, 5, 0)
static void preferences_closed(AdwDialog *dialog, GrotzWindow *ui) {
    clear_preferences(ui);
}
#else
static gboolean preferences_closed(GtkWindow *window, GrotzWindow *ui) {
    clear_preferences(ui);
    return FALSE;
}
#endif

static void present_preferences(GrotzWindow *ui) {
#if ADW_CHECK_VERSION(1, 5, 0)
    adw_dialog_present(ui->preferences, GTK_WIDGET(ui->window));
#else
    gtk_window_present(ui->preferences);
#endif
}

static void cursor_width_changed(GtkRange *slider, GrotzWindow *ui) {
    ui->cursor_width = (int)gtk_range_get_value(slider);
    apply_cursor(ui);
    g_clear_handle_id(&ui->appearance_save, g_source_remove);
    ui->appearance_save = g_timeout_add(250, save_appearance_after_drag, ui);
}

static void show_cursor_width(GrotzWindow *ui) {
    double ratio = cursor_aspect_ratio(GTK_WIDGET(ui->window));
    GtkRange *slider = ui->cursor_width_slider;
    g_signal_handlers_block_by_func(slider, cursor_width_changed, ui);
    gtk_range_set_value(slider, ratio * 100);
    g_signal_handlers_unblock_by_func(slider, cursor_width_changed, ui);
}

static void reset_cursor_width(GtkButton *button, GrotzWindow *ui) {
    ui->cursor_width = CURSOR_WIDTH_SYSTEM;
    apply_cursor(ui);
    show_cursor_width(ui);
    save_appearance(ui);
}

static void cursor_blink_selected(AdwComboRow *row, GParamSpec *prop, GrotzWindow *ui) {
    ui->cursor_blink = adw_combo_row_get_selected(row);
    apply_cursor(ui);
    save_appearance(ui);
}

static AdwComboRow *add_cursor_option(AdwPreferencesGroup *group, const char *title,
                                     const char *const *options, guint selected) {
    AdwComboRow *row = ADW_COMBO_ROW(adw_combo_row_new());
    adw_preferences_row_set_title(ADW_PREFERENCES_ROW(row), title);
    g_autoptr(GtkStringList) model = gtk_string_list_new(options);
    adw_combo_row_set_model(row, G_LIST_MODEL(model));
    adw_combo_row_set_selected(row, selected);
    adw_preferences_group_add(group, GTK_WIDGET(row));
    return row;
}

static void open_preferences(GrotzWindow *ui) {
    if (ui->preferences != NULL) {
        present_preferences(ui);
        return;
    }
    AdwPreferencesPage *page = ADW_PREFERENCES_PAGE(adw_preferences_page_new());
#if ADW_CHECK_VERSION(1, 5, 0)
    ui->preferences = adw_preferences_dialog_new();
    adw_dialog_set_title(ui->preferences, "Preferences");
    adw_dialog_set_content_width(ui->preferences, 560);
    adw_dialog_set_content_height(ui->preferences, 560);
    g_signal_connect(ui->preferences, "closed", G_CALLBACK(preferences_closed), ui);
    adw_preferences_dialog_add(ADW_PREFERENCES_DIALOG(ui->preferences), page);
#else
    ui->preferences = GTK_WINDOW(adw_preferences_window_new());
    gtk_window_set_title(ui->preferences, "Preferences");
    gtk_window_set_transient_for(ui->preferences, ui->window);
    gtk_window_set_destroy_with_parent(ui->preferences, TRUE);
    gtk_window_set_modal(ui->preferences, TRUE);
    gtk_window_set_default_size(ui->preferences, 560, 560);
    g_signal_connect(ui->preferences, "close-request", G_CALLBACK(preferences_closed), ui);
    adw_preferences_window_add(ADW_PREFERENCES_WINDOW(ui->preferences), page);
#endif
    AdwPreferencesGroup *group = ADW_PREFERENCES_GROUP(adw_preferences_group_new());
    adw_preferences_group_set_title(group, "Appearance");
    adw_preferences_page_add(page, group);

    AdwActionRow *font = ADW_ACTION_ROW(adw_action_row_new());
    adw_preferences_row_set_title(ADW_PREFERENCES_ROW(font), "Reading Font");
#if GTK_CHECK_VERSION(4, 10, 0)
    GtkFontDialog *font_dialog = gtk_font_dialog_new();
    GtkWidget *picker = gtk_font_dialog_button_new(font_dialog);
    gtk_font_dialog_button_set_font_desc(GTK_FONT_DIALOG_BUTTON(picker), ui->font);
    g_signal_connect(picker, "notify::font-desc", G_CALLBACK(font_selected), ui);
#else
    GtkWidget *picker = gtk_font_button_new();
    gtk_font_chooser_set_font_desc(GTK_FONT_CHOOSER(picker), ui->font);
    g_signal_connect(picker, "font-set", G_CALLBACK(font_selected), ui);
#endif
    gtk_widget_set_valign(picker, GTK_ALIGN_CENTER);
    adw_action_row_add_suffix(font, picker);
    adw_action_row_set_activatable_widget(font, picker);
    adw_preferences_group_add(group, GTK_WIDGET(font));

    AdwPreferencesGroup *preview = ADW_PREFERENCES_GROUP(adw_preferences_group_new());
    adw_preferences_group_set_title(preview, "Preview");
    adw_preferences_page_add(page, preview);
    GtkWidget *sample = gtk_overlay_new();
    gtk_widget_add_css_class(sample, "grotz-preview");
    ui->font_preview = GTK_LABEL(gtk_label_new("You are standing in an open field.\n\n> "));
    gtk_label_set_xalign(ui->font_preview, 0);
    gtk_label_set_wrap(ui->font_preview, TRUE);
    gtk_overlay_set_child(GTK_OVERLAY(sample), GTK_WIDGET(ui->font_preview));
    ui->cursor_preview = gtk_drawing_area_new();
    gtk_widget_set_can_target(ui->cursor_preview, FALSE);
    gtk_widget_add_css_class(ui->cursor_preview, "grotz-preview-cursor");
    gtk_drawing_area_set_draw_func(GTK_DRAWING_AREA(ui->cursor_preview), draw_cursor_preview,
                                   ui->font_preview, NULL);
    gtk_overlay_add_overlay(GTK_OVERLAY(sample), ui->cursor_preview);
    adw_preferences_group_add(preview, sample);

    AdwPreferencesGroup *cursor = ADW_PREFERENCES_GROUP(adw_preferences_group_new());
    adw_preferences_group_set_title(cursor, "Command Cursor");
    adw_preferences_page_add(page, cursor);
    AdwActionRow *width = ADW_ACTION_ROW(adw_action_row_new());
    adw_preferences_row_set_title(ADW_PREFERENCES_ROW(width), "Width");
    GtkWidget *slider = gtk_scale_new_with_range(GTK_ORIENTATION_HORIZONTAL, 0, CURSOR_WIDTH_MAX, 1);
    ui->cursor_width_slider = GTK_RANGE(slider);
    gtk_scale_set_draw_value(GTK_SCALE(slider), FALSE);
    gtk_range_set_round_digits(GTK_RANGE(slider), 0);
    gtk_widget_set_size_request(slider, 150, -1);
    gtk_widget_set_valign(slider, GTK_ALIGN_CENTER);
    gtk_accessible_update_property(GTK_ACCESSIBLE(slider), GTK_ACCESSIBLE_PROPERTY_LABEL, "Cursor Width", -1);
    g_signal_connect(slider, "value-changed", G_CALLBACK(cursor_width_changed), ui);
    show_cursor_width(ui);
    adw_action_row_add_suffix(width, slider);
    GtkWidget *reset = gtk_button_new_from_icon_name("edit-undo-symbolic");
    gtk_widget_set_valign(reset, GTK_ALIGN_CENTER);
    gtk_widget_add_css_class(reset, "flat");
    gtk_widget_set_tooltip_text(reset, "Use System Cursor Width");
    gtk_accessible_update_property(GTK_ACCESSIBLE(reset), GTK_ACCESSIBLE_PROPERTY_LABEL, "Use System Cursor Width", -1);
    g_signal_connect(reset, "clicked", G_CALLBACK(reset_cursor_width), ui);
    adw_action_row_add_suffix(width, reset);
    adw_preferences_group_add(cursor, GTK_WIDGET(width));
    AdwComboRow *blink = add_cursor_option(cursor, "Blinking", cursor_blink_options, ui->cursor_blink);
    g_signal_connect(blink, "notify::selected", G_CALLBACK(cursor_blink_selected), ui);

    AdwPreferencesGroup *palette_group = ADW_PREFERENCES_GROUP(adw_preferences_group_new());
    adw_preferences_group_set_title(palette_group, "Color Palette");
    adw_preferences_page_add(page, palette_group);
    adw_preferences_group_add(palette_group, make_palette_gallery(ui));

    apply_font(ui);
    present_preferences(ui);
    update_cursor_preview(ui);
}

static void present_reference(GrotzWindow *ui) {
#if ADW_CHECK_VERSION(1, 5, 0)
    adw_dialog_present(ADW_DIALOG(ui->reference), GTK_WIDGET(ui->window));
#else
    gtk_window_present(GTK_WINDOW(ui->reference));
#endif
}

static void clear_reference(GrotzWindow *ui) {
    ui->reference = NULL;
    ui->metadata_details = NULL;
    ui->metadata_status = NULL;
    ui->metadata_link = NULL;
    grotzCloseStoryInformation(ui->handle);
    queue_story_focus(ui);
}

#if ADW_CHECK_VERSION(1, 5, 0)
static void reference_closed(AdwDialog *dialog, GrotzWindow *ui) {
    clear_reference(ui);
}
#else
static gboolean reference_closed(GtkWindow *window, GrotzWindow *ui) {
    clear_reference(ui);
    return FALSE;
}

static gboolean reference_key(GtkEventControllerKey *keys, guint key, guint code,
                              GdkModifierType modifiers, GtkWindow *window) {
    if (key != GDK_KEY_Escape)
        return FALSE;
    gtk_window_close(window);
    return TRUE;
}
#endif

void grotz_close_story_information(GrotzWindow *ui) {
    if (ui->reference == NULL)
        return;
#if ADW_CHECK_VERSION(1, 5, 0)
    adw_dialog_force_close(ADW_DIALOG(ui->reference));
#else
    gtk_window_close(GTK_WINDOW(ui->reference));
#endif
}

static GtkBox *open_reference(GrotzWindow *ui, const char *title) {
    if (ui->reference != NULL) {
        present_reference(ui);
        return NULL;
    }

    GtkWidget *scroll = gtk_scrolled_window_new();
    gtk_scrolled_window_set_policy(GTK_SCROLLED_WINDOW(scroll), GTK_POLICY_NEVER, GTK_POLICY_AUTOMATIC);
    gtk_widget_set_vexpand(scroll, TRUE);
    // GTK selects an entire selectable label when it receives initial focus.
    gtk_widget_set_focusable(scroll, TRUE);
    GtkWidget *content = gtk_box_new(GTK_ORIENTATION_VERTICAL, 10);
    gtk_widget_set_margin_top(content, 16);
    gtk_widget_set_margin_bottom(content, 20);
    gtk_widget_set_margin_start(content, 20);
    gtk_widget_set_margin_end(content, 20);
    gtk_scrolled_window_set_child(GTK_SCROLLED_WINDOW(scroll), content);

#if ADW_CHECK_VERSION(1, 5, 0)
    AdwDialog *dialog = adw_dialog_new();
    ui->reference = GTK_WIDGET(dialog);
    adw_dialog_set_title(dialog, title);
    adw_dialog_set_content_width(dialog, 500);
    adw_dialog_set_content_height(dialog, 470);
    AdwToolbarView *layout = ADW_TOOLBAR_VIEW(adw_toolbar_view_new());
    adw_toolbar_view_add_top_bar(layout, adw_header_bar_new());
    adw_toolbar_view_set_content(layout, scroll);
    adw_dialog_set_child(dialog, GTK_WIDGET(layout));
    adw_dialog_set_focus(dialog, scroll);
    g_signal_connect(dialog, "closed", G_CALLBACK(reference_closed), ui);
#else
    GtkWindow *window = GTK_WINDOW(gtk_window_new());
    ui->reference = GTK_WIDGET(window);
    gtk_window_set_title(window, title);
    gtk_window_set_default_size(window, 500, 470);
    gtk_window_set_transient_for(window, ui->window);
    gtk_window_set_destroy_with_parent(window, TRUE);
    gtk_window_set_modal(window, TRUE);
    gtk_window_set_child(window, scroll);
    gtk_window_set_focus(window, scroll);
    g_signal_connect(window, "close-request", G_CALLBACK(reference_closed), ui);
    GtkEventController *keys = gtk_event_controller_key_new();
    g_signal_connect(keys, "key-pressed", G_CALLBACK(reference_key), window);
    gtk_widget_add_controller(GTK_WIDGET(window), keys);
#endif
    return GTK_BOX(content);
}

static GtkWidget *reference_label(const char *text, const char *style) {
    GtkWidget *label = gtk_label_new(text);
    gtk_label_set_xalign(GTK_LABEL(label), 0);
    gtk_label_set_wrap(GTK_LABEL(label), TRUE);
    if (style != NULL)
        gtk_widget_add_css_class(label, style);
    return label;
}

static void detail_row(GtkBox *content, const char *label, const char *value) {
    GtkBox *row = GTK_BOX(gtk_box_new(GTK_ORIENTATION_VERTICAL, 3));
    gtk_box_append(row, reference_label(label, "heading"));
    GtkWidget *text = reference_label(value, NULL);
    gtk_label_set_selectable(GTK_LABEL(text), TRUE);
    gtk_box_append(row, text);
    gtk_box_append(content, GTK_WIDGET(row));
}

int grotz_story_information(GrotzWindow *ui, const char *path, int version, int release,
                             const char *serial, const char *checksum, const char *graphics,
                             const char *resources, const char *title) {
    GtkBox *content = open_reference(ui, "Story Information");
    if (content == NULL)
        return FALSE;

    char *version_text = g_strdup_printf("Version %d", version);
    char *release_text = g_strdup_printf("%d", release);
    g_autofree char *display_path = story_display_path(path);
    detail_row(content, "Story File", display_path);
    detail_row(content, "Z-machine", version_text);
    detail_row(content, "Release", release_text);
    detail_row(content, "Serial", serial);
    detail_row(content, "Story Checksum", checksum);
    detail_row(content, "Graphics", graphics);
    if (*resources)
        detail_row(content, "Resource Status", resources);
    g_free(release_text);
    g_free(version_text);
    gtk_box_append(content, gtk_separator_new(GTK_ORIENTATION_HORIZONTAL));
    gtk_box_append(content, reference_label("Game Details", "heading"));
    ui->metadata_details = GTK_LABEL(reference_label(title, NULL));
    gtk_label_set_selectable(ui->metadata_details, TRUE);
    gtk_widget_set_visible(GTK_WIDGET(ui->metadata_details), *title != '\0');
    gtk_box_append(content, GTK_WIDGET(ui->metadata_details));

    ui->metadata_status = GTK_LABEL(reference_label("Loading game details from IFDB…", "dim-label"));
    gtk_box_append(content, GTK_WIDGET(ui->metadata_status));
    ui->metadata_link = GTK_LINK_BUTTON(gtk_link_button_new_with_label("", "Open IFDB Listing"));
    gtk_widget_set_visible(GTK_WIDGET(ui->metadata_link), FALSE);
    gtk_widget_set_halign(GTK_WIDGET(ui->metadata_link), GTK_ALIGN_START);
    gtk_box_append(content, GTK_WIDGET(ui->metadata_link));
    present_reference(ui);
    return TRUE;
}

void grotz_story_metadata(GrotzWindow *ui, const char *text, const char *url, const char *status) {
    if (ui->metadata_details == NULL)
        return;
    if (*text) {
        gtk_label_set_text(ui->metadata_details, text);
        gtk_widget_set_visible(GTK_WIDGET(ui->metadata_details), TRUE);
    }
    gtk_label_set_text(ui->metadata_status, status);
    gtk_widget_set_visible(GTK_WIDGET(ui->metadata_status), *status != '\0');
    gtk_link_button_set_uri(ui->metadata_link, url);
    gtk_widget_set_visible(GTK_WIDGET(ui->metadata_link), *url != '\0');
}

static const char info_accel[] = "<Primary><Shift>i";

static void reload_game(GrotzWindow *ui, gboolean graphics) {
    gboolean changed = graphics != graphics_enabled(ui);
    if (grotzReload(ui->handle, ui, graphics) && changed) {
        g_simple_action_set_state(graphics_action(ui), g_variant_new_boolean(graphics));
        save_appearance(ui);
    }
}

static void story_response(GtkWidget *dialog, const char *response, GrotzWindow *ui) {
    ui->story_dialog = NULL;
    if (g_str_equal(response, "close"))
        grotzCloseStory(ui->handle, ui);
    else if (g_str_equal(response, "reset"))
        reload_game(ui, ui->reload_graphics);
    queue_story_focus(ui);
}

static void open_story_response(GtkWidget *dialog, const char *response, GrotzWindow *ui) {
    ui->story_dialog = NULL;
    grotzOpenStoryResponse(ui->handle, ui, g_str_equal(response, "replace"));
    queue_story_focus(ui);
}

static void confirm_story_action(GrotzWindow *ui, const char *title, const char *detail,
                                 const char *response, const char *label, GCallback on_response) {
#if ADW_CHECK_VERSION(1, 6, 0)
    AdwDialog *dialog = adw_alert_dialog_new(title, detail);
    ui->story_dialog = GTK_WIDGET(dialog);
    AdwAlertDialog *alert = ADW_ALERT_DIALOG(dialog);
    adw_alert_dialog_add_responses(alert, "cancel", "_Cancel", response, label, NULL);
    adw_alert_dialog_set_response_appearance(alert, response, ADW_RESPONSE_DESTRUCTIVE);
    adw_alert_dialog_set_default_response(alert, "cancel");
    adw_alert_dialog_set_close_response(alert, "cancel");
    g_signal_connect(dialog, "response", on_response, ui);
    adw_dialog_present(dialog, GTK_WIDGET(ui->window));
#else
    GtkWidget *dialog = adw_message_dialog_new(ui->window, title, detail);
    ui->story_dialog = dialog;
    AdwMessageDialog *message = ADW_MESSAGE_DIALOG(dialog);
    adw_message_dialog_add_responses(message, "cancel", "_Cancel", response, label, NULL);
    adw_message_dialog_set_response_appearance(message, response, ADW_RESPONSE_DESTRUCTIVE);
    adw_message_dialog_set_default_response(message, "cancel");
    adw_message_dialog_set_close_response(message, "cancel");
    g_signal_connect(dialog, "response", on_response, ui);
    gtk_window_present(GTK_WINDOW(dialog));
#endif
}

int grotz_confirm_open_story(GrotzWindow *ui) {
    if (ui->story_dialog != NULL || ui->chooser != NULL)
        return FALSE;
    confirm_story_action(ui, "Open Another Story?", "Unsaved progress in the current story will be lost.",
                         "replace", "_Open Story", G_CALLBACK(open_story_response));
    return TRUE;
}

static void ask_reload(GrotzWindow *ui, gboolean graphics) {
    if (ui->story_dialog != NULL || ui->chooser != NULL)
        return;
    if (!ui->loaded || g_strcmp0(gtk_stack_get_visible_child_name(ui->body), "title") == 0) {
        reload_game(ui, graphics);
        return;
    }
    ui->reload_graphics = graphics;
    const char *title = graphics != graphics_enabled(ui) ? "Restart to Change Graphics?" : "Reset Game?";
    confirm_story_action(ui, title, "The story will start over from the beginning. Unsaved progress will be lost.",
                         "reset", "_Restart", G_CALLBACK(story_response));
}

static void ask_close(GrotzWindow *ui) {
    if (!ui->loaded || ui->story_dialog != NULL || ui->chooser != NULL)
        return;
    if (g_strcmp0(gtk_stack_get_visible_child_name(ui->body), "title") == 0) {
        grotzCloseStory(ui->handle, ui);
        return;
    }
    confirm_story_action(ui, "Close Story?", "Unsaved progress will be lost.",
                         "close", "_Close Story", G_CALLBACK(story_response));
}

static void change_graphics(GSimpleAction *action, GVariant *state, gpointer data) {
    ask_reload(data, g_variant_get_boolean(state));
}

static void change_fullscreen(GSimpleAction *action, GVariant *state, gpointer data) {
    GrotzWindow *ui = data;
    if (g_variant_get_boolean(state))
        gtk_window_fullscreen(ui->window);
    else
        gtk_window_unfullscreen(ui->window);
}

static void fullscreen_changed(GtkWindow *window, GParamSpec *prop, GrotzWindow *ui) {
    gboolean fullscreen = gtk_window_is_fullscreen(window);
    gtk_widget_set_visible(ui->header, !fullscreen);
    GAction *action = g_action_map_lookup_action(G_ACTION_MAP(ui->application), "fullscreen");
    g_simple_action_set_state(G_SIMPLE_ACTION(action), g_variant_new_boolean(fullscreen));
    if (!fullscreen && !ui->loaded && !story_input_blocked(ui))
        gtk_widget_grab_focus(ui->open);
    else
        queue_story_focus(ui);
}

static void show_about(GrotzWindow *ui) {
    g_autofree char *debug = g_strdup_printf(
        "Grotz %s\nGTK %u.%u.%u\nLibadwaita %u.%u.%u\nDisplay backend %s\n",
        ui->version, gtk_get_major_version(), gtk_get_minor_version(), gtk_get_micro_version(),
        adw_get_major_version(), adw_get_minor_version(), adw_get_micro_version(),
        G_OBJECT_TYPE_NAME(gtk_widget_get_display(GTK_WIDGET(ui->window))));
    const char *description = "Play classic Infocom adventures and other Z-machine interactive fiction.";
    const char *references[] = {
        "Z-machine Standards Document https://inform-fiction.org/zmachine/standards/",
        "Frotz https://github.com/DavidGriffith/frotz",
        "Interactive Fiction Database https://ifdb.org/",
        NULL,
    };
#if ADW_CHECK_VERSION(1, 5, 0)
    AdwDialog *dialog = adw_about_dialog_new_from_appdata("/org/grotz/Grotz/org.grotz.Grotz.metainfo.xml", ui->version);
    AdwAboutDialog *about = ADW_ABOUT_DIALOG(dialog);
    adw_about_dialog_set_version(about, ui->version);
    adw_about_dialog_set_comments(about, description);
    adw_about_dialog_set_debug_info(about, debug);
    adw_about_dialog_set_debug_info_filename(about, "grotz-debug.txt");
    adw_about_dialog_add_acknowledgement_section(about, "References and Story Resources", references);
    adw_dialog_present(dialog, GTK_WIDGET(ui->window));
#else
    AdwAboutWindow *about = ADW_ABOUT_WINDOW(adw_about_window_new());
    adw_about_window_set_application_name(about, "Grotz");
    adw_about_window_set_application_icon(about, "org.grotz.Grotz");
    adw_about_window_set_developer_name(about, "The Grotz Project");
    adw_about_window_set_version(about, ui->version);
    adw_about_window_set_comments(about, description);
    adw_about_window_set_debug_info(about, debug);
    adw_about_window_set_debug_info_filename(about, "grotz-debug.txt");
    adw_about_window_add_acknowledgement_section(about, "References and Story Resources", references);
    GtkWindow *window = GTK_WINDOW(about);
    gtk_window_set_transient_for(window, ui->window);
    gtk_window_set_destroy_with_parent(window, TRUE);
    gtk_window_set_modal(window, TRUE);
    gtk_window_present(window);
#endif
}

static void activate_action(GSimpleAction *action, GVariant *parameter, gpointer data) {
    GrotzWindow *ui = data;
    const char *name = g_action_get_name(G_ACTION(action));
    if (g_str_equal(name, "open")) {
        if (ui->story_dialog == NULL)
            grotz_choose(ui, GROTZ_OPEN, 0, NULL);
    } else if (g_str_equal(name, "close-story")) {
        ask_close(ui);
    } else if (g_str_equal(name, "reset-game")) {
        ask_reload(ui, graphics_enabled(ui));
    } else if (g_str_equal(name, "story-info")) {
        grotzShowStoryInfo(ui->handle, ui);
    } else if (g_str_equal(name, "preferences")) {
        open_preferences(ui);
    } else if (g_str_equal(name, "about")) {
        show_about(ui);
    } else if (g_str_equal(name, "main-menu")) {
        if (gtk_widget_get_mapped(ui->header))
            gtk_menu_button_popup(ui->menu_button);
    } else if (g_str_equal(name, "find")) {
        gtk_search_bar_set_search_mode(ui->search, TRUE);
    } else if (g_str_equal(name, "latest")) {
        gtk_search_bar_set_search_mode(ui->search, FALSE);
        g_clear_handle_id(&ui->page_check, g_source_remove);
        if (ui->paging)
            finish_page(ui);
        else {
            scroll_latest(ui);
            queue_story_focus(ui);
        }
    } else {
        if (g_str_equal(name, "larger"))
            ui->font_zoom = MIN(34, ui->font_zoom + 1);
        else if (g_str_equal(name, "smaller"))
            ui->font_zoom = MAX(-40, ui->font_zoom - 1);
        else
            ui->font_zoom = 0;
        apply_font(ui);
    }
}

static gboolean poll(gpointer data) {
    GrotzWindow *ui = data;
    grotzPoll(ui->handle, ui);
    return G_SOURCE_CONTINUE;
}

static gboolean closing(GtkWindow *window, GrotzWindow *ui) {
    ui->closing = TRUE;
    cancel_scroll_latest(ui);
    if (ui->appearance_save != 0)
        save_appearance(ui);
    g_clear_handle_id(&ui->focus_idle, g_source_remove);
    g_clear_handle_id(&ui->page_check, g_source_remove);
    g_clear_handle_id(&ui->poll, g_source_remove);
#if GTK_CHECK_VERSION(4, 10, 0)
    if (ui->chooser != NULL) {
        GCancellable *chooser = g_object_ref(ui->chooser);
        g_cancellable_cancel(chooser);
        g_object_unref(chooser);
    }
#else
    if (ui->chooser != NULL) {
        gtk_native_dialog_destroy(GTK_NATIVE_DIALOG(ui->chooser));
        g_clear_object(&ui->chooser);
    }
#endif
    return FALSE;
}

static const GActionEntry actions[] = {
    { .name = "open", .activate = activate_action },
    { .name = "close-story", .activate = activate_action },
    { .name = "reset-game", .activate = activate_action },
    { .name = "graphics", .state = "true", .change_state = change_graphics },
    { .name = "fullscreen", .state = "false", .change_state = change_fullscreen },
    { .name = "story-info", .activate = activate_action },
    { .name = "preferences", .activate = activate_action },
    { .name = "about", .activate = activate_action },
    { .name = "main-menu", .activate = activate_action },
    { .name = "find", .activate = activate_action },
    { .name = "latest", .activate = activate_action },
    { .name = "larger", .activate = activate_action },
    { .name = "smaller", .activate = activate_action },
    { .name = "reset-font", .activate = activate_action },
};

static GtkWidget *make_header(GrotzWindow *ui) {
    GtkWidget *header = adw_header_bar_new();
    ui->title = ADW_WINDOW_TITLE(adw_window_title_new("Grotz", NULL));
    adw_header_bar_set_title_widget(ADW_HEADER_BAR(header), GTK_WIDGET(ui->title));

    ui->open = gtk_button_new_with_mnemonic("_Open Story");
    gtk_widget_set_tooltip_text(ui->open, "Open a Story (Ctrl+O)");
    gtk_actionable_set_action_name(GTK_ACTIONABLE(ui->open), "app.open");
    adw_header_bar_pack_start(ADW_HEADER_BAR(header), ui->open);

    ui->recent_button = gtk_menu_button_new();
    gtk_menu_button_set_label(GTK_MENU_BUTTON(ui->recent_button), "Recent Stories");
    gtk_widget_set_tooltip_text(ui->recent_button, "Reopen a Recent Story");
    GtkWidget *popover = gtk_popover_new();
    GtkWidget *scroll = gtk_scrolled_window_new();
    gtk_scrolled_window_set_policy(GTK_SCROLLED_WINDOW(scroll), GTK_POLICY_NEVER, GTK_POLICY_AUTOMATIC);
    /* With horizontal scrolling disabled, GTK measures the child for its minimum width. */
    gtk_widget_set_size_request(scroll, 320, -1);
    gtk_scrolled_window_set_max_content_height(GTK_SCROLLED_WINDOW(scroll), 420);
    gtk_scrolled_window_set_propagate_natural_height(GTK_SCROLLED_WINDOW(scroll), TRUE);
    ui->recent_list = GTK_LIST_BOX(gtk_list_box_new());
    gtk_list_box_set_selection_mode(ui->recent_list, GTK_SELECTION_NONE);
    g_signal_connect(ui->recent_list, "row-activated", G_CALLBACK(open_recent), ui);
    gtk_scrolled_window_set_child(GTK_SCROLLED_WINDOW(scroll), GTK_WIDGET(ui->recent_list));
    gtk_popover_set_child(GTK_POPOVER(popover), scroll);
    gtk_menu_button_set_popover(GTK_MENU_BUTTON(ui->recent_button), popover);
    g_signal_connect(popover, "unmap", G_CALLBACK(story_menu_unmapped), ui);
    gtk_widget_set_sensitive(ui->recent_button, FALSE);
    adw_header_bar_pack_start(ADW_HEADER_BAR(header), ui->recent_button);

    GMenu *menu = g_menu_new();
    GMenu *game = g_menu_new();
    g_menu_append(game, "Show Graphics", "app.graphics");
    g_menu_append(game, "Reset Game…", "app.reset-game");
    g_menu_append(game, "Close Story…", "app.close-story");
    g_menu_append_section(menu, NULL, G_MENU_MODEL(game));
    g_object_unref(game);
    g_menu_append(menu, "Find in Transcript", "app.find");
    g_menu_append(menu, "Go to Latest Turn", "app.latest");
    g_menu_append(menu, "Fullscreen", "app.fullscreen");
    GMenu *zoom = g_menu_new();
    g_menu_append(zoom, "Larger Text", "app.larger");
    g_menu_append(zoom, "Smaller Text", "app.smaller");
    g_menu_append(zoom, "Reset Text Size", "app.reset-font");
    g_menu_append_section(menu, NULL, G_MENU_MODEL(zoom));
    GMenu *reference = g_menu_new();
    g_menu_append(reference, "Story Information", "app.story-info");
    g_menu_append_section(menu, NULL, G_MENU_MODEL(reference));
    g_object_unref(reference);
    GMenu *application = g_menu_new();
    g_menu_append(application, "Preferences", "app.preferences");
    g_menu_append(application, "About Grotz", "app.about");
    g_menu_append_section(menu, NULL, G_MENU_MODEL(application));
    g_object_unref(application);

    GtkWidget *button = gtk_menu_button_new();
    ui->menu_button = GTK_MENU_BUTTON(button);
    gtk_menu_button_set_icon_name(ui->menu_button, "open-menu-symbolic");
    gtk_widget_set_tooltip_text(button, "Main Menu");
    gtk_accessible_update_property(GTK_ACCESSIBLE(button), GTK_ACCESSIBLE_PROPERTY_LABEL, "Main Menu", -1);
    gtk_menu_button_set_menu_model(ui->menu_button, G_MENU_MODEL(menu));
    g_signal_connect(gtk_menu_button_get_popover(ui->menu_button), "unmap", G_CALLBACK(story_menu_unmapped), ui);
    adw_header_bar_pack_end(ADW_HEADER_BAR(header), button);
    g_object_unref(zoom);
    g_object_unref(menu);
    return header;
}

static GtkWidget *make_search(GrotzWindow *ui) {
    ui->search = GTK_SEARCH_BAR(gtk_search_bar_new());
    ui->query = GTK_SEARCH_ENTRY(gtk_search_entry_new());
    g_object_set(ui->query, "placeholder-text", "Find in transcript", NULL);
    gtk_search_bar_set_child(ui->search, GTK_WIDGET(ui->query));
    gtk_search_bar_connect_entry(ui->search, GTK_EDITABLE(ui->query));
    gtk_search_bar_set_show_close_button(ui->search, TRUE);
    g_signal_connect(ui->query, "search-changed", G_CALLBACK(search_changed), ui);
    g_signal_connect(ui->query, "activate", G_CALLBACK(search_next), ui);
    g_signal_connect(ui->search, "notify::search-mode-enabled", G_CALLBACK(search_toggled), ui);
    return GTK_WIDGET(ui->search);
}

static GtkWidget *make_story(GrotzWindow *ui) {
    ui->story = GTK_TEXT_VIEW(gtk_text_view_new());
    ui->transcript = gtk_text_view_get_buffer(ui->story);
    ui->reading_font = gtk_text_buffer_create_tag(ui->transcript, "reading-font", NULL);
    GtkTextIter end;
    gtk_text_buffer_get_end_iter(ui->transcript, &end);
    ui->turn_start = gtk_text_buffer_create_mark(ui->transcript, NULL, &end, TRUE);
    ui->page_top = gtk_text_buffer_create_mark(ui->transcript, NULL, &end, TRUE);
    gtk_text_view_set_editable(ui->story, FALSE);
    gtk_text_view_set_cursor_visible(ui->story, FALSE);
    gtk_text_view_set_wrap_mode(ui->story, GTK_WRAP_WORD_CHAR);
    gtk_text_view_set_left_margin(ui->story, 20);
    gtk_text_view_set_right_margin(ui->story, 20);
    gtk_text_view_set_top_margin(ui->story, 16);
    gtk_text_view_set_bottom_margin(ui->story, 8);
    gtk_text_view_set_pixels_inside_wrap(ui->story, 4);
    gtk_widget_add_css_class(GTK_WIDGET(ui->story), "grotz-story");

    GtkWidget *clamp = adw_clamp_scrollable_new();
    adw_clamp_scrollable_set_maximum_size(ADW_CLAMP_SCROLLABLE(clamp), 720);
    adw_clamp_scrollable_set_child(ADW_CLAMP_SCROLLABLE(clamp), GTK_WIDGET(ui->story));
    GtkWidget *scroll = gtk_scrolled_window_new();
    gtk_widget_add_css_class(scroll, "grotz-reading-pane");
    // Let the reading pane shrink even when the inline command is currently wide.
    gtk_scrolled_window_set_policy(GTK_SCROLLED_WINDOW(scroll), GTK_POLICY_EXTERNAL, GTK_POLICY_AUTOMATIC);
    gtk_scrolled_window_set_child(GTK_SCROLLED_WINDOW(scroll), clamp);
    ui->vertical = gtk_scrolled_window_get_vadjustment(GTK_SCROLLED_WINDOW(scroll));
    gtk_widget_set_vexpand(scroll, TRUE);
    return scroll;
}

static void make_command(GrotzWindow *ui) {
    ui->command = g_object_ref_sink(GTK_ENTRY(gtk_entry_new()));
    gtk_entry_set_has_frame(ui->command, FALSE);
    gtk_widget_add_css_class(GTK_WIDGET(ui->command), "grotz-command");
    gtk_accessible_update_property(GTK_ACCESSIBLE(ui->command), GTK_ACCESSIBLE_PROPERTY_LABEL, "Story Command", -1);
    gtk_editable_set_width_chars(GTK_EDITABLE(ui->command), 0);
    gtk_editable_set_max_width_chars(GTK_EDITABLE(ui->command), -1);
    gtk_entry_set_max_length(ui->command, 255);
    gtk_widget_set_sensitive(GTK_WIDGET(ui->command), FALSE);
    g_signal_connect(ui->command, "activate", G_CALLBACK(submit), ui);
    g_signal_connect(ui->command, "changed", G_CALLBACK(align_command), ui);
    g_signal_connect(gtk_scrollable_get_hadjustment(GTK_SCROLLABLE(ui->story)),
                     "notify::page-size", G_CALLBACK(command_viewport_changed), ui);
    GtkEventController *keys = gtk_event_controller_key_new();
    g_signal_connect(keys, "key-pressed", G_CALLBACK(history_key), ui);
    gtk_widget_add_controller(GTK_WIDGET(ui->command), keys);

    ui->more = g_object_ref_sink(gtk_button_new_with_label("More · Continue Reading"));
    g_signal_connect(ui->more, "clicked", G_CALLBACK(continue_page), ui);
    ui->key_hint = g_object_ref_sink(gtk_label_new("Press a Key to Continue"));
    gtk_widget_add_css_class(ui->key_hint, "dim-label");
}

static GtkWidget *make_title_screen(GrotzWindow *ui) {
    GtkWidget *clamp = adw_clamp_new();
    adw_clamp_set_maximum_size(ADW_CLAMP(clamp), 520);
    GtkWidget *cover = gtk_box_new(GTK_ORIENTATION_VERTICAL, 16);
    gtk_widget_set_margin_start(cover, 16);
    gtk_widget_set_margin_end(cover, 16);
    gtk_widget_set_margin_top(cover, 16);
    gtk_widget_set_margin_bottom(cover, 24);
    ui->title_image = GTK_PICTURE(gtk_picture_new());
    gtk_picture_set_can_shrink(ui->title_image, TRUE);
    gtk_picture_set_alternative_text(ui->title_image, "Story title artwork");
    gtk_widget_set_vexpand(GTK_WIDGET(ui->title_image), TRUE);
    gtk_box_append(GTK_BOX(cover), GTK_WIDGET(ui->title_image));
    ui->start = gtk_button_new_with_label("Start Playing");
    gtk_widget_set_halign(ui->start, GTK_ALIGN_CENTER);
    gtk_widget_add_css_class(ui->start, "suggested-action");
    g_signal_connect(ui->start, "clicked", G_CALLBACK(start_playing), ui);
    gtk_box_append(GTK_BOX(cover), ui->start);
    adw_clamp_set_child(ADW_CLAMP(clamp), cover);
    return clamp;
}

static void activated(AdwApplication *application, GrotzWindow *ui) {
    if (ui->window != NULL) {
        gtk_window_present(ui->window);
        return;
    }
    ui->window = GTK_WINDOW(adw_application_window_new(GTK_APPLICATION(application)));
    gtk_window_set_title(ui->window, "Grotz");
    gtk_window_set_icon_name(ui->window, "org.grotz.Grotz");
    gtk_window_set_default_size(ui->window, 850, 680);
    g_signal_connect(ui->window, "close-request", G_CALLBACK(closing), ui);
    g_signal_connect(ui->window, "notify::is-active", G_CALLBACK(story_window_changed), ui);
#if ADW_CHECK_VERSION(1, 5, 0)
    g_signal_connect(ui->window, "notify::visible-dialog", G_CALLBACK(story_window_changed), ui);
#endif

    GtkWidget *layout = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
    ui->header = make_header(ui);
    gtk_box_append(GTK_BOX(layout), ui->header);
    g_signal_connect(ui->window, "notify::fullscreened", G_CALLBACK(fullscreen_changed), ui);

    ui->status = GTK_LABEL(gtk_label_new(NULL));
    gtk_label_set_xalign(ui->status, 0.5);
    gtk_label_set_justify(ui->status, GTK_JUSTIFY_CENTER);
    gtk_label_set_ellipsize(ui->status, PANGO_ELLIPSIZE_END);
    gtk_widget_add_css_class(GTK_WIDGET(ui->status), "dim-label");
    gtk_widget_set_halign(GTK_WIDGET(ui->status), GTK_ALIGN_CENTER);
    gtk_widget_set_margin_top(GTK_WIDGET(ui->status), 10);
    gtk_widget_set_margin_start(GTK_WIDGET(ui->status), 12);
    gtk_widget_set_margin_end(GTK_WIDGET(ui->status), 12);
    gtk_widget_set_visible(GTK_WIDGET(ui->status), FALSE);
    GtkWidget *status_bar = gtk_center_box_new();
    gtk_widget_set_hexpand(status_bar, TRUE);
    gtk_center_box_set_center_widget(GTK_CENTER_BOX(status_bar), GTK_WIDGET(ui->status));
    gtk_box_append(GTK_BOX(layout), status_bar);

    ui->body = GTK_STACK(gtk_stack_new());
    gtk_stack_set_hhomogeneous(ui->body, FALSE);
    gtk_stack_set_vhomogeneous(ui->body, FALSE);
    gtk_widget_set_vexpand(GTK_WIDGET(ui->body), TRUE);
    gtk_box_append(GTK_BOX(layout), GTK_WIDGET(ui->body));
    GtkBox *game = GTK_BOX(gtk_box_new(GTK_ORIENTATION_VERTICAL, 0));
    gtk_widget_add_css_class(GTK_WIDGET(game), "grotz-game");
    GtkEventController *pointer = gtk_event_controller_legacy_new();
    gtk_event_controller_set_propagation_phase(pointer, GTK_PHASE_CAPTURE);
    g_signal_connect(pointer, "event", G_CALLBACK(story_pointer_event), ui);
    gtk_widget_add_controller(GTK_WIDGET(game), pointer);
    gtk_box_append(game, make_search(ui));

    ui->upper = GTK_LABEL(gtk_label_new(NULL));
    gtk_label_set_xalign(ui->upper, 0.5);
    gtk_label_set_justify(ui->upper, GTK_JUSTIFY_CENTER);
    gtk_widget_set_hexpand(GTK_WIDGET(ui->upper), TRUE);
    gtk_widget_add_css_class(GTK_WIDGET(ui->upper), "grotz-upper");
    gtk_widget_set_visible(GTK_WIDGET(ui->upper), FALSE);
    gtk_box_append(game, GTK_WIDGET(ui->upper));

    ui->canvas = GTK_DRAWING_AREA(gtk_drawing_area_new());
    ui->screen_overlay = GTK_OVERLAY(gtk_overlay_new());
    gtk_overlay_set_child(ui->screen_overlay, GTK_WIDGET(ui->canvas));
    g_signal_connect(ui->screen_overlay, "get-child-position", G_CALLBACK(place_canvas_input), ui);
    gtk_widget_add_css_class(GTK_WIDGET(ui->canvas), "grotz-canvas");
    gtk_drawing_area_set_content_height(ui->canvas, 230);
    gtk_drawing_area_set_draw_func(ui->canvas, draw_canvas, ui, NULL);
    gtk_widget_set_visible(GTK_WIDGET(ui->screen_overlay), FALSE);
    gtk_box_append(game, GTK_WIDGET(ui->screen_overlay));

    ui->reading = make_story(ui);
    gtk_box_append(game, ui->reading);
    make_command(ui);
    ui->page_more = gtk_button_new_with_label("More");
    gtk_widget_set_halign(ui->page_more, GTK_ALIGN_END);
    gtk_widget_set_margin_end(ui->page_more, 20);
    gtk_widget_set_margin_bottom(ui->page_more, 10);
    gtk_widget_set_tooltip_text(ui->page_more, "Next Page (Enter or Space)");
    gtk_widget_set_visible(ui->page_more, FALSE);
    g_signal_connect(ui->page_more, "clicked", G_CALLBACK(advance_output_page), ui);
    gtk_box_append(game, ui->page_more);
    gtk_stack_add_named(ui->body, GTK_WIDGET(game), "game");
    gtk_stack_add_named(ui->body, make_title_screen(ui), "title");
    AdwStatusPage *empty = ADW_STATUS_PAGE(adw_status_page_new());
    adw_status_page_set_title(empty, "No Story Open");
    adw_status_page_set_icon_name(empty, "document-open-symbolic");
    adw_status_page_set_description(empty, "Open a story or drop a story file here.");
    gtk_stack_add_named(ui->body, GTK_WIDGET(empty), "empty");
    gtk_stack_set_visible_child_name(ui->body, "empty");

    ui->toasts = ADW_TOAST_OVERLAY(adw_toast_overlay_new());
    adw_toast_overlay_set_child(ui->toasts, layout);
    adw_application_window_set_content(ADW_APPLICATION_WINDOW(ui->window), GTK_WIDGET(ui->toasts));
    ui->style = gtk_css_provider_new();
    gtk_style_context_add_provider_for_display(gtk_widget_get_display(GTK_WIDGET(ui->window)),
            GTK_STYLE_PROVIDER(ui->style), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
    load_appearance(ui);
    apply_font(ui);
    apply_cursor(ui);
    AdwStyleManager *manager = adw_style_manager_get_default();
    g_signal_connect(manager, "notify::dark", G_CALLBACK(apply_palette), ui);
    g_signal_connect(manager, "notify::high-contrast", G_CALLBACK(apply_palette), ui);
    GtkEventController *keys = gtk_event_controller_key_new();
    gtk_event_controller_set_propagation_phase(keys, GTK_PHASE_CAPTURE);
    g_signal_connect(keys, "key-pressed", G_CALLBACK(game_key), ui);
    gtk_widget_add_controller(GTK_WIDGET(ui->window), keys);
    GtkDropTarget *drop = gtk_drop_target_new(G_TYPE_FILE, GDK_ACTION_COPY);
#if GTK_CHECK_VERSION(4, 6, 0)
    GType formats[] = { GDK_TYPE_FILE_LIST, G_TYPE_FILE };
    gtk_drop_target_set_gtypes(drop, formats, G_N_ELEMENTS(formats));
#endif
    gtk_event_controller_set_propagation_phase(GTK_EVENT_CONTROLLER(drop), GTK_PHASE_CAPTURE);
    g_signal_connect(drop, "drop", G_CALLBACK(story_dropped), ui);
    gtk_widget_add_controller(GTK_WIDGET(ui->window), GTK_EVENT_CONTROLLER(drop));
    gtk_window_present(ui->window);
    gtk_widget_grab_focus(ui->open);
    grotzActivated(ui->handle, ui);
    ui->poll = g_timeout_add(16, poll, ui);
}

int grotz_run(uintptr_t handle, const char *version, const unsigned char *resources, size_t resources_size) {
    if (!gtk_init_check() || gdk_display_get_default() == NULL)
        return 1;

    g_autoptr(GBytes) bytes = g_bytes_new(resources, resources_size);
    g_autoptr(GError) error = NULL;
    g_autoptr(GResource) app_resources = g_resource_new_from_data(bytes, &error);
    if (app_resources == NULL) {
        g_printerr("Could not load Grotz desktop resources. %s\n", error->message);
        return 2;
    }
    g_resources_register(app_resources);
    gtk_icon_theme_add_resource_path(gtk_icon_theme_get_for_display(gdk_display_get_default()), "/org/grotz/Grotz/icons");

    GrotzWindow ui = { .handle = handle,
                      .version = version,
                      .history = g_ptr_array_new_with_free_func(g_free),
                      .panels = g_ptr_array_new_with_free_func(free_panel) };
    ui.application = adw_application_new("org.grotz.Grotz", G_APPLICATION_NON_UNIQUE);
    g_action_map_add_action_entries(G_ACTION_MAP(ui.application), actions, G_N_ELEMENTS(actions), &ui);
    allow_story_actions(&ui, FALSE);
    GtkApplication *app = GTK_APPLICATION(ui.application);
    gtk_application_set_accels_for_action(app, "app.story-info", (const char *[]){ info_accel, NULL });
    gtk_application_set_accels_for_action(app, "app.open", (const char *[]){ "<Primary>o", NULL });
    gtk_application_set_accels_for_action(app, "app.preferences", (const char *[]){ "<Primary>comma", NULL });
    gtk_application_set_accels_for_action(app, "app.main-menu", (const char *[]){ "F10", NULL });
    gtk_application_set_accels_for_action(app, "app.fullscreen", (const char *[]){ "F11", NULL });
    gtk_application_set_accels_for_action(app, "app.close-story", (const char *[]){ "<Primary>w", NULL });
    gtk_application_set_accels_for_action(app, "app.find", (const char *[]){ "<Primary>f", NULL });
    gtk_application_set_accels_for_action(app, "app.latest", (const char *[]){ "<Primary>End", NULL });
    gtk_application_set_accels_for_action(app, "app.larger", (const char *[]){ "<Primary>plus", "<Primary>equal", NULL });
    gtk_application_set_accels_for_action(app, "app.smaller", (const char *[]){ "<Primary>minus", NULL });
    gtk_application_set_accels_for_action(app, "app.reset-font", (const char *[]){ "<Primary>0", NULL });
    g_signal_connect(ui.application, "activate", G_CALLBACK(activated), &ui);

    const int code = g_application_run(G_APPLICATION(ui.application), 0, NULL);
    ui.closing = TRUE;
    g_clear_handle_id(&ui.scroll_idle, g_source_remove);
    g_clear_handle_id(&ui.appearance_save, g_source_remove);
    g_clear_handle_id(&ui.focus_idle, g_source_remove);
    g_clear_handle_id(&ui.page_check, g_source_remove);
    g_clear_handle_id(&ui.poll, g_source_remove);
    if (ui.style != NULL) {
        g_signal_handlers_disconnect_by_data(adw_style_manager_get_default(), &ui);
        gtk_style_context_remove_provider_for_display(gdk_display_get_default(), GTK_STYLE_PROVIDER(ui.style));
        g_object_unref(ui.style);
        pango_font_description_free(ui.font);
    }
    g_object_unref(ui.application);
    g_ptr_array_unref(ui.history);
    g_ptr_array_unref(ui.panels);
    g_clear_object(&ui.resource_notice);
    g_clear_pointer(&ui.art, cairo_surface_destroy);
    g_clear_pointer(&ui.glyphs, cairo_surface_destroy);
    g_clear_object(&ui.input_anchor);
    g_clear_object(&ui.command);
    g_clear_object(&ui.more);
    g_clear_object(&ui.key_hint);
    g_free(ui.draft);
    g_resources_unregister(app_resources);
    return code;
}
