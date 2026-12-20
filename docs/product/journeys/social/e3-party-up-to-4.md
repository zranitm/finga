# E3. Party (up to 4): journey

PRD: [E3. Party (up to 4)](../../prd/social/e3-party-up-to-4.md)

## Forming a party and hunting

```mermaid
flowchart TD
  start([Two players on one map]) --> open(Open Party, Nearby list)
  open --> ask(Click Invite)
  ask --> full{Party full?}
  full -- yes --> refused[Invite refused]
  full -- no --> invite[Invite shown, 30 s]
  invite --> answer{Accepted in time?}
  answer -- no --> lapsed([Invite ends])
  answer -- yes --> formed[Party formed, members listed]
  formed --> hunt(Kill a mob together)
  hunt --> exp[EXP shared on the map]
  exp --> alive{Next in turn alive on map?}
  alive -- no --> skipped[Turn goes to next member]
  alive -- yes --> pouch[Pouch goes to that member]
  skipped --> pouch
  pouch --> log[Combat tab names who took what]
  log --> hunt
```

## Managing and leaving

```mermaid
flowchart TD
  party([In a party]) --> chat(Chat with the party)
  chat --> shown[Line to every member]
  party --> lead{Player leads?}
  lead -- yes --> manage(Kick or promote a member)
  manage --> changed[Party list updates for all]
  lead -- no --> leave(Leave party)
  manage --> leave
  leave --> left[Member removed]
  left --> any{Anyone left in party?}
  any -- yes --> stays([Party goes on])
  any -- no --> disbanded([Party disbands])
  party -. "change map · change channel" .-> together([Party stays together])
```
