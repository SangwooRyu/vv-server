
import os
import xml.etree.ElementTree as ET
from xml.etree.ElementTree import Element, SubElement, ElementTree

def get_avg_bitrate(data_dir):
    files = os.listdir(data_dir)
    if not files:
        return 0
    total_size = sum(os.path.getsize(os.path.join(data_dir, f)) for f in files)
    avg_size_per_frame = total_size / len(files)
    return int(avg_size_per_frame / 0.1) * 8 # bps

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
    # calculate bitrate of the representation
    repres_dir = os.path.join(data_root, f'compressed/{r}')
    bitrate = get_avg_bitrate(repres_dir)

    rep = SubElement(ad_set, 'Representation')
    rep.set('id', str(r))
    rep.set('codecs', 'draco')
    rep.set('bandwidth', str(bitrate)) #bps
    rep.set('mimeType', '3d/ptcl')

    frame_template = SubElement(rep, 'FrameTemplate')
    frame_template.set('media', f'/{data_name}/compressed/{r}/$frame%04d$.drc')
    frame_template.set('startNumber', str(0))

# Save
tree = ElementTree(root)
ET.indent(tree, space="\t", level=0)
tree.write(save_path, encoding='UTF-8', xml_declaration=True)