# B11. Sprint and waypoints: journey

PRD: [B11. Sprint and waypoints](../../prd/world-and-movement/b11-sprint-and-waypoints.md)

## Sprinting and waypoints

```mermaid
flowchart TD
  start([Walking out of combat]) --> mode{Walk mode on?}
  mode -- yes --> walking[Stays at walk speed]
  mode -- no --> wait(Keep walking 2 s)
  wait --> sprint[Sprint at 1.6 times speed]
  sprint --> jump(Jump)
  jump --> sprint
  start --> shift(Press Left Shift)
  shift --> notice[Notice: Walk or Sprint]
  notice --> mode
  sprint --> near{Within 12 m of a stone?}
  near -- yes --> found[Notice: Waypoint found]
  found --> flare[Crystal lights, beam and ring]
  flare --> map[Waypoint lit on map]
  map --> tele(Pick it in the map window)
  tele --> go([Teleport as in B9])
  near -- no --> sprint
```

## Stopping and dying

```mermaid
flowchart TD
  sprint[Sprinting] --> halt([Back to walking])
  sprint -. "stop · attack · skill · hit · combat" .-> halt
  start([Player dies]) --> waypoint{Inside an underground place?}
  waypoint -- yes --> inside[Up at the waypoint inside]
  waypoint -- no --> nearest[Up at nearest waypoint or town]
  inside --> up([Playing on])
  nearest --> up
```
