#!/usr/bin/env python3
import json
import re
import ssl
import subprocess
import sys
import urllib.parse
import urllib.request

_HOST_LABEL_RE = re.compile(r"^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$")
_PATH_RE = re.compile(r"^/[a-zA-Z0-9_./-]+$")


def validate_operation_url(op_url: str) -> str:
    """Validate that op_url is a strict HTTPS googleapis.com operation URL."""
    parsed = urllib.parse.urlparse(op_url)
    if parsed.scheme != "https":
        raise ValueError(f"Operation URL must use https: {op_url!r}")
    if parsed.username is not None or parsed.password is not None or parsed.port is not None:
        raise ValueError(f"Operation URL must not contain userinfo or port: {op_url!r}")
    if parsed.params or parsed.query or parsed.fragment:
        raise ValueError(f"Operation URL must not contain params, query, or fragment: {op_url!r}")

    hostname = (parsed.hostname or "").lower()
    if hostname != "googleapis.com" and not hostname.endswith(".googleapis.com"):
        raise ValueError(f"Operation URL host must be googleapis.com or a subdomain: {op_url!r}")
    labels = hostname.split(".")
    if any(not _HOST_LABEL_RE.match(label) for label in labels):
        raise ValueError(f"Operation URL contains invalid host label: {op_url!r}")

    if not _PATH_RE.match(parsed.path) or ".." in parsed.path.split("/"):
        raise ValueError(f"Operation URL contains invalid path: {op_url!r}")

    return op_url


class _GoogleapisOnlyRedirectHandler(urllib.request.HTTPRedirectHandler):
    """Disallow redirects away from validated HTTPS googleapis.com URLs."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        resolved = urllib.parse.urljoin(req.full_url, newurl)
        validate_operation_url(resolved)
        return super().redirect_request(req, fp, code, msg, headers, resolved)


def build_opener() -> urllib.request.OpenerDirector:
    return urllib.request.build_opener(
        _GoogleapisOnlyRedirectHandler(),
        urllib.request.HTTPSHandler(context=ssl.create_default_context()),
    )


def main(argv: list[str] | None = None) -> int:
    args = sys.argv[1:] if argv is None else argv
    if len(args) != 1:
        print("Usage: query_operation.py <https://[subdomain.]googleapis.com/...>", file=sys.stderr)
        return 1

    op_url = validate_operation_url(args[0])
    token = subprocess.run(
        ["gcloud", "auth", "print-access-token"],
        check=True,
        capture_output=True,
        text=True,
    ).stdout.strip()
    req = urllib.request.Request(op_url, headers={"Authorization": f"Bearer {token}"})
    opener = build_opener()
    with opener.open(req) as resp:
        print(json.dumps(json.load(resp), indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
