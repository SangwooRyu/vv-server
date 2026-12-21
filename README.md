# Volumetric Video Streaming – Server

Server implementation of a point cloud video streaming
system supporting both WebRTC and DASH.

Client: [vv-client](https://github.com/SangwooRyu/vv-client)

## How to Run

Place Draco frames in `static/phil9/frames/compressed_ext/{0,1,2,3}/`.

```sh
python preprocess/make_multi_segment.py
python preprocess/make_mpd_phil9.py

go run dash_module/dash_server.go
```

In another terminal:

```sh
cd webrtc_module
go run .
```

## Acknowledgements

Parts of the WebRTC implementation were adapted from
[pc-webrtc-m2m](https://github.com/idlab-discover/pc-webrtc-m2m).
