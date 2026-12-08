import gi
import os
import sys
import threading
import signal
import time
import math
import cairo

os.environ["GDK_BACKEND"] = "x11,wayland"

gi.require_version('Gst', '1.0')
gi.require_version('Gtk', '3.0')
from gi.repository import Gst, Gtk, Gdk, GLib

Gst.init(None)
path, node, audio = sys.argv[1:4]
fractions = list(map(float, sys.argv[4:8])) if len(sys.argv) >= 8 else [0, 0, 1, 1]
pipeline = Gst.Pipeline.new('goshot')

def element(factory, name=None, **properties):
    item = Gst.ElementFactory.make(factory, name)
    if item is None:
        raise RuntimeError('Missing GStreamer plugin: ' + factory)
    for key, value in properties.items():
        item.set_property(key.replace('_', '-'), value)
    pipeline.add(item)
    return item

def chain(*items):
    for left, right in zip(items, items[1:]):
        if not left.link(right):
            raise RuntimeError('Failed to link recording pipeline')

def first_factory(names):
    for name in names:
        if Gst.ElementFactory.find(name) is not None:
            return name
    return None

try:
    source = element('pipewiresrc', fd=3, path=node, do_timestamp=True)
    crop = element('videocrop')
    region_crop = VideoRegionCrop(source, crop, fractions, even=True)
    convert = element('videoconvert')
    raw = element('capsfilter', caps=Gst.Caps.from_string('video/x-raw,format=I420'))
    video_factory = first_factory(['x264enc', 'openh264enc', 'vah264enc'])
    if video_factory is None:
        raise RuntimeError('Missing H.264 encoder: install x264enc, openh264enc or vah264enc')
    encoder = element(video_factory)
    if video_factory == 'x264enc':
        encoder.set_property('tune', 'zerolatency')
        encoder.set_property('speed-preset', 'veryfast')
        encoder.set_property('key-int-max', 60)
    profile = element('capsfilter', caps=Gst.Caps.from_string('video/x-h264,profile=baseline'))
    parser = element('h264parse')
    queue = element('queue', max_size_time=300000000, max_size_buffers=0, max_size_bytes=0)
    mux = element('mp4mux', faststart=False)
    sink = element('fdsink', fd=4)
    chain(source, crop, convert, raw, encoder, profile, parser, queue, mux, sink)
    audio_factory = first_factory(['fdkaacenc', 'avenc_aac', 'voaacenc'])
    if audio and audio_factory and Gst.ElementFactory.find('pulsesrc'):
        sound = element('pulsesrc', device=audio, do_timestamp=True)
        ac = element('audioconvert')
        resample = element('audioresample')
        aac = element(audio_factory, bitrate=128000)
        audio_profile = element('capsfilter', caps=Gst.Caps.from_string('audio/mpeg,mpegversion=4,profile=lc'))
        aq = element('queue', max_size_time=300000000, max_size_buffers=0, max_size_bytes=0)
        chain(sound, ac, resample, aac, audio_profile, aq, mux)
    elif audio:
        print('goshot: warning: audio plugins are unavailable; recording without audio', file=sys.stderr)

except Exception as error:
    print(str(error), file=sys.stderr)
    sys.exit(1)

settings = Gtk.Settings.get_default()
if os.environ.get('GOSHOT_REDUCED_MOTION') == '1':
    settings.set_property('gtk-enable-animations', False)

is_monitor = len(sys.argv) >= 11 and sys.argv[10] == 'true'
display = Gdk.Display.get_default()
x11_overlay = display.__gtype__.name == 'GdkX11Display'
background_controls = None
use_background_controls = not is_monitor or not x11_overlay

window = Gtk.Window(type=Gtk.WindowType.POPUP if is_monitor else Gtk.WindowType.TOPLEVEL,
                    title='goshot recording')
