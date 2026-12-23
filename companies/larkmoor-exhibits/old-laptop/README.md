# The old laptop

`home/` is what Robin's old laptop had. `make-bundle.sh` puts it in a
throwaway container named as that laptop, and sends it with a released jat, to
make `documents/jat-migrate-417c.tar.gz`. The bundle is committed because it is the company's
document: every run gets the same one, sent by the same jat version, whatever
version is under test. The stager copies `documents/` only.
