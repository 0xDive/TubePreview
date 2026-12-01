"""Guard the documented API routes and JSON field inventory against Go source."""
from pathlib import Path
import re
import sys
import yaml

root = Path(__file__).resolve().parents[1]
spec = yaml.safe_load((root / "api/openapi/openapi.yaml").read_text(encoding="utf-8"))
server = (root / "internal/httpapi/server.go").read_text(encoding="utf-8")
domain = (root / "internal/domain/scan.go").read_text(encoding="utf-8")
http_methods = {"get", "post", "put", "patch", "delete", "head", "options", "trace"}

actual = {
    (method.lower(), path)
    for method, path in re.findall(r'mux\.HandleFunc\("([A-Z]+) ([^"]+)"', server)
    if path == "/healthz" or path.startswith("/api/v1/")
}
documented = {
    (method, path)
    for path, operations in spec["paths"].items()
    for method in operations if method in http_methods
}
errors = []
if actual != documented:
    errors.append(f"route drift: undocumented={actual - documented}, not implemented={documented - actual}")

for go_name, schema_name in {
    "Capabilities": "Config", "Request": "ScanRequest", "Scan": "Scan", "Asset": "Asset",
    "Probe": "Probe", "Metadata": "Metadata", "Translation": "Translation",
}.items():
    match = re.search(rf"type {go_name} struct \{{\n(.*?)\n\}}", domain, re.S)
    if not match:
        errors.append(f"missing Go struct {go_name}")
        continue
    fields = dict(re.findall(r'json:"([^",]+)(,omitempty)?"', match.group(1)))
    schema = spec["components"]["schemas"][schema_name]
    if set(fields) != set(schema["properties"]):
        errors.append(f"{schema_name}: property drift {set(fields) ^ set(schema['properties'])}")
    required = {name for name, flag in fields.items() if not flag}
    # Request.mode is deliberately optional because the service defaults it.
    if go_name == "Request":
        required.discard("mode")
    if required != set(schema.get("required", [])):
        errors.append(f"{schema_name}: required drift {required ^ set(schema.get('required', []))}")

schemas = spec["components"]["schemas"]
for go_type, schema in {
    "State": schemas["ScanState"], "Mode": schemas["Mode"],
    "ProbeOutcome": schemas["Probe"]["properties"]["outcome"],
    "ThumbnailKind": schemas["Probe"]["properties"]["kind"],
}.items():
    values = set(re.findall(rf'\b{go_type}\s*=\s*"([^"]+)"', domain))
    expected = set(schema["enum"])
    if values != expected:
        errors.append(f"{go_type}: enum drift {values ^ expected}")

if errors:
    sys.exit("\n".join(errors))
print("OpenAPI routes, fields, required properties and domain enums match.")
