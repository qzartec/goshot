import json
import math
import os
import sys
import time

import gi

gi.require_version("Gtk", "3.0")
gi.require_version("Gdk", "3.0")
gi.require_version("GdkPixbuf", "2.0")
from gi.repository import Gdk, GdkPixbuf, Gtk, GLib


def main(paths: list[str]) -> None:
    if not paths:
        raise ValueError("No window snapshots available")
    settings = Gtk.Settings.get_default()
    if os.environ.get("GOSHOT_REDUCED_MOTION") == "1":
        settings.set_property("gtk-enable-animations", False)

    window = Gtk.Window(title="Choose a window")
    window.set_default_size(960, 660)
    monitor = window.get_display().get_primary_monitor()
    if monitor is None:
        monitor = window.get_display().get_monitor(0)
    if monitor is not None:
        area = monitor.get_workarea()
        window.set_default_size(min(960, area.width), min(660, area.height))

    provider = Gtk.CssProvider()
    provider.load_from_data(b"""
        window { background: #171b23; color: #f4f6fa; }
        .heading { font-size: 23px; font-weight: bold; }
        .hint { color: #a8b3c4; }
        flowboxchild { padding: 0; border-radius: 14px; }
        .card { background: #252c38; border: 2px solid #3b4657;
                border-radius: 14px; padding: 12px;
                transition: 160ms ease-out; }
        .card label { color: #f4f6fa; }
        .card:hover { background: #303a49; border-color: #91a2ba; }
        flowboxchild:selected .card, flowboxchild:focus .card {
            border-color: #ff9f43; background: #39322d; }
        button { border-radius: 9px; padding: 8px 18px; }
    """)
    Gtk.StyleContext.add_provider_for_screen(
        window.get_screen(), provider, Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION
    )
    root = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=16)
    root.set_border_width(24)
    window.add(root)
    heading = Gtk.Label(label="Choose your window", xalign=0)
    heading.get_style_context().add_class("heading")
    root.pack_start(heading, False, False, 0)
    hint = Gtk.Label(label="Click to capture · Arrow keys to browse · Esc to cancel", xalign=0)
    hint.get_style_context().add_class("hint")
    root.pack_start(hint, False, False, 0)
    scroll = Gtk.ScrolledWindow()
    scroll.set_policy(Gtk.PolicyType.NEVER, Gtk.PolicyType.AUTOMATIC)
    root.pack_start(scroll, True, True, 0)
    gallery = Gtk.FlowBox()
    gallery.set_selection_mode(Gtk.SelectionMode.SINGLE)
    gallery.set_activate_on_single_click(True)
    gallery.set_min_children_per_line(1)
    gallery.set_max_children_per_line(3)
    gallery.set_row_spacing(14)
    gallery.set_column_spacing(14)
    gallery.set_homogeneous(True)
    scroll.add(gallery)

    labels = json.loads(os.environ.get("GOSHOT_WINDOW_LABELS", "[]"))
    valid_indices = []
    for index, path in enumerate(paths):
        try:
            thumb = GdkPixbuf.Pixbuf.new_from_file_at_scale(path, 250, 170, True)
        except Exception:
            continue
        valid_indices.append(index)
        card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=12)
        card.get_style_context().add_class("card")
        preview = Gtk.Image.new_from_pixbuf(thumb)
        preview.set_size_request(250, 170)
        card.pack_start(preview, False, False, 0)
        card.pack_start(Gtk.Label(label=labels[index] if index < len(labels) else f"Window {index + 1}"), False, False, 0)
        gallery.add(card)

    def choose(child: Gtk.FlowBoxChild) -> None:
        print(valid_indices[child.get_index()], flush=True)
        Gtk.main_quit()

    gallery.connect("child-activated", lambda box, child: choose(child))

    def key(widget: Gtk.Widget, event: Gdk.EventKey) -> bool:
        if event.keyval == Gdk.KEY_Escape:
            Gtk.main_quit()
            return True
        if event.keyval in (Gdk.KEY_Return, Gdk.KEY_space):
            children = gallery.get_selected_children()
            if children:
                choose(children[0])
            return True
        return False

    last_input = time.monotonic()
    default_hint = hint.get_text()

    def activity(widget, event):
        nonlocal last_input
        last_input = time.monotonic()
        if getattr(hint, "get_text", lambda: None)() != default_hint:
            hint.set_text(default_hint)
        return False

    def idle_tick():
        remaining = 600 - (time.monotonic() - last_input)
        if remaining <= 0:
            Gtk.main_quit()
            return False
        if remaining <= 30:
            hint.set_text(f"Capture closes in {math.ceil(remaining)}s · Move or press any key to keep it")
        return True

    window.add_events(Gdk.EventMask.POINTER_MOTION_MASK | Gdk.EventMask.BUTTON_PRESS_MASK |
                      Gdk.EventMask.SCROLL_MASK | Gdk.EventMask.KEY_PRESS_MASK)
    for signal in ("motion-notify-event", "button-press-event", "scroll-event", "key-press-event"):
        window.connect(signal, activity)
    GLib.timeout_add_seconds(1, idle_tick)
    window.connect("key-press-event", key)
    window.connect("destroy", Gtk.main_quit)
    if not valid_indices:
        raise ValueError("No window snapshots available")
    window.show_all()
    first = gallery.get_child_at_index(0)
    gallery.select_child(first)
    first.grab_focus()
    Gtk.main()


if __name__ == "__main__":
    main(sys.argv[1:])
