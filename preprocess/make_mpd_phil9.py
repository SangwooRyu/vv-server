
import os
import struct
import xml.etree.ElementTree as ET
from xml.etree.ElementTree import Element, SubElement, ElementTree

def get_avg_bitrate(data_dir, fps):
    files = os.listdir(data_dir)
    if not files:
        return 0
    total_size = sum(os.path.getsize(os.path.join(data_dir, f)) for f in files)
    avg_size_per_frame = total_size / len(files)
    return int(avg_size_per_frame * fps) * 8 # bps

# Set params
data_name = 'phil9'
data_root = f'./static/{data_name}'
save_path = os.path.join(data_root, f'manifest.mpd')
num_repre = 4
media_fps = 30

# Make tree
uncom_3_path = os.path.join(data_root, 'frames/compressed_ext/3')
num_frame = len(next(os.walk(uncom_3_path))[2])

root = Element('MPD')
root.set('xmlns', 'urn:mpeg:dash:schema:mpd:2011')
root.set('type', 'static')
root.set('profiles', 'urn:mpeg:dash:profile:isoff-live:2011')
root.set('mediaDuration', str(num_frame))
root.set('mediaFPS', str(media_fps))

period = SubElement(root, 'Period')

ad_set = SubElement(period, 'AdaptationSet')
ad_set.set('id', str(0))
ad_set.set('codecs', 'draco')
ad_set.set('mimeType', '3d/ptcl')

for r in range(num_repre):
    # calculate bitrate of the representation
    repres_dir = os.path.join(data_root, f'frames/compressed_ext/{r}')
    bitrate = get_avg_bitrate(repres_dir, media_fps)

    rep = SubElement(ad_set, 'Representation')
    rep.set('id', str(r))
    rep.set('bandwidth', str(bitrate)) #bps

    frame_template = SubElement(rep, 'FrameTemplate')
    frame_template.set('media', f'/{data_name}/frames/compressed_ext/{r}/$frame%04d$.drc')
    frame_template.set('startNumber', str(0))

    segment_cand = [30, 120, 300]
    for idx, s_size in enumerate(segment_cand):
        segment_path = os.path.join(data_root, f'segments/segments-{s_size}f/{r}')
        segment_file_list = next(os.walk(segment_path))[2]
        segment_file_list.sort()
        num_segments = len(segment_file_list)

        segmentList = SubElement(rep, 'SegmentList')
        segmentList.set('startNumber', str(0))
        segmentList.set('segmentNum', str(num_segments))
        segmentList.set('segmentSize', str(s_size))

        for i in range(len(segment_file_list)):
            segment_file = os.path.join(segment_path, segment_file_list[i])
            with open(segment_file, 'rb') as f:
                read_header = f.read(8)
                unpacked_header = struct.unpack('<2i', read_header)
                start_nr = unpacked_header[0]
                num_frames = unpacked_header[1]
            segment = SubElement(segmentList, 'SegmentUrl')
            segment.set('media', f'/{data_name}/segments/segments-{s_size}f/{r}/{segment_file_list[i]}')
            segment.set('startNumber', str(start_nr))
            segment.set('duration', str(num_frames))

# Save
tree = ElementTree(root)
ET.indent(tree, space="\t", level=0)
tree.write(save_path, encoding='UTF-8', xml_declaration=True)