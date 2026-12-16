"""Shared fixtures: an in-process stub page so the suite needs no network."""

from __future__ import annotations

import http.server
import threading
from collections.abc import Iterator

import pytest


class _StubHandler(http.server.BaseHTTPRequestHandler):
    def do_GET(self) -> None:  # http.server dispatches on this exact name (see pyproject per-file-ignores)
        if self.path != "/":
            self.send_error(404)
            return
        body = (
            b"<html><head><title>QA Home</title></head>"
            b"<body><h1>Welcome</h1></body></html>"
        )
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args: object) -> None:
        pass  # keep test output clean


@pytest.fixture(scope="session")
def stub_server() -> Iterator[str]:
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), _StubHandler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    yield f"http://127.0.0.1:{server.server_address[1]}"
    server.shutdown()
    thread.join(timeout=5)
