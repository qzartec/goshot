import json
import sys
Gst.init(None)
path, node = sys.argv[1:3]
pipeline = Gst.Pipeline.new('goshot-window')
source = Gst.ElementFactory.make('pipewiresrc')
crop = Gst.ElementFactory.make('videocrop')
convert = Gst.ElementFactory.make('videoconvert')
encoder = Gst.ElementFactory.make('pngenc')
sink = Gst.ElementFactory.make('fdsink')
if any(item is None for item in (source, crop, convert, encoder, sink)):
    raise RuntimeError('Missing GStreamer window capture plugin')
source.set_property('fd', 3)
source.set_property('path', node)
source.set_property('num-buffers', 1)
sink.set_property('fd', 4)
for item in (source, crop, convert, encoder, sink):
    pipeline.add(item)
for left, right in zip((source, crop, convert, encoder), (crop, convert, encoder, sink)):
    if not left.link(right):
        raise RuntimeError('Failed to link window capture pipeline')
region = VideoRegionCrop(source, crop)
try:
    if pipeline.set_state(Gst.State.PLAYING) == Gst.StateChangeReturn.FAILURE:
        raise RuntimeError('Failed to start window capture')
    message = pipeline.get_bus().timed_pop_filtered(12 * Gst.SECOND, Gst.MessageType.ERROR | Gst.MessageType.EOS)
    if message is None:
        raise RuntimeError('Window capture timed out')
    if message.type == Gst.MessageType.ERROR:
        raise RuntimeError(str(message.parse_error()[0]))
    if region.canvas is None or region.region is None:
        raise RuntimeError('Window capture returned no video frame')
    print(json.dumps({'canvas_width': region.canvas[0], 'canvas_height': region.canvas[1],
                      'width': region.region[2], 'height': region.region[3]}), flush=True)
finally:
    pipeline.set_state(Gst.State.NULL)
