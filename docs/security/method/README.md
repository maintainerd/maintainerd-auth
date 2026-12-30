# Audit method scripts

These are the scripts that built the CVE attack-class list behind the security
self-audit (see `../cve-method.md`). They are kept for reproducibility, not run
by CI. They expect a local clone of `CVEProject/cvelistV5` beside them.

- `idx.py` — index every published CVE into one record per CVE.
- `sel.py` — select the CVEs that name an identity product, library or our protocols.
- `cls.py` — group the selected CVEs into ~40 attack classes.
- `clean.py` — drop same-named-but-unrelated products.
- `catalogue.py` — the per-class control / verdict / evidence catalogue.
- `gen.py` — generate the feature pages and the overview from the catalogue.
