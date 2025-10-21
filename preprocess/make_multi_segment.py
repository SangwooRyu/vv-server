import struct
import os
from typing import List

# Header
# start_nr
# num_frame
# total_len
# offset0
# offset1
# ...
# offset of (num_frame - 1)

INT_SIZE = 4

data_name = 'phil9'
data_root = f'./static/{data_name}'

segment_cand = [30, 120, 300] # 1s, 4s, 10s
q_level = [0, 1, 2, 3]

for s_size in segment_cand:
    for l in q_level:
        target_dir = os.path.join(data_root, f'frames/compressed_ext/{l}')
        res_dir = os.path.join(data_root, f'segments/segments-{s_size}f/{l}')
        os.makedirs(res_dir, exist_ok=True)

        filename_list = next(os.walk(target_dir))[2]
        filename_list.sort()

        segment_offset = 0
        segment_num = 0
        search = True
        while search:
            segment_start_frame_nr = segment_offset
            segment_last_frame_nr = segment_offset + s_size - 1

            if segment_last_frame_nr > len(filename_list):
                segment_last_frame_nr = len(filename_list) - 1
                search = False

            data_blocks = []

            for idx in range(segment_start_frame_nr, segment_last_frame_nr + 1):
                filename = filename_list[idx]
                filepath = os.path.join(target_dir, filename)
                with open(filepath, 'rb') as draco_file:
                    draco_bin = draco_file.read()
                    data_blocks.append(draco_bin)

            num_frame = segment_last_frame_nr - segment_start_frame_nr + 1
            header_int_count = 3 + num_frame
            header_size = header_int_count * INT_SIZE

            offsets = []
            current_offset = header_size
            for data in data_blocks:
                offsets.append(current_offset)
                current_offset += len(data)

            totalLen = current_offset - header_size
            header_data_list = [segment_start_frame_nr, num_frame, totalLen] + offsets
            header_format = f'<{header_int_count}i'

            output_filename = f'segment_{str(segment_num).zfill(5)}.bin'
            output_filepath = os.path.join(res_dir, output_filename)

            with open(output_filepath, 'wb') as f:
                packed_header: bytes = struct.pack(header_format, *header_data_list)
                f.write(packed_header)

                for i, data in enumerate(data_blocks):
                    f.write(data)

            segment_num += 1
            segment_offset = segment_offset + s_size

            if segment_last_frame_nr == len(filename_list) - 1:
                break