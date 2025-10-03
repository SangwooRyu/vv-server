
import os
import open3d as o3d

from draco import encode_draco

if __name__ == "__main__":
    data_name = 'phil9'
    data_root = f'./static/{data_name}/uncompressed/3'
    save_root_com = f'./static/{data_name}/compressed'
    save_root_uncom = f'./static/{data_name}/uncompressed'

    data_list = next(os.walk(data_root))[2]
    data_list.sort()

    ratios = [0.1, 0.4, 0.7]
    for idx in range(len(ratios) + 1):
        save_dir = os.path.join(save_root_com, str(idx))
        os.makedirs(save_dir, exist_ok=True)

        save_dir = os.path.join(save_root_uncom, str(idx))
        os.makedirs(save_dir, exist_ok=True)

    for filename in data_list:
        full_path = os.path.join(data_root, filename)
        pcd = o3d.io.read_point_cloud(full_path)

        save_path_com_3 = os.path.join(save_root_com, '3', filename.replace('.ply', '.drc'))
        binary = encode_draco(pcd)
        with open(save_path_com_3, 'wb') as draco_file:
            draco_file.write(binary)

        for idx, r in enumerate(ratios):
            save_path_uncom = os.path.join(save_root_uncom, str(idx), filename)
            save_path_com = os.path.join(save_root_com, str(idx), filename.replace('.ply', '.drc'))

            downpcd = pcd.random_down_sample(sampling_ratio=r)
            o3d.io.write_point_cloud(save_path_uncom, downpcd, write_ascii=True)

            binary = encode_draco(downpcd)
            with open(save_path_com, 'wb') as draco_file:
                draco_file.write(binary)