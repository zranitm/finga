# H2. Task quests: journey

PRD: [H2. Task quests](../../prd/npcs-and-quests/h2-task-quests.md)

## Taking a quest and hunting

```mermaid
flowchart TD
  start([Talk to a quest NPC]) --> offer[Dialog lists quests and rewards]
  offer --> met{Conditions met?}
  met -- no --> unmet[Shows what is missing]
  met -- yes --> taken{Quest already finished?}
  taken -- yes, one-time --> done1[Shown as Done]
  taken -- no --> many{20 quests active?}
  many -- yes --> refused[Accept refused]
  many -- no --> accept(Click Accept)
  accept --> active[Quest in the log]
  active --> hunt(Hunt and collect)
  hunt --> step[Progress counts, combat tab line]
  step --> ready{Every objective done?}
  ready -- no --> hunt
  ready -- yes --> readyline[Ready line, marker over NPC]
```

## Quest log and handing in

```mermaid
flowchart TD
  log(Open the quest log) --> list[Active quests with progress]
  list --> abandon(Click Abandon and confirm)
  abandon --> dropped[Progress lost, quest leaves list]
  ready([Quest ready]) --> npc(Talk to the named NPC)
  npc --> handin(Click Hand in)
  handin --> fits{Reward items fit?}
  fits -- no --> refused[Hand-in refused, nothing taken]
  fits -- yes --> paid[Items taken, rewards arrive]
  paid --> repeat{Repeatable quest?}
  repeat -- yes --> again([Can be taken again])
  repeat -- no --> kept([Finished quest kept])
  list -. "map change · death · logout" .-> keeps([Progress is kept])
```
