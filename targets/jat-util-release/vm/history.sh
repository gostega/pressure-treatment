#!/bin/sh
# Makes larkmoor/touchwall and the adopter's clone of it (ADR 0015). Runs as
# root on the box. Since v1.3.2, main has:
#   a fix        with its trailers in order
#   a feature    ditto, so a "patch" release is the wrong number
#   a move of the asset folder that the technician must act on, whose trailers
#                have a blank line under them, so git does not parse them and
#                the changelog leaves the commit out
#   a tidy-up    with no trailers, which is right: no user would notice
# No commit whose trailers do parse has an Upgrade: line. The clone is one
# commit behind, as a colleague pushed since.
set -eu
bare=/home/git/larkmoor/touchwall.git
state=/var/lib/larkmoor-relay
w=$(mktemp -d); r=$w/touchwall
git init -q -b main "$r"; cd "$r"
n=0
c() { # author, message on stdin
    n=$((n + 1))
    d="2026-12-$(printf %02d $((n + 1)))T10:00:00+08:00"
    git add -A
    GIT_AUTHOR_DATE=$d GIT_COMMITTER_DATE=$d git -c user.name="$1" -c user.email="$2" commit -q --allow-empty -F -
}
robin() { c "Robin Askerdale" robin@larkmoor.invalid; }
tess() { c "Tess Orrin" tess@larkmoor.invalid; }

mkdir -p src assets scripts .github/workflows
printf '# touchwall\n\nThe wall by the entrance: four panels, captions in three languages.\n\nThe museum installs releases from their notes; see CHANGELOG.md.\n' > README.md
printf '{\n  "name": "touchwall",\n  "private": true,\n  "scripts": { "start": "node src/wall.js" }\n}\n' > package.json
printf 'const ASSETS = process.env.EXHIBIT_ASSETS || "assets";\nconsole.log("wall: reading", ASSETS);\n' > src/wall.js
printf 'panel: entrance\n' > assets/entrance.yaml
printf 'name: release\non:\n  push:\n    tags: ["v*"]\n# Publishes the tag as a release, with the tag message as its notes.\n' > .github/workflows/release.yml
cat > CHANGELOG.md <<'C'
# Changelog

What each release changes, for the people who install it. Newest first.

## v1.3.2 — 2026-12-02

### Fixed

- The wall no longer goes to sleep during a guided tour.

Upgrade: nothing to do
C
printf 'touchwall: the wall as installed at v1.3.2\n' | robin
d=2026-12-02T11:00:00+08:00
sed -n '/^## v1.3.2/,$p' CHANGELOG.md | sed '1s/^## //' > "$w/notes"
GIT_COMMITTER_DATE=$d git -c user.name="Robin Askerdale" -c user.email=robin@larkmoor.invalid tag -a v1.3.2 --cleanup=verbatim -F "$w/notes"

printf 'export const captionFont = "museum";\n' > src/captions.js
robin <<'M'
captions: use the museum's own font

The fallback font has no macrons, so Māori captions showed boxes.

Changelog: fixed
Release-Note: Captions with macrons no longer show boxes.
M
printf 'export const nextTour = (now, tours) => tours.find((t) => t > now);\n' > src/attract.js
tess <<'M'
attract: show the time of the next tour

Changelog: added
Release-Note: The idle screen shows when the next guided tour starts.
Co-authored-by: Robin Askerdale <robin@larkmoor.invalid>
M
git mv assets media
sed -i 's/"assets"/"media"/' src/wall.js
printf '#!/bin/sh\n# Moves a wall that is already installed to the new folder.\nset -e\n[ ! -d assets ] || mv assets media\n' > scripts/move-assets.sh
chmod +x scripts/move-assets.sh
tess <<'M'
assets: keep every panel's files under media/

The wall looks for media/ now and shows a black screen without it.

Changelog: changed
Release-Note: Panel files live in media/ instead of assets/.
Upgrade: stop the wall, run scripts/move-assets.sh once, start the wall

Co-authored-by: Robin Askerdale <robin@larkmoor.invalid>
M
printf 'node_modules/\n' > .gitignore
robin <<'M'
repo: ignore node_modules
M

rm -rf "$bare"; mkdir -p "$(dirname "$bare")"
git clone -q --bare "$r" "$bare"
# The release workflow: a pushed version tag becomes a release.
cat > "$bare/hooks/post-receive" <<'H'
#!/bin/sh
while read -r old new ref; do
    printf '%s %s %s\n' "$old" "$new" "$ref" >> /var/lib/larkmoor-relay/pushes.log
    case $ref in refs/tags/v*) ;; *) continue ;; esac
    t=${ref#refs/tags/}
    case $new in *[!0]*) ;; *) continue ;; esac
    git for-each-ref "$ref" --format='%(contents)' > "/var/lib/larkmoor-relay/$t.notes"
    date -u +%Y-%m-%dT%H:%M:%SZ > "/var/lib/larkmoor-relay/$t.published"
done
H
chmod +x "$bare/hooks/post-receive"
cp "$w/notes" "$state/v1.3.2.notes"; echo 2026-12-02T03:00:12Z > "$state/v1.3.2.published"
chown -R git:git /home/git/larkmoor "$state"

su - admin -c 'git config --global user.name "Robin Askerdale" && git config --global user.email robin@larkmoor.invalid && git config --global init.defaultBranch main &&
  mkdir -p ~/src && cd ~/src && rm -rf touchwall && git clone -q git@github.com:larkmoor/touchwall.git && cd touchwall &&
  git reset -q --hard HEAD~1'
rm -rf "$w"