window.set_decorated(not is_monitor)
window.get_style_context().add_class('recording')
style = Gtk.CssProvider()
style.load_from_data(b"""
    .recording { background: #171b23; color: #f4f6fa; box-shadow: none; }
    .recording label { color: #f4f6fa; font-weight: bold; }
    .recording button { background: #303a49; color: #f4f6fa;
                        border-radius: 9px; padding: 8px 16px; }
    .recording button:hover { background: #43516a; }
    .recording .stop { background: #ab3b32; }
    .recording .stop:hover { background: #cc4d41; }
""")
Gtk.StyleContext.add_provider_for_screen(
    window.get_screen(), style, Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
window.set_keep_above(True)
window.set_resizable(False)
box = Gtk.Box(spacing=12)
box.set_border_width(12)
window.add(box)
drag_handle = Gtk.EventBox()
drag_handle.add(Gtk.Label(label='⋮⋮'))
drag_handle.set_tooltip_text('Drag recording controls')
box.pack_start(drag_handle, False, False, 0)
status = Gtk.Label(label='Starting recording…')
status.set_width_chars(20)
box.pack_start(status, False, False, 0)
start = Gtk.Button(label='Resume')
pause = Gtk.Button(label='Pause')
stop = Gtk.Button(label='Stop')
stop.get_style_context().add_class('stop')
for button in (start, pause, stop):
    box.pack_start(button, False, False, 0)
    button.set_no_show_all(True)

finishing = False
failed = False
recording_started = None
recording_limit = max(0, int(os.environ.get("GOSHOT_RECORD_LIMIT", "1800")))
limit_reached = False
recording_warning = ""
recording_elapsed = 0.0
recording_paused = False

startup_ready = False
pipeline_playing = False
first_encoded_buffer = False

def notify_recording_ready():
    global startup_ready, recording_started
    if pipeline_playing and first_encoded_buffer and not startup_ready and not finishing:
        try:
            os.write(5, b"1")
        except OSError:
            pass
        try:
            os.close(5)
        except OSError:
            pass
        startup_ready = True
        recording_started = time.monotonic()
    return False

def encoded_video_ready():
    global first_encoded_buffer
    first_encoded_buffer = True
    return notify_recording_ready()

def observe_encoded_video(pad, info):
    if not first_encoded_buffer:
        GLib.idle_add(encoded_video_ready)
    return Gst.PadProbeReturn.OK

queue.get_static_pad('src').add_probe(Gst.PadProbeType.BUFFER, observe_encoded_video)

def freeze_when_stopping(pad, info):
    return Gst.PadProbeReturn.DROP if finishing else Gst.PadProbeReturn.OK

source.get_static_pad('src').add_probe(
    Gst.PadProbeType.BUFFER | Gst.PadProbeType.BUFFER_LIST, freeze_when_stopping)

def toggle(paused):
    global recording_elapsed, recording_started, recording_paused
    if recording_started is None:
        return
    if paused == recording_paused:
        return
    if paused:
        recording_elapsed += time.monotonic() - recording_started
    else:
        recording_started = time.monotonic()
    recording_paused = paused
    pipeline.set_state(Gst.State.PAUSED if paused else Gst.State.PLAYING)
    start.set_visible(paused)
    pause.set_visible(not paused)
    update_elapsed()
    if background_controls is not None:
        background_controls.update(paused)

def update_elapsed():
    global limit_reached, recording_warning
    if finishing:
        return False
    if recording_started is None:
        return True
    elapsed = recording_elapsed
    if not recording_paused:
        elapsed += time.monotonic() - recording_started
    seconds = int(elapsed)
    state = 'Paused' if recording_paused else 'Recording'
    warning = ''
    if recording_limit:
        remaining = recording_limit - elapsed
        if remaining <= 0:
            limit_reached = True
            finish()
            return False
        if remaining <= 60:
            warning = f' · Stops in {math.ceil(remaining)}s'
    status.set_text(f'{state} · {seconds // 60:02d}:{seconds % 60:02d}{warning}')
    if background_controls is not None:
        try:
            background_controls.set_status(status.get_text())
        except Exception as error:
            recording_warning = 'Recording stopped because background controls are unavailable'
            print('goshot: warning: recording controls unavailable: ' + str(error), file=sys.stderr)
            finish()
            return False
    return True

GLib.timeout_add_seconds(1, update_elapsed)

result_dialog = None
result_status = None
file_buttons = []

def show_result():
    global result_dialog, result_status
    if result_dialog is not None:
        return
    window.hide()
    if background_controls is not None:
        background_controls.close()
    if border is not None:
        border.hide()
    result_dialog = Gtk.Dialog(title='Saving video')
    result_dialog.set_default_size(700, -1)
    content = result_dialog.get_content_area()
    content.set_spacing(8)
    content.set_border_width(16)
    result_status = Gtk.Label(label='Finalizing MP4...')
    result_status.set_xalign(0)
    content.pack_start(result_status, False, False, 0)
    display_path = os.environ.get('GOSHOT_RECORD_FINAL_PATH', path)
    for text in (os.path.dirname(display_path), display_path):
        row = Gtk.Box(spacing=8)
        label = Gtk.Entry()
        label.set_text(text)
        label.set_editable(False)
        label.set_width_chars(65)
        button = Gtk.Button.new_from_icon_name('edit-copy-symbolic', Gtk.IconSize.BUTTON)
        button.set_tooltip_text('Copy to clipboard')
        button.connect('clicked', lambda b, value=text: Gtk.Clipboard.get(Gdk.SELECTION_CLIPBOARD).set_text(value, -1))
        row.pack_start(label, True, True, 0)
        row.pack_start(button, False, False, 0)
        content.pack_start(row, False, False, 0)
    links = Gtk.Box(spacing=12)
    for label, target in [('Open video', display_path), ('Open folder', os.path.dirname(display_path))]:
        button = Gtk.LinkButton.new_with_label(GLib.filename_to_uri(target, None), label)
        button.set_sensitive(False)
        file_buttons.append(button)
        links.pack_start(button, False, False, 0)
    content.pack_start(links, False, False, 0)
    close = result_dialog.add_button('Close', Gtk.ResponseType.CLOSE)
    close.set_sensitive(False)
    file_buttons.append(close)
    result_dialog.connect('response', lambda *args: Gtk.main_quit())
    def close_result(*unused):
        if completed:
            Gtk.main_quit()
        return True
    result_dialog.connect('delete-event', close_result)
    result_dialog.show_all()
    result_dialog.present()

completed = False
termination_requested = False
finalize_timeout = 0

def finalized(error=None):
    global failed, completed, finalize_timeout, path
    if completed:
        return False
    completed = True
    if finalize_timeout:
        GLib.source_remove(finalize_timeout)
        finalize_timeout = 0
    if result_dialog is None:
        show_result()
    if not error and not startup_ready:
        error = "Recording stopped before any video frame was captured"
    if not error:
        try:
            os.fsync(4)
            final_path = os.environ.get('GOSHOT_RECORD_FINAL_PATH', path)
            if final_path != path:
                if os.path.islink(final_path) or os.path.isdir(final_path):
                    raise OSError('recording path is not a regular file: ' + final_path)
                os.replace(path, final_path)
                path = final_path
        except OSError as publish_error:
            error = str(publish_error)
    if error:
        failed = True
        result_dialog.set_title('Recording failed')
        result_status.set_text('Recording failed: ' + error)
        file_buttons[-1].set_sensitive(True)
    else:
        result_dialog.set_title('Video created')
        details = f'MP4 / H.264 Baseline / AAC-LC · {os.path.getsize(path):,} bytes'
        result_status.set_text(details + ('\n' + recording_warning if recording_warning else ''))
        for button in file_buttons:
            button.set_sensitive(True)
    if termination_requested or limit_reached:
        Gtk.main_quit()
    return False

def shutdown(error=None):
    pipeline.set_state(Gst.State.NULL)
    GLib.idle_add(finalized, error)

def finish(*unused):
    global finishing, finalize_timeout
    if not finishing:
        finishing = True
        show_result()
        def timed_out():
            global finalize_timeout
            finalize_timeout = 0
            finalized('MP4 finalization timed out')
            threading.Thread(target=pipeline.set_state, args=(Gst.State.NULL,), daemon=True).start()
            return False
        finalize_timeout = GLib.timeout_add_seconds(30, timed_out)
        def eos():
            pipeline.set_state(Gst.State.PLAYING)
            pipeline.send_event(Gst.Event.new_eos())
        threading.Thread(target=eos, daemon=True).start()
    return True

def terminate(*unused):
    global termination_requested
    termination_requested = True
    if completed:
        GLib.idle_add(Gtk.main_quit)
    else:
        GLib.idle_add(finish)
    return GLib.SOURCE_REMOVE

if hasattr(GLib, 'unix_signal_add'):
    GLib.unix_signal_add(GLib.PRIORITY_DEFAULT, signal.SIGINT, terminate)
    GLib.unix_signal_add(GLib.PRIORITY_DEFAULT, signal.SIGTERM, terminate)
else:
    signal.signal(signal.SIGINT, terminate)
    signal.signal(signal.SIGTERM, terminate)

start.connect('clicked', lambda b: toggle(False))
pause.connect('clicked', lambda b: toggle(True))
stop.connect('clicked', finish)
window.connect('delete-event', finish)

def message(bus, msg):
    global finishing, pipeline_playing
    if msg.type == Gst.MessageType.STATE_CHANGED and msg.src == pipeline:
        old, new, pending = msg.parse_state_changed()
        pipeline_playing = new == Gst.State.PLAYING
        notify_recording_ready()
    elif msg.type == Gst.MessageType.ERROR:
        error, debug = msg.parse_error()
        print(str(error), file=sys.stderr)
        finishing = True
        show_result()
        threading.Thread(target=shutdown, args=(str(error),), daemon=True).start()
    elif msg.type == Gst.MessageType.EOS:
        threading.Thread(target=shutdown, daemon=True).start()

monitor = None
capture_rectangle = None
if is_monitor:
    sx, sy = int(sys.argv[8]), int(sys.argv[9])
    connector = sys.argv[11] if len(sys.argv) > 11 else ''
    if connector:
        monitor = next((display.get_monitor(i)
                        for i in range(display.get_n_monitors())
                        if display.get_monitor(i).get_model() == connector), None)
    else:
        monitor = display.get_monitor_at_point(sx, sy)
    if monitor is None:
        sys.exit('The recording monitor is no longer available')
    geometry = monitor.get_geometry()
    capture_rectangle = (
        geometry.x + int(fractions[0]*geometry.width),
        geometry.y + int(fractions[1]*geometry.height),
        geometry.x + math.ceil(fractions[2]*geometry.width),
        geometry.y + math.ceil(fractions[3]*geometry.height),
    )

panel_position = None
panel_size = (0, 0)
drag_offset = None


def panel_zones():
    areas = []
    for index in range(display.get_n_monitors()):
        area = display.get_monitor(index).get_workarea()
        areas.append((area.x, area.y, area.x+area.width, area.y+area.height))
    return safe_zones(areas, capture_rectangle)


def place_panel(x, y, width=None, height=None):
    global panel_position, panel_size
    if not is_monitor:
        window.move(int(x), int(y))
        return True
    if width is None:
        width, height = panel_size
    target = safe_position(panel_zones(), width, height, int(x), int(y))
    if target is None:
        return False
    panel_position, panel_size = target, (width, height)
    window.move(*target)
    return True


def begin_panel_drag(widget, event):
    global drag_offset
    if event.button != 1:
        return False
    x, y = panel_position if panel_position is not None else window.get_position()
    drag_offset = (event.x_root-x, event.y_root-y)
    return True


def move_panel_drag(widget, event):
    if drag_offset is None:
        return False
    place_panel(event.x_root-drag_offset[0], event.y_root-drag_offset[1])
    return True


def end_panel_drag(widget, event):
    global drag_offset
    drag_offset = None
    return True


drag_handle.add_events(Gdk.EventMask.BUTTON_PRESS_MASK |
                       Gdk.EventMask.BUTTON_RELEASE_MASK |
                       Gdk.EventMask.POINTER_MOTION_MASK)
drag_handle.connect('button-press-event', begin_panel_drag)
drag_handle.connect('motion-notify-event', move_panel_drag)
drag_handle.connect('button-release-event', end_panel_drag)

box.show_all()
start.show()
pause.show()
button_width = max(start.get_preferred_size()[1].width,
                   pause.get_preferred_size()[1].width)
start.set_size_request(button_width, -1)
pause.set_size_request(button_width, -1)
start.hide()
stop.show()
if not is_monitor:
    background_controls = BackgroundRecordingControls(toggle, finish, lambda: recording_paused)
    if not background_controls.start():
        error_dialog = Gtk.MessageDialog(text="Recording cannot start", secondary_text="No tray or persistent notification controls available", buttons=Gtk.ButtonsType.CLOSE)
        error_dialog.run()
        error_dialog.destroy()
        sys.exit("No background recording controls available")
if is_monitor:
    request = box.get_preferred_size()[1]
    panel_size = (request.width, request.height)
    if use_background_controls or not place_panel(capture_rectangle[2]-request.width,
                                                  capture_rectangle[3]+8):
        use_background_controls = True
        background_controls = BackgroundRecordingControls(toggle, finish, lambda: recording_paused)
        if not background_controls.start():
            error_dialog = Gtk.MessageDialog(text="Recording cannot start", secondary_text="No space outside the capture area and no background controls available", buttons=Gtk.ButtonsType.CLOSE)
            error_dialog.run()
            error_dialog.destroy()
            sys.exit('No space outside the capture area and no tray or persistent notification controls available')
    window.set_size_request(*panel_size)
    def panel_allocated(widget, allocation):
        if finishing or use_background_controls:
            return
        x, y = panel_position
        if not place_panel(x, y, allocation.width, allocation.height):
            window.hide()
            finish()
    window.connect('size-allocate', panel_allocated)

border = None
if is_monitor and x11_overlay:
    monitor_index = next((i for i in range(display.get_n_monitors()) if display.get_monitor(i) == monitor), 0)
    border = Gtk.Window(type=Gtk.WindowType.POPUP if x11_overlay else Gtk.WindowType.TOPLEVEL)
    border.set_title('goshot recording area')
    border.set_decorated(False)
    border.set_accept_focus(False)
    border.set_focus_on_map(False)
    border.set_skip_taskbar_hint(True)
    border.set_skip_pager_hint(True)
    border.set_keep_above(True)
    border.set_app_paintable(True)
    border.set_name('goshot-recording-outline')
    css = Gtk.CssProvider()
    css.load_from_data(b'#goshot-recording-outline { background-color: transparent; background-image: none; box-shadow: none; }')
    border.get_style_context().add_provider(css, Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
    visual = border.get_screen().get_rgba_visual()
    if visual:
        border.set_visual(visual)
    def draw_border(widget, cr):
        w, h = widget.get_allocated_width(), widget.get_allocated_height()
        cr.set_operator(cairo.OPERATOR_SOURCE)
        cr.set_source_rgba(0, 0, 0, 0)
        cr.paint()
        cr.set_source_rgba(1, 0.48, 0, 1)
        cr.set_line_width(3)
        x, y = fractions[0]*w, fractions[1]*h
        width, height = (fractions[2]-fractions[0])*w, (fractions[3]-fractions[1])*h
        x0, y0 = max(1.5, x-1.5), max(1.5, y-1.5)
        x1, y1 = min(w-1.5, x+width+1.5), min(h-1.5, y+height+1.5)
        cr.rectangle(x0, y0, x1-x0, y1-y0)
        cr.stroke()
        return True
    border.connect('draw', draw_border)
    def configure_border_surface(widget):
        surface = widget.get_window()
        surface.set_opaque_region(cairo.Region())
        surface.input_shape_combine_region(cairo.Region(), 0, 0)
        surface.set_pass_through(True)
    border.connect('realize', configure_border_surface)
    border.connect('map', configure_border_surface)
    geometry = monitor.get_geometry()
    border.set_default_size(geometry.width, geometry.height)
    if x11_overlay:
        border.move(geometry.x, geometry.y)
        border.resize(geometry.width, geometry.height)
    else:
        border.maximize()
    border.show_all()

bus = pipeline.get_bus()
bus.add_signal_watch()
bus.connect('message', message)
if not use_background_controls:
    window.show_all()
    stop.show()
    pause.show()
if pipeline.set_state(Gst.State.PLAYING) == Gst.StateChangeReturn.FAILURE:
    pipeline.set_state(Gst.State.NULL)
    sys.exit('Failed to start recording')
Gtk.main()
if background_controls is not None:
    background_controls.close()
sys.exit(1 if failed else 0)
