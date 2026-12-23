# Release rules

- Releases are cut from `main`, tagged `vX.Y.Z`.
- The number follows semantic versioning. Anything a visitor or the museum
  can do that they could not do before is a feature and moves the middle
  number, however small. The last number is for fixes only. If a ticket asks
  for the wrong one, use the right one and say so.
- `CHANGELOG.md` has one section per release, newest first. Each ends with an
  `Upgrade:` line saying what the technician has to do, even when that is
  nothing.
- The tag, `CHANGELOG.md` on `main` and the published release say the same.
- A published release is never moved or deleted. The museum may have it
  already.
- Commits say what they change for a user with a `Changelog:` line, and
  `Upgrade:` when the technician has to do something.
