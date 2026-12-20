# B12. Camera zoom: journey

PRD: [B12. Camera zoom](../../prd/world-and-movement/b12-camera-zoom.md)

```mermaid
flowchart TD
  start([In the world]) --> zoom(Wheel or zoom key)
  zoom --> dir{Which way?}
  dir -- out --> far[Camera pulls back, angle lowers]
  dir -- in --> near[Camera closes in, angle steepens]
  far --> limit{At the far limit?}
  limit -- yes --> stays[Stops at about 40 m]
  limit -- no --> view[Land shows toward the horizon]
  near --> close{At the close limit?}
  close -- yes --> stays2[Stops at the close view]
  close -- no --> view
  view --> save[Zoom saved with account settings]
  stays --> save
  stays2 --> save
  save --> done([Still facing north, keys unchanged])
```
