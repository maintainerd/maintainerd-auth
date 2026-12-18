# The conformance runner: Python with Playwright and the Chromium it drives.
# Pinned by digest. The image ships Playwright (matching its browsers) in the
# system Python, which docker-compose.yml runs, so nothing is pip-installed
# here. It has no /ms-playwright-agent virtualenv (the runner failed to start
# for that reason), and the import below fails the build, not the nightly, if
# a later digest moves Playwright again.
FROM mcr.microsoft.com/playwright/python:v1.55.0-noble@sha256:640d578aae63cfb632461d1b0aecb01414e4e020864ac3dd45a868dc0eff3078
RUN python3 -I -c "import playwright.sync_api"
