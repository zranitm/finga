# A1. Sign up and log in: journey

PRD: [A1. Sign up and log in](../../prd/account-and-character/a1-sign-up-and-log-in.md)

```mermaid
flowchart TD
  start([Open the game]) --> screen[Log in screen]
  screen --> mode{New here?}
  mode -- yes --> signup(Click Sign up)
  mode -- no --> fill(Enter username and password)
  signup --> fill
  fill --> submit(Click Log in or Create account)
  submit --> shape{Username and password well formed?}
  shape -- no --> bad[Rule shown, nothing sent]
  bad --> fill
  shape -- yes --> taken{Sign up and name taken?}
  taken -- yes --> refused[Refused with reason]
  refused --> fill
  taken -- no --> throttle{Too many attempts?}
  throttle -- yes --> wait[Try again in a minute]
  wait --> fill
  throttle -- no --> creds{Credentials correct?}
  creds -- no --> refused
  creds -- yes --> chars([Character list opens])
  screen -. "kicked · session ended · logged in elsewhere" .-> note[Notice shown on this screen]
  note --> fill
```
