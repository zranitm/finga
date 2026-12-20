# B6. Key bindings: journey

PRD: [B6. Key bindings](../../prd/world-and-movement/b6-key-bindings.md)

```mermaid
flowchart TD
  start([Settings open]) --> open(Click Key bindings)
  open --> list[Actions listed by group]
  list --> action(Click an action's key)
  action --> press(Press a new key)
  press --> fixed{Allowed key?}
  fixed -- no --> why[Window says why]
  why --> list
  fixed -- yes --> taken{Another action has it?}
  taken -- yes --> swap[Keys swap, window says what moved]
  taken -- no --> bind[Key bound]
  swap --> saved[Applies at once, saved to account]
  bind --> saved
  saved --> ctrl{Ctrl bound?}
  ctrl -- yes --> warn[Browser shortcut warning]
  ctrl -- no --> list
  warn --> list
  list --> reset(Click Reset to default)
  reset --> sure[Confirm asked]
  sure --> back[Every key back to default]
  back --> done([Play with the keys])
  saved --> done
  action -. "Esc · click elsewhere" .-> list
```
