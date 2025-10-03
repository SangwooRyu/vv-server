
import os
import xml.etree.ElementTree as ET
from xml.etree.ElementTree import Element, SubElement, ElementTree

# Set params
data_name = 'phil9'
data_root = f'./static/{data_name}'
save_path = os.path.join(data_root, f'manifest.mpd')
base_url = '141.223.124.23'
base_port = 9000
num_repre = 4

# Make tree
uncom_3_path = os.path.join(data_root, 'uncompressed/3')
uncom_filename_list = next(os.walk(uncom_3_path))[2]
uncom_filename_list.sort()

com_3_path = os.path.join(data_root, 'compressed/3')
com_filename_list = next(os.walk(com_3_path))[2]
com_filename_list.sort()

num_frame = len(next(os.walk(uncom_3_path))[2])

root = Element('MPD')
root.set('xmlns', 'urn:mpeg:dash:schema:mpd:2011')
root.set('type', 'static')
root.set('profiles', 'urn:mpeg:dash:profile:isoff-live:2011')
root.set('mediaDuration', str(num_frame))

SubElement(root, 'BaseURL').text = f'{base_url}:{base_port}/'

period = SubElement(root, 'Period')
ad_set = SubElement(period, 'AdaptationSet')

for r in range(num_repre):
    rep = SubElement(ad_set, 'Representation')
    rep.set('id', str(r))
    rep.set('codecs', 'draco')
    rep.set('mimeType', '3d/ptcl')

    frames = SubElement(rep, 'FrameList')
    for frame_idx in range(num_frame):
        frame_str = str(frame_idx).zfill(4)
        frame = SubElement(frames, 'FrameURL')
        frame.set('media', f'/{data_name}/compressed/{r}/frame{frame_str}.drc')
        frame.set('frameIdx', str(frame_idx))

# Save
tree = ElementTree(root)
ET.indent(tree, space="\t", level=0)
tree.write(save_path, encoding='UTF-8', xml_declaration=True)