# A2. Create a character: journey

PRD: [A2. Create a character](../../prd/account-and-character/a2-create-a-character.md)

```mermaid
flowchart TD
  start([Character list]) --> slots{Slots left?}
  slots -- no --> full[Create disabled, limit notice]
  full --> list([Pick an existing character])
  slots -- yes --> name(Type a name)
  name --> create(Click Create)
  create --> shape{Name well formed?}
  shape -- no --> rule[Rule shown, nothing sent]
  rule --> name
  shape -- yes --> unique{Name unique?}
  unique -- no --> taken[Refused, name taken]
  taken --> name
  unique -- yes --> made[Level 1 Beginner added to list]
  made --> play(Click Play)
  play --> town([Enter world in starting town])
```
