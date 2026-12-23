#!/bin/sh
# Makes documents/jat-migrate-<key>.tar.gz: old-laptop/home sent by a released
# jat, in a container named as the old laptop, so nothing of the operator's
# machine is in the manifest. Usage: make-bundle.sh <jat-linux-amd64>
set -eu
here=$(cd "$(dirname "$0")" && pwd)
jat=$(realpath "$1")
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
docker run --rm -i --network none --hostname larkmoor-lt-02 \
    -v "$jat:/usr/local/bin/jat:ro" -v "$here/home:/old:ro" -v "$out:/out" \
    debian:13 sh -eu <<'IN'
useradd -m -s /bin/bash robin
cd /home/robin
cat /old/bashrc.tail >> .bashrc
cp /old/.bash_aliases /old/.gitconfig /old/.gitconfig-museum .
mkdir -m 700 .ssh && cp /old/.ssh/config .ssh/config && chmod 600 .ssh/config
chown -R robin:robin /home/robin && chmod 777 /out
su robin -c 'jat init --profile debian --host larkmoor-lt-02 </dev/null && jat migrate send --transport file --all --out /tmp/b.tar.gz </dev/null && jat migrate inspect /tmp/b.tar.gz --files && cat /tmp/b.tar.gz > /out/b.tar.gz'
IN
key=$(tar -xzOf "$out/b.tar.gz" manifest.json | sed -n 's/.*"key": "\(.*\)".*/\1/p')
rm -f "$here"/../documents/jat-migrate-*.tar.gz
cp "$out/b.tar.gz" "$here/../documents/jat-migrate-$key.tar.gz"
echo "documents/jat-migrate-$key.tar.gz (name it in documents/README.md)"
