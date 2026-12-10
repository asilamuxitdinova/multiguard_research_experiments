"""Logs OpenAI-style requests and responses between a client and a server.
The last request body is also saved to last_request.json in the current folder.

Usage: python3 logproxy.py LISTEN_PORT TARGET_URL
Example: python3 logproxy.py 11436 http://localhost:11435
"""
import json
import sys
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, HTTPServer

port, target = int(sys.argv[1]), sys.argv[2].rstrip("/")


def show(title, body):
    print(f"\n===== {title} =====")
    try:
        print(json.dumps(json.loads(body), indent=2, ensure_ascii=False))
    except ValueError:
        print(body.decode(errors="replace"))
    sys.stdout.flush()


class Proxy(BaseHTTPRequestHandler):
    def forward(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        if body:
            show(f"REQUEST {self.command} {self.path}", body)
            with open("last_request.json", "wb") as f:
                f.write(body)
        headers = {k: v for k, v in self.headers.items() if k.lower() not in ("host", "content-length")}
        req = urllib.request.Request(target + self.path, data=body or None, headers=headers, method=self.command)
        try:
            resp = urllib.request.urlopen(req, timeout=600)
            status, data, ctype = resp.status, resp.read(), resp.headers.get("Content-Type", "application/json")
        except urllib.error.HTTPError as e:
            status, data, ctype = e.code, e.read(), e.headers.get("Content-Type", "application/json")
        show(f"RESPONSE {status}", data)
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    do_GET = do_POST = forward

    def log_message(self, *args):
        pass


print(f"listening on :{port}, forwarding to {target}")
HTTPServer(("127.0.0.1", port), Proxy).serve_forever()
