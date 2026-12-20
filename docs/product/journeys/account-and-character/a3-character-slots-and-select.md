# A3. Character slots and select: journey

PRD: [A3. Character slots and select](../../prd/account-and-character/a3-character-slots-and-select.md)

```mermaid
flowchart TD
  start([Log in]) --> load[List loads]
  load --> ok{List loaded?}
  ok -- no --> failed[Error shown]
  failed --> retry(Click Try again)
  retry --> load
  ok -- yes --> shown[Name, level, class per character]
  shown --> pick(Click Play on a character)
  pick --> enter([Enter the world])
  shown --> choose{Slots full?}
  choose -- yes --> limit[Create disabled, limit notice]
  choose -- no --> newchar(Create a character)
  newchar --> shown
  shown --> out(Click Log out)
  out --> gone([Back to log in])
```
