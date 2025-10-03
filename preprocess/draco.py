
import numpy as np
import open3d as o3d
import DracoPy


# Given Open3d point clud, Encode with draco and return binary
def encode_draco(pcd):
    points = np.asarray(pcd.points) # will be converted to float32 inside DracoPy.encode
    colors = np.asarray(pcd.colors)

    if colors.dtype == np.float64 or colors.dtype == np.float32:
        colors = (colors * 255.).astype(np.uint8)

    binary = DracoPy.encode(points, colors=colors)

    return binary

# Decode draco encoded file and return numpy points
def decode_draco(fd):
    decoded = DracoPy.decode(fd.read())

    pcd = o3d.geometry.PointCloud()
    pcd.points = o3d.utility.Vector3dVector(decoded.points)
    pcd.colors = o3d.utility.Vector3dVector((decoded.colors) / 255.)

    return pcd
