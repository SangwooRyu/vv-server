
import os
import struct

INT_SIZE = 4

data_name = 'phil9'
data_root = f'./static/{data_name}'

q_level = [0, 1, 2, 3]

print('All frames should start with DRACO')
for l in q_level:
    segment_path = os.path.join(data_root, f'segments/segments-30f/{l}')
    segment_file_list = next(os.walk(segment_path))[2]
    segment_file_list.sort()

    for i in range(len(segment_file_list)):
        segment_file = os.path.join(segment_path, segment_file_list[i])

        with open(segment_file, 'rb') as f:
            read_header = f.read(12) # First 3 int contains metadata of the segment
            unpacked_header = struct.unpack('<3i', read_header)
            start_nr = unpacked_header[0]
            num_frames = unpacked_header[1]

            header_offsets_size = INT_SIZE * num_frames
            header_offsets_format = f'<{num_frames}i'

            read_header_offsets = f.read(header_offsets_size)
            unpacked_header_offsets = struct.unpack(header_offsets_format, read_header_offsets)

            print(f'Level {l} {segment_file_list[i]} has {unpacked_header[1]} frames starting from {unpacked_header[0]}')
            for i in range(num_frames):
                f.seek(unpacked_header_offsets[i])
                if i < num_frames - 1:
                    target_frame_len = unpacked_header_offsets[i + 1] - unpacked_header_offsets[i]
                    data = f.read(target_frame_len)
                else:
                    data = f.read()
                print('Frame', start_nr + i, data[:10])