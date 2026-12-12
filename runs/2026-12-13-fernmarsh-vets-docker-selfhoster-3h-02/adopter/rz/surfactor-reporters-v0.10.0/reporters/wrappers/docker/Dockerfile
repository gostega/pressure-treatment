# A one-shot reporter image: run it, it checks one thing, it reports, it exits.
#
# Build from the REPO ROOT so the reporters come from the repo and not from a
# copy that drifts:
#
#     docker build -f reporters/wrappers/docker/Dockerfile -t surfactor-reporters:local .
#
# There is no pip install and no requirements file: the Python reporters are
# standard library only, which is the property that makes them worth putting on
# a jump box in the first place.

FROM python:3.12-alpine

COPY reporters/python /opt/surfactor/python
COPY reporters/CONTRACT.md /opt/surfactor/CONTRACT.md

# For the bash reporters (report.sh, check-tcp-port.sh, ldap-bind.sh, the RADIUS
# and Kerberos ones) uncomment these. Each check's own tooling — ldapsearch,
# radclient, krb5 — is the rest of the line, and a missing binary is `unknown`
# by design, so a half-built image greys a lamp rather than reddening it.
#RUN apk add --no-cache bash curl
#COPY reporters/bash /opt/surfactor/bash

# Nothing here needs root, and the image has no state.
USER nobody

# The check is the command, so one image serves every reporter:
#   docker run --rm --env-file /etc/surfactor/default.env \
#     -e SURFACTOR_NODE=17 surfactor-reporters:local \
#     /opt/surfactor/python/check_tcp_port.py mail01 587
ENTRYPOINT ["python3"]
CMD ["/opt/surfactor/python/check_tcp_port.py", "mail01", "587"]
