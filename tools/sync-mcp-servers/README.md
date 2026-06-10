# MCP Server Dependency Sync Tool

This tool generates `ServerJSON` metadata for MCP servers listed in tracking files, enabling automated synchronization with the MCP Registry database.

## Overview

The sync tool parses dependency tracking files in the `mcp-servers/` directory and converts them into valid `ServerJSON` objects that can be uploaded to the registry:

- **requirements.txt** → PyPI packages (registryType: `pypi`)
- **package.json** → npm packages (registryType: `npm`)
- **Dockerfile** → Docker images (registryType: `oci`)

## Usage

```bash
# From the repository root
go run ./tools/sync-mcp-servers/main.go \
  -dir ./mcp-servers \
  -output ./mcp-servers-generated.json
```

### Flags

- `-dir` (string): Directory containing tracking files (default: `./mcp-servers`)
- `-output` (string): Output file path for generated ServerJSON array (default: `mcp-servers-generated.json`)

## Input File Formats

### requirements.txt (PyPI)

```
# Comments are ignored, blank lines are skipped
qiskit-mcp-server==0.3.0
mcp-server-fetch==0.1.0
```

**Format:** `package-name==version`

### package.json (npm)

```json
{
  "name": "mcp-server-dependencies",
  "version": "1.0.0",
  "private": true,
  "dependencies": {
    "@modelcontextprotocol/server-fetch": "^1.0.0",
    "some-mcp-server": "2.3.4"
  }
}
```

Version specifiers (`^`, `~`) are normalized to clean versions.

### Dockerfile (Docker/OCI)

```dockerfile
# Comments are ignored
FROM ghcr.io/modelcontextprotocol/server-fetch:1.0.0
FROM docker.io/some-org/mcp-server:2.3.4
```

**Format:** `FROM image-reference:tag`

## Output

The tool generates a JSON array of `ServerJSON` objects:

```json
[
  {
    "$schema": "https://static.modelcontextprotocol.io/schemas/2025-12-11/server.schema.json",
    "name": "io.registry/pypi/qiskit-mcp-server",
    "description": "PyPI package: qiskit-mcp-server",
    "version": "0.3.0",
    "packages": [
      {
        "registryType": "pypi",
        "identifier": "qiskit-mcp-server",
        "version": "0.3.0",
        "runtimeHint": "uv",
        "transport": {
          "type": "stdio"
        }
      }
    ]
  }
]
```

## Naming Convention

Generated server names follow the pattern:

- **PyPI:** `io.registry/pypi/{normalized-package-name}`
- **npm:** `io.registry/npm/{package-name}`
- **Docker:** `io.registry/docker/{sanitized-image-ref}`

These names can be customized later in the registry database if more descriptive names are desired.

## Workflow

### Single-time sync (manual)

```bash
# Generate servers from current tracking files
go run ./tools/sync-mcp-servers/main.go -output servers.json

# Manually upload to registry
# (via API, importer, or database insert)
```

### Automated sync (GitHub Actions)

```yaml
# .github/workflows/sync-mcp-servers.yml
name: Sync MCP Servers to Registry
on:
  push:
    paths:
      - 'mcp-servers/package.json'
      - 'mcp-servers/requirements.txt'
      - 'mcp-servers/Dockerfile'

jobs:
  sync:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v4
      - name: Generate ServerJSON
        run: |
          go run ./tools/sync-mcp-servers/main.go \
            -output mcp-servers-generated.json
      - name: Upload to Registry
        env:
          REGISTRY_URL: http://localhost:8080
          REGISTRY_TOKEN: ${{ secrets.REGISTRY_TOKEN }}
        run: |
          # Call registry API to upsert servers from generated JSON
          curl -X POST $REGISTRY_URL/v0/servers \
            -H "Authorization: Bearer $REGISTRY_TOKEN" \
            -H "Content-Type: application/json" \
            -d @mcp-servers-generated.json
```

## Implementation Notes

- Each tracking file can specify multiple packages
- Packages are processed in arbitrary order (no ordering guarantees)
- Warnings are logged for unparseable lines but processing continues
- All generated servers use `stdio` transport (can be customized post-sync)
- Docker images must be pinned to specific tags for Dependabot to monitor them
