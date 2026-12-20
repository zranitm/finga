# E5. Combat channel: journey

PRD: [E5. Combat channel](../../prd/social/e5-combat-channel.md)

## Following what I earn

```mermaid
flowchart TD
  start([In the world, chat open]) --> tab{Which tab?}
  tab -- General --> general[Map and party lines]
  tab -- Party --> partylines[Party lines only]
  tab -- Combat --> combat[Combat lines]
  fight(Fight and loot) --> earn[New line added at once]
  earn --> combat
  earn -. "new combat line" .-> stay([Open tab stays as it is])
  combat --> type(Type a line)
  type --> prefix{Starts with p slash?}
  prefix -- yes --> toparty[Sent to the party]
  prefix -- no --> tomap[Sent to the map]
  general --> type
  partylines --> type2(Type a line)
  type2 --> toparty
  combat -. "log out" .-> gone([Lines are gone])
```
