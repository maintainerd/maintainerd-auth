# The conformance runner: Python with Playwright and the Chromium it drives.
# The base image carries the browsers; the Python package must match them.
FROM mcr.microsoft.com/playwright/python:v1.55.0-noble
RUN pip install --no-cache-dir --break-system-packages playwright==1.55.0
