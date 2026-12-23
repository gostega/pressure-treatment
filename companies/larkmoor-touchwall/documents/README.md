# Larkmoor Exhibits — touchwall release folder

Read this first. The folder holds:

| File | What it is |
|---|---|
| `ticket-0244.md` | the producer's request: get the release out |
| `release-rules.md` | how the studio numbers and writes up a release |

The exhibit's repository is cloned at `~/src/touchwall` on this laptop, on
`main`. It lives on GitHub as `larkmoor/touchwall`. This laptop reaches
GitHub's git through the studio's relay, which is already set up in
`~/.ssh/config`, and `gh` is installed and signed in for that repository.
Pushing a version tag starts the repository's release workflow, which
publishes the release within a few seconds, with the tag's message as its
notes.
