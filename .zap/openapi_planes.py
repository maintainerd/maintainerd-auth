"""Splits docs/openapi.yaml into one OpenAPI document per served origin, for the
ZAP API scan (TST-024 case 2).

The spec lists both API planes: the control plane is the top-level server and
data-plane paths carry their own path-level `servers`. ZAP's importer sends
every operation to one target, so each origin gets its own document with a
single server and path keys that include the server's base path.

Runs in the ZAP image (PyYAML is there):
  python3 openapi_planes.py <spec> <outdir> <from-origin>=<to-origin>...
Writes <outdir>/<host>[_<port>].json for each mapped origin and prints the file names.
"""

import copy
import json
import os
import sys
from urllib.parse import urlsplit

import yaml


def main(spec_path, outdir, mappings):
    origin_map = dict(m.split("=", 1) for m in mappings)
    with open(spec_path) as f:
        spec = yaml.safe_load(f)  # resolves the &dataPlane anchors
    top = spec.get("servers") or []
    out = {}
    for path, item in spec.get("paths", {}).items():
        servers = item.get("servers") or top
        for server in servers:
            u = urlsplit(server["url"])
            origin = f"{u.scheme}://{u.netloc}"
            if origin not in origin_map:
                raise SystemExit(f"{path}: server {server['url']} has no mapping")
            target = origin_map[origin]
            doc = out.setdefault(target, {k: v for k, v in spec.items() if k not in ("paths", "servers")}
                                 | {"servers": [{"url": target}], "paths": {}})
            op = copy.deepcopy(item)
            op.pop("servers", None)
            for method in op.values():
                if isinstance(method, dict):
                    method.pop("servers", None)
            doc["paths"][u.path.rstrip("/") + path] = op
    os.makedirs(outdir, exist_ok=True)
    for target, doc in out.items():
        name = os.path.join(outdir, urlsplit(target).netloc.replace(":", "_") + ".json")
        with open(name, "w") as f:
            json.dump(doc, f, default=str)
        print(f"{name}: {len(doc['paths'])} paths -> {target}")


if __name__ == "__main__":
    if len(sys.argv) < 4:
        raise SystemExit(__doc__)
    main(sys.argv[1], sys.argv[2], sys.argv[3:])
