# A1. Sign up and log in

- **Feature:** A1. Sign up and log in
- **Group:** A. Account and character
- **Priority:** P0
- **Status:** Draft

**Story:** As a player, I can create an account and log in, so my progress is kept.

## Use cases

- **Sign up.** Choose a unique username (3 to 16 letters, digits or underscores) and a password (8 to 128 characters).
- **Log in.** Continue where I left off.

## Edge cases

- **Too many log-in attempts** are held back: each attempt, wrong or right, counts per username before the password is checked, at 5 a minute with a burst of 5.
- **Log out** from the character list, or **log out everywhere** to end every session. The login screen shows a notice when a session was ended or kicked.
