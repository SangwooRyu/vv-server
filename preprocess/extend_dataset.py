
import os
import shutil
from pathlib import Path


data_name = 'phil9'
data_root = f'./static/{data_name}'
target_frame_count = 900

q_level = [0, 1, 2, 3]

for l in q_level:
    print(f"Processing for quality {l}")
    src_dir = os.path.join(data_root, f'frames/compressed/{l}')
    dst_dir = os.path.join(data_root, f'frames/compressed_ext/{l}')
    os.makedirs(dst_dir, exist_ok=True)

    filename_list = next(os.walk(src_dir))[2]
    filename_list.sort()

    num_frames = len(filename_list)

    copied_count = 0
    for dst_idx in range(target_frame_count):
        src_idx = dst_idx % num_frames

        src_name = f"frame{src_idx:04d}.drc"
        dst_name = f"frame{dst_idx:04d}.drc"

        src_path = os.path.join(src_dir, src_name)
        dst_path = os.path.join(dst_dir, dst_name)

        shutil.copy2(src_path, dst_path)
        copied_count += 1

    if copied_count == target_frame_count:
        print(f"Sucess for quality {l} - Total {copied_count} frames.")