"""Local text-to-image and image-to-image for this machine.

The GPU is an 8GB RTX 5070 Laptop. Qwen-Image-2.1 is the newest open model
that both draws from text and edits from one reference at that size. Weights
stay on disk under HF_HOME. The process listens only on 127.0.0.1.
"""

from __future__ import annotations

import base64
import io
import json
import os
import threading
import traceback
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HOST = "127.0.0.1"
PORT = int(os.environ.get("ORAFO_LOCAL_IMAGE_PORT", "18795"))
MODEL_ID = os.environ.get("ORAFO_LOCAL_IMAGE_WEIGHTS", "Qwen/Qwen-Image-2.1-Turbo")
TOKEN = os.environ.get("ORAFO_LOCAL_IMAGE_API_KEY", "local-dev")

state = {"pipe": None, "edit": None, "error": "", "ready": False}
lock = threading.Lock()


def load_model() -> None:
    log_path = os.path.join(os.environ.get("HF_HOME", "."), "qwen-image-load.log")
    try:
        import torch
        from diffusers import QwenImage21Pipeline

        dtype = torch.bfloat16 if torch.cuda.is_available() and torch.cuda.is_bf16_supported() else torch.float16
        # The text encoder alone is about 16GB, so it cannot sit on the 8GB GPU.
        # Sequential offload keeps one layer on the device.
        pipe = QwenImage21Pipeline.from_pretrained(MODEL_ID, dtype=dtype, low_cpu_mem_usage=True)
        if torch.cuda.is_available():
            pipe.enable_sequential_cpu_offload()
        else:
            pipe.to("cpu")
        state["pipe"] = pipe
        state["ready"] = True
        state["error"] = ""
    except Exception:
        state["error"] = traceback.format_exc()
        state["ready"] = False
        try:
            with open(log_path, "w", encoding="utf-8") as handle:
                handle.write(state["error"])
        except OSError:
            pass


def parse_size(raw: str) -> tuple[int, int]:
    # Activations at the project's larger ratios do not fit this 8GB card.
    # Keep the requested aspect and cap the long side at 1024.
    if not raw or "x" not in raw:
        return 1024, 1024
    width, height = (int(part) for part in raw.lower().split("x", 1))
    long_side = max(width, height, 1)
    scale = min(1.0, 1024 / long_side)
    width = max(512, int(width * scale) // 16 * 16)
    height = max(512, int(height * scale) // 16 * 16)
    return width, height


def image_bytes(value: str) -> bytes:
    if value.startswith("data:"):
        value = value.split(",", 1)[1]
    return base64.b64decode(value)


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt: str, *args) -> None:
        return

    def _json(self, status: int, payload: dict) -> None:
        raw = json.dumps(payload).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self) -> None:
        if self.path != "/health":
            self._json(404, {"error": {"message": "not found", "code": "not_found"}})
            return
        detail = state["error"].strip().splitlines()[-1] if state["error"] else ""
        self._json(200, {"ready": state["ready"], "model": MODEL_ID, "error": bool(state["error"]), "detail": detail[:300]})

    def do_POST(self) -> None:
        if self.path.rstrip("/") != "/v1/images/generations":
            self._json(404, {"error": {"message": "not found", "code": "not_found"}})
            return
        if self.headers.get("Authorization", "") != f"Bearer {TOKEN}":
            self._json(401, {"error": {"message": "unauthorized", "code": "unauthorized"}})
            return
        if not state["ready"] or state["pipe"] is None:
            self._json(409, {"error": {"message": "local image model is still loading", "code": "model_not_ready"}})
            return
        length = int(self.headers.get("Content-Length", "0"))
        if length < 1 or length > 20 * 1024 * 1024:
            self._json(400, {"error": {"message": "invalid body", "code": "invalid_body"}})
            return
        try:
            body = json.loads(self.rfile.read(length))
            prompt = str(body.get("prompt") or "").strip()
            if not prompt:
                raise ValueError("prompt")
            width, height = parse_size(str(body.get("size") or ""))
            source = body.get("image")
            with lock:
                kwargs = {"prompt": prompt, "width": width, "height": height, "use_kv_cache": True}
                if source:
                    from PIL import Image

                    raw = source[0] if isinstance(source, list) else source
                    kwargs["image"] = Image.open(io.BytesIO(image_bytes(str(raw)))).convert("RGB")
                result = state["pipe"](**kwargs)
            image = result.images[0]
            output = io.BytesIO()
            image.save(output, format="PNG")
            self._json(200, {"data": [{"b64_json": base64.b64encode(output.getvalue()).decode("ascii")}]})
        except Exception:
            traceback.print_exc()
            self._json(400, {"error": {"message": "local image request failed", "code": "generation_failed"}})


def main() -> None:
    threading.Thread(target=load_model, daemon=True).start()
    server = ThreadingHTTPServer((HOST, PORT), Handler)
    print(f"local image listening on http://{HOST}:{PORT} model={MODEL_ID}", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
