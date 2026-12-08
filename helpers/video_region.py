import ctypes
import math
import gi

gi.require_version('Gst', '1.0')
gi.require_version('GstVideo', '1.0')
from gi.repository import Gst, GstVideo, GLib

class _NativeVideoCropMeta(ctypes.Structure):
    _fields_ = [('flags', ctypes.c_uint32), ('info', ctypes.c_void_p),
                ('x', ctypes.c_uint32), ('y', ctypes.c_uint32),
                ('width', ctypes.c_uint32), ('height', ctypes.c_uint32)]


def video_buffer_region(buffer, width, height):
    meta = buffer.get_meta(GstVideo.video_crop_meta_api_get_type())
    if meta is None:
        return (0, 0, width, height)
    native = _NativeVideoCropMeta.from_address(hash(meta))
    x, y, w, h = native.x, native.y, native.width, native.height
    if w <= 0 or h <= 0 or x + w > width or y + h > height:
        raise ValueError('Invalid video crop metadata')
    return (x, y, w, h)


def video_crop_properties(canvas, region, fractions, even):
    width, height = canvas
    x, y, w, h = region
    if not (0 <= x < width and 0 <= y < height and 0 < w <= width - x and 0 < h <= height - y):
        raise ValueError('Invalid video crop region')
    if len(fractions) != 4 or not all(math.isfinite(f) for f in fractions):
        raise ValueError('Invalid recording crop fractions')
    left, top, right, bottom = fractions
    if not (0 <= left < right <= 1 and 0 <= top < bottom <= 1):
        raise ValueError('Invalid recording crop fractions')
    min_size = 2 if even else 1
    if w < min_size or h < min_size:
        raise ValueError('Selected video source is too small')
    l, t = min(int(w * left), w - min_size), min(int(h * top), h - min_size)
    r, b = max(0, w - int(w * right)), max(0, h - int(h * bottom))
    r, b = min(r, w - l - min_size), min(b, h - t - min_size)
    if even:
        r += (w - l - r) % 2
        b += (h - t - b) % 2
    return (l, t, width - w + r, height - h + b)


class VideoRegionCrop:
    def __init__(self, source, crop, fractions=(0, 0, 1, 1), even=False):
        self.source, self.crop = source, crop
        self.fractions, self.even = fractions, even
        self.canvas = self.region = None
        self.properties = None
        source.get_static_pad('src').add_probe(Gst.PadProbeType.BUFFER, self.probe)

    def probe(self, pad, info):
        try:
            caps = pad.get_current_caps().get_structure(0)
            canvas = (caps.get_value('width'), caps.get_value('height'))
            region = video_buffer_region(info.get_buffer(), *canvas)
            properties = video_crop_properties(canvas, region, self.fractions, self.even)
            if properties != self.properties:
                for key, value in zip(('left', 'top', 'right', 'bottom'), properties):
                    self.crop.set_property(key, value)
                self.properties = properties
            self.canvas, self.region = canvas, region
            return Gst.PadProbeReturn.OK
        except Exception as error:
            gst_error = GLib.Error.new_literal(Gst.StreamError.quark(), str(error), Gst.StreamError.FORMAT)
            self.source.post_message(Gst.Message.new_error(self.source, gst_error, str(error)))
            return Gst.PadProbeReturn.DROP
