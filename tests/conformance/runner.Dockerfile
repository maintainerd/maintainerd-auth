# The conformance runner: Python with Playwright and the Chromium it drives.
# Pinned by digest. The image ships Playwright (matching its browsers) in its
# own virtualenv, /ms-playwright-agent/venv, which docker-compose.yml runs, so
# nothing is pip-installed here.
FROM mcr.microsoft.com/playwright/python:v1.55.0-noble@sha256:640d578aae63cfb632461d1b0aecb01414e4e020864ac3dd45a868dc0eff3078
