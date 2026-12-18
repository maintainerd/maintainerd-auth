# The conformance runner: Python with Playwright and the Chromium it drives.
# Pinned by digest. The base image ships the browsers (chromium-1187, i.e.
# Playwright 1.55.0) but NO Python Playwright package, in any interpreter, and
# no /ms-playwright-agent virtualenv. So Playwright is installed, hash-locked at
# the version matching those browsers, into /opt/runner-venv, whose python
# docker-compose.yml runs. The base image has no python3-venv (ensurepip), hence
# --without-pip and pip's --python. The import below fails the build, not the
# nightly, if a later digest or pin moves Playwright away from its browsers.
FROM mcr.microsoft.com/playwright/python:v1.55.0-noble@sha256:640d578aae63cfb632461d1b0aecb01414e4e020864ac3dd45a868dc0eff3078
COPY runner-requirements.txt /tmp/runner-requirements.txt
RUN python3 -m venv --without-pip /opt/runner-venv \
 && python3 -m pip --python /opt/runner-venv/bin/python install --no-cache-dir --require-hashes -r /tmp/runner-requirements.txt \
 && rm /tmp/runner-requirements.txt
RUN /opt/runner-venv/bin/python -I -c "import playwright.sync_api"
