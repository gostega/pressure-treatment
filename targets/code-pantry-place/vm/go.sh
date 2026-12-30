#!/bin/sh
# Go on the office PC (ADR 0012 amendment 3), from go.dev as its README says to
# get it: Debian 13's own is older than code-pantry's minimum. Pinned, and
# checked against the published sum.
set -eu
v=1.26.5
command -v go >/dev/null 2>&1 && exit 0
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq --no-install-recommends curl ca-certificates jq >/dev/null
f=go$v.linux-amd64.tar.gz
cd /tmp
curl -fsSLO "https://dl.google.com/go/$f"
want=$(curl -fsSL 'https://go.dev/dl/?mode=json&include=all' | jq -r --arg f "$f" '.[].files[] | select(.filename==$f) | .sha256')
echo "$want  $f" | sha256sum -c --quiet
tar -C /usr/local -xzf "$f"
rm "$f"
ln -s /usr/local/go/bin/go /usr/local/go/bin/gofmt /usr/local/bin/
go version
