import time
import os
import sys

os.environ["GDK_BACKEND"] = "x11,wayland"
import gi

gi.require_version('Gtk', '3.0')
from gi.repository import Gtk, Gio, GLib


class BackgroundRecordingControls:
    def __init__(self, toggle, stop, is_paused):
        self.toggle = toggle
        self.stop_recording = stop
        self.is_paused = is_paused
        self.icon = None
        self.notification = 0
        self.connection = None
        self.subscriptions = []
        self.closed = False
        self.backend = None

    def start(self):
        self.icon = Gtk.StatusIcon.new_from_icon_name('media-record')
        self.icon.set_tooltip_text('goshot recording')
        self.icon.set_visible(True)
        deadline = time.monotonic() + 0.25
        while time.monotonic() < deadline and not self.icon.is_embedded():
            while Gtk.events_pending():
                Gtk.main_iteration_do(False)
            time.sleep(0.01)
        if self.icon.is_embedded():
            self.backend = 'tray'
            self.icon.connect('activate', lambda *args: self.toggle(not self.is_paused()))
            self.icon.connect('popup-menu', self.show_menu)
            return True
        self.icon.set_visible(False)
        try:
            self.connection = Gio.bus_get_sync(Gio.BusType.SESSION, None)
            caps = self.call('GetCapabilities', None, '(as)').unpack()[0]
            if 'actions' not in caps or 'persistence' not in caps:
                return False
            for member in ('ActionInvoked', 'NotificationClosed'):
                self.subscriptions.append(self.connection.signal_subscribe(
                    'org.freedesktop.Notifications', 'org.freedesktop.Notifications',
                    member, '/org/freedesktop/Notifications', None,
                    Gio.DBusSignalFlags.NONE, self.on_signal))
            self.backend = 'notifications'
            self.update(False)
            return bool(self.notification)
        except GLib.Error as error:
            print('Recording notification controls: ' + str(error), file=sys.stderr)
            self.close()
            return False

    def call(self, method, parameters, reply):
        return self.connection.call_sync(
            'org.freedesktop.Notifications', '/org/freedesktop/Notifications',
            'org.freedesktop.Notifications', method, parameters,
            GLib.VariantType.new(reply), Gio.DBusCallFlags.NONE, 2000, None)

    def set_status(self, text):
        paused = self.is_paused()
        if text == getattr(self, 'status_text', None) and paused == getattr(self, 'last_paused', None):
            return
        self.status_text = text
        self.last_paused = paused
        self.update(paused)

    def update(self, paused):
        if self.closed:
            return
        state = 'Paused' if paused else 'Recording'
        action = 'Resume' if paused else 'Pause'
        if self.backend == 'tray':
            self.icon.set_tooltip_text('goshot · ' + getattr(self, 'status_text', state))
        elif self.backend == 'notifications':
            hints = {'resident': GLib.Variant('b', True),
                     'transient': GLib.Variant('b', False),
                     'urgency': GLib.Variant('y', 0),
                     'suppress-sound': GLib.Variant('b', True)}
            values = ('goshot', self.notification, 'media-record',
                      'goshot · ' + state,
                      getattr(self, 'status_text', 'Recording controls are available here.'),
                      ['toggle', action, 'stop', 'Stop'], hints, 0)
            self.notification = self.call('Notify', GLib.Variant('(susssasa{sv}i)', values), '(u)').unpack()[0]

    def show_menu(self, icon, button, activate_time):
        menu = Gtk.Menu()
        item = Gtk.MenuItem(label='Resume' if self.is_paused() else 'Pause')
        item.connect('activate', lambda *args: self.toggle(not self.is_paused()))
        menu.append(item)
        stop = Gtk.MenuItem(label='Stop')
        stop.connect('activate', lambda *args: self.stop_recording())
        menu.append(stop)
        menu.show_all()
        self.menu = menu
        menu.popup(None, None, Gtk.StatusIcon.position_menu, icon, button, activate_time)

    def on_signal(self, connection, sender, path, interface, member, parameters):
        if self.closed:
            return
        values = parameters.unpack()
        if values[0] != self.notification:
            return
        if member == 'ActionInvoked':
            if values[1] == 'toggle':
                self.toggle(not self.is_paused())
            elif values[1] == 'stop':
                self.stop_recording()
        elif member == 'NotificationClosed':
            self.notification = 0
            self.stop_recording()

    def close(self):
        if self.closed:
            return
        self.closed = True
        if self.icon is not None:
            self.icon.set_visible(False)
        if self.connection is not None:
            for subscription in self.subscriptions:
                self.connection.signal_unsubscribe(subscription)
            if self.notification:
                try:
                    self.call('CloseNotification', GLib.Variant('(u)', (self.notification,)), '()')
                except GLib.Error:
                    pass
        self.notification = 0
