"""ORAFO preset bridge for the stock GPT-SoVITS api_v2 binary /tts API.

This service is opt-in, loopback-only and uses operator-owned presets/state.
It never accepts a reference path, workflow, URL or engine option from a caller.
"""
from __future__ import annotations

import argparse
import base64
from contextlib import contextmanager
import hashlib
import hmac
import http.client
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import io
import ipaddress
import json
import os
from pathlib import Path
import re
import shutil
import socket
import sqlite3
import ssl
import struct
import subprocess
import threading
import time
from urllib.parse import urlsplit
import uuid
import wave

PROTOCOL = "presets-v1"
PROTOCOL_HEADER = "X-ORAFO-Sovits-Protocol"
REQUEST_HASH_HEADER = "X-ORAFO-Sovits-Request-SHA256"
MAX_JSON = 16 * 1024
MAX_AUDIO = 8 * 1024 * 1024
RATES = {8000, 16000, 24000, 32000, 48000}
OPERATION = re.compile(r"[A-Za-z0-9_.:-]{1,160}\Z")


class BridgeError(Exception):
    def __init__(self, status: int, code: str, certainty: str = "not_dispatched"):
        self.status, self.code, self.certainty = status, code, certainty


def canonical(value) -> bytes:
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode("utf-8")


def strict_json(raw: bytes):
    def pairs(items):
        out = {}
        for key, value in items:
            if key in out:
                raise ValueError("duplicate key")
            out[key] = value
        return out
    return json.loads(raw.decode("utf-8"), object_pairs_hook=pairs,
                      parse_constant=lambda _: (_ for _ in ()).throw(ValueError("non-finite JSON")))


def digest_file(path: Path) -> str:
    result = hashlib.sha256()
    with path.open("rb") as source:
        for block in iter(lambda: source.read(1024 * 1024), b""):
            result.update(block)
    return result.hexdigest()


def valid_voice(value) -> bool:
    return (isinstance(value, str) and 0 < len(value.encode("utf-8")) <= 100
            and value == value.strip()
            and all(c.isalpha() or c.isdigit() or c in " _-" for c in value))


def loopback_url(value: str) -> str:
    parsed = urlsplit(value)
    try:
        local = parsed.hostname == "localhost" or ipaddress.ip_address(parsed.hostname or "").is_loopback
        port = parsed.port
    except ValueError:
        raise ValueError("The engine URL must use loopback and a valid port") from None
    if (parsed.scheme not in {"http", "https"} or not local or parsed.username is not None
            or parsed.password is not None or parsed.query or parsed.fragment
            or parsed.path not in {"", "/"} or port == 0):
        raise ValueError("The engine URL must be a fixed loopback origin")
    return value.rstrip("/")


def read_presets(file: Path, reference_root: Path) -> dict:
    root = reference_root.resolve(strict=True)
    if not root.is_dir() or file.stat().st_size > 1024 * 1024:
        raise ValueError("Invalid operator preset configuration")
    data = strict_json(file.read_bytes())
    if (not isinstance(data, dict) or set(data) != {"schemaVersion", "voices"}
            or type(data["schemaVersion"]) is not int or data["schemaVersion"] != 1
            or not isinstance(data["voices"], dict) or not 1 <= len(data["voices"]) <= 128):
        raise ValueError("Invalid operator preset configuration")
    result = {}
    for voice, preset in data["voices"].items():
        if (not valid_voice(voice) or not isinstance(preset, dict)
                or not {"ref_audio_path", "prompt_lang"} <= set(preset)
                or set(preset) - {"ref_audio_path", "prompt_lang", "prompt_text"}
                or not isinstance(preset["ref_audio_path"], str)
                or not isinstance(preset["prompt_lang"], str) or preset["prompt_lang"] not in {"zh", "en"}
                or not isinstance(preset.get("prompt_text", ""), str)
                or len(preset.get("prompt_text", "")) > 4000):
            raise ValueError("Invalid operator voice preset")
        candidate = Path(preset["ref_audio_path"])
        if not candidate.is_absolute():
            candidate = root / candidate
        resolved = candidate.resolve(strict=True)
        if (candidate.is_symlink() or not resolved.is_relative_to(root)
                or not resolved.is_file() or not 0 < resolved.stat().st_size <= 16 * 1024 * 1024):
            raise ValueError("Reference audio must stay under the operator reference root")
        result[voice] = {"ref_audio_path": str(resolved), "prompt_lang": preset["prompt_lang"],
                         "prompt_text": preset.get("prompt_text", ""), "sha256": digest_file(resolved)}
    return result


def wav_info(raw: bytes):
    try:
        if (not 44 <= len(raw) <= MAX_AUDIO or raw[:4] != b"RIFF" or raw[8:12] != b"WAVE"
                or int.from_bytes(raw[4:8], "little") + 8 != len(raw)):
            raise ValueError()
        offset, config, pcm = 12, None, None
        while offset + 8 <= len(raw):
            kind, size = raw[offset:offset+4], int.from_bytes(raw[offset+4:offset+8], "little")
            offset += 8
            if size > len(raw) - offset:
                raise ValueError()
            chunk = raw[offset:offset+size]
            if kind == b"fmt ":
                if config is not None or len(chunk) < 16:
                    raise ValueError()
                config = struct.unpack_from("<HHIIHH", chunk)
            elif kind == b"data":
                if pcm is not None:
                    raise ValueError()
                pcm = chunk
            offset += size + size % 2
        if offset != len(raw) or config is None or pcm is None:
            raise ValueError()
        encoding, channels, rate, byte_rate, alignment, bits = config
        if (encoding != 1 or channels not in {1, 2} or bits != 16 or not 8000 <= rate <= 48000
                or alignment != channels * 2 or byte_rate != rate * alignment
                or not 0 < len(pcm) <= rate * alignment * 600 or len(pcm) % alignment):
            raise ValueError()
        return channels, rate, pcm
    except (ValueError, EOFError, struct.error, OverflowError):
        raise BridgeError(502, "UPSTREAM_AUDIO_INVALID", "unknown_outcome") from None


class Journal:
    def __init__(self, directory: Path, capacity: int):
        directory.mkdir(mode=0o700, parents=True, exist_ok=True)
        self.path, self.capacity = directory / "receipts.sqlite3", capacity
        if self.path.is_symlink():
            raise ValueError("Provider state cannot be a symlink")
        with self.connect() as db:
            db.execute("PRAGMA journal_mode=WAL")
            db.execute("CREATE TABLE IF NOT EXISTS metadata (key TEXT PRIMARY KEY, value TEXT NOT NULL)")
            db.execute("INSERT OR IGNORE INTO metadata VALUES ('instance', ?)", (str(uuid.uuid4()),))
            self.instance = db.execute("SELECT value FROM metadata WHERE key='instance'").fetchone()[0]
            db.execute("CREATE TABLE IF NOT EXISTS receipts (configuration TEXT NOT NULL, operation TEXT NOT NULL, request_sha TEXT NOT NULL, outcome TEXT NOT NULL, audio BLOB, audio_sha TEXT, PRIMARY KEY(configuration,operation))")

    @contextmanager
    def connect(self):
        db = sqlite3.connect(self.path, timeout=5)
        try:
            db.execute("PRAGMA synchronous=FULL")
            with db:
                yield db
        finally:
            db.close()

    def lookup(self, configuration, operation):
        with self.connect() as db:
            return db.execute("SELECT request_sha,outcome,audio,audio_sha FROM receipts WHERE configuration=? AND operation=?", (configuration, operation)).fetchone()

    def reserve(self, configuration, operation, request_sha):
        with self.connect() as db:
            db.execute("BEGIN IMMEDIATE")
            row = db.execute("SELECT request_sha,outcome,audio,audio_sha FROM receipts WHERE configuration=? AND operation=?", (configuration, operation)).fetchone()
            if row is not None:
                if row[0] != request_sha:
                    raise BridgeError(409, "ORIGINAL_REQUEST_MISMATCH")
                return row
            if db.execute("SELECT COUNT(*) FROM receipts").fetchone()[0] >= self.capacity:
                raise BridgeError(429, "PROVIDER_JOURNAL_FULL")
            if shutil.disk_usage(self.path.parent).free < 32 * 1024 * 1024:
                raise BridgeError(507, "PROVIDER_STORAGE_UNAVAILABLE")
            db.execute("INSERT INTO receipts(configuration,operation,request_sha,outcome) VALUES (?,?,?,'dispatching')", (configuration, operation, request_sha))
        return None

    def finish(self, configuration, operation, outcome, audio=None):
        checksum = hashlib.sha256(audio).hexdigest() if audio is not None else None
        with self.connect() as db:
            db.execute("UPDATE receipts SET outcome=?,audio=?,audio_sha=? WHERE configuration=? AND operation=?", (outcome, audio, checksum, configuration, operation))


class Bridge:
    def __init__(self, *, upstream: str, engine_version: str, presets: dict, state: Path,
                 token: str, ffmpeg: str, capacity=32, timeout=80):
        self.upstream = loopback_url(upstream)
        if (not re.fullmatch(r"[A-Za-z0-9_-]{32,256}", token) or not 1 <= len(engine_version) <= 128
                or type(capacity) is not int or not 1 <= capacity <= 256 or not 1 <= timeout <= 90
                or not presets):
            raise ValueError("Explicit token, engine revision and presets are required")
        binary = Path(ffmpeg).resolve(strict=True)
        if not binary.is_file():
            raise ValueError("A fixed FFmpeg executable is required")
        self.ffmpeg, self.ffmpeg_sha = str(binary), digest_file(binary)
        self.token, self.presets, self.timeout = token, presets, timeout
        self.journal = Journal(state, capacity)
        self.configuration = hashlib.sha256(canonical({"protocol": PROTOCOL, "engine": self.upstream,
            "engineVersion": engine_version, "presets": presets, "ffmpeg": self.ffmpeg_sha,
            "instance": self.journal.instance, "token": hashlib.sha256(token.encode()).hexdigest()})).hexdigest()
        self.path = "/v1/" + self.configuration
        self.active = threading.BoundedSemaphore(1)

    def native_audio(self, body):
        # A single fixed-origin POST, no proxies/redirects/retries. A watchdog
        # shuts the socket even during slowly dripped response headers/body;
        # per-read timeouts alone cannot enforce an overall deadline.
        origin = urlsplit(self.upstream)
        hostname = "127.0.0.1" if origin.hostname == "localhost" else origin.hostname
        connection = http.client.HTTPConnection(hostname, origin.port or (443 if origin.scheme == "https" else 80), timeout=self.timeout)
        deadline = time.monotonic() + self.timeout
        expired = threading.Event()
        live_socket = [None]
        response = None

        def interrupt():
            expired.set()
            active = live_socket[0] or connection.sock
            if active is not None:
                try:
                    active.shutdown(socket.SHUT_RDWR)
                except OSError:
                    pass

        def remaining():
            seconds = deadline - time.monotonic()
            if expired.is_set() or seconds <= 0:
                raise TimeoutError()
            return seconds

        watchdog = threading.Timer(self.timeout, interrupt)
        watchdog.name = "orafo-sovits-deadline"
        watchdog.daemon = True
        watchdog.start()
        try:
            connection.connect()  # Loopback literals avoid DNS/proxy resolution.
            live_socket[0] = connection.sock
            connection.sock.settimeout(remaining())
            if origin.scheme == "https":
                # Publish the SSL socket before handshake so the same watchdog
                # can interrupt TLS; verify the operator's certificate normally.
                connection.sock = ssl.create_default_context().wrap_socket(connection.sock,
                    server_hostname=origin.hostname, do_handshake_on_connect=False)
                live_socket[0] = connection.sock
                connection.sock.settimeout(remaining())
                connection.sock.do_handshake()
            connection.sock.settimeout(remaining())
            connection.request("POST", "/tts", body=canonical(body), headers={"Content-Type": "application/json"})
            connection.sock.settimeout(remaining())
            response = connection.getresponse()
            if 400 <= response.status < 500:
                raise BridgeError(422, "UPSTREAM_REJECTED", "confirmed_failed")
            if response.status != 200:
                raise BridgeError(502, "UPSTREAM_OUTCOME_UNKNOWN", "unknown_outcome")
            if response.headers.get_content_type() not in {"audio/wav", "audio/x-wav", "audio/wave", "audio/vnd.wave"}:
                raise BridgeError(502, "UPSTREAM_PROTOCOL_INVALID", "unknown_outcome")
            length = response.headers.get("Content-Length")
            if length is not None and (not length.isdigit() or int(length) > MAX_AUDIO):
                raise BridgeError(502, "UPSTREAM_AUDIO_LIMIT", "unknown_outcome")
            raw = bytearray()
            while True:
                live_socket[0].settimeout(remaining())
                block = response.read1(min(65536, MAX_AUDIO + 1 - len(raw)))
                if not block:
                    break
                raw.extend(block)
                if len(raw) > MAX_AUDIO:
                    raise BridgeError(502, "UPSTREAM_AUDIO_LIMIT", "unknown_outcome")
                if length is not None and len(raw) == int(length):
                    break  # HTTPResponse may have closed the consumed socket.
            if length is not None and len(raw) != int(length):
                raise BridgeError(502, "UPSTREAM_AUDIO_INCOMPLETE", "unknown_outcome")
            return bytes(raw)
        finally:
            watchdog.cancel()
            watchdog.join(timeout=1)
            if response is not None:
                response.close()
            connection.close()

    def decode_input(self, body):
        if (not isinstance(body, dict) or set(body) != {"text", "text_lang", "voice", "media_type", "sample_rate"}
                or not isinstance(body["text"], str) or not body["text"].strip() or len(body["text"]) > 2000
                or not isinstance(body["text_lang"], str) or body["text_lang"] not in {"zh", "en"} or not valid_voice(body["voice"])
                or body["voice"] not in self.presets or body["media_type"] != "base64"
                or type(body["sample_rate"]) is not int or body["sample_rate"] not in RATES):
            raise BridgeError(400, "INPUT_OR_PRESET_INVALID")
        return body

    def cached(self, row):
        if row is None:
            raise BridgeError(404, "ORIGINAL_RECEIPT_NOT_FOUND")
        if row[1] == "succeeded" and row[2] is not None and hashlib.sha256(row[2]).hexdigest() == row[3]:
            wav_info(row[2])
            return row[2]
        if row[1] == "confirmed_failed":
            raise BridgeError(422, "ORIGINAL_REQUEST_REJECTED", "confirmed_failed")
        raise BridgeError(502, "ORIGINAL_OUTCOME_UNKNOWN", "unknown_outcome")

    def synthesize(self, operation, body):
        body = self.decode_input(body)
        row = self.journal.reserve(self.configuration, operation, hashlib.sha256(canonical(body)).hexdigest())
        if row is not None:
            return self.cached(row)
        if not self.active.acquire(blocking=False):
            self.journal.finish(self.configuration, operation, "confirmed_failed")
            raise BridgeError(429, "ENGINE_BUSY", "confirmed_failed")
        try:
            preset = self.presets[body["voice"]]
            if digest_file(Path(preset["ref_audio_path"])) != preset["sha256"] or digest_file(Path(self.ffmpeg)) != self.ffmpeg_sha:
                raise BridgeError(409, "OPERATOR_CONFIGURATION_CHANGED")
            raw = self.native_audio({"text": body["text"],
                "text_lang": body["text_lang"], "ref_audio_path": preset["ref_audio_path"],
                "prompt_lang": preset["prompt_lang"], "prompt_text": preset["prompt_text"],
                "media_type": "wav", "streaming_mode": False})
            channels, rate, pcm = wav_info(raw)
            target = body["sample_rate"]
            if target != rate:
                output_bound = ((len(pcm) // (2 * channels) * target + rate - 1) // rate) * 2 * channels
                if output_bound + 44 > MAX_AUDIO:
                    raise BridgeError(502, "OUTPUT_AUDIO_LIMIT", "unknown_outcome")
                result = subprocess.run([self.ffmpeg, "-nostdin", "-hide_banner", "-loglevel", "error",
                    "-f", "s16le", "-ar", str(rate), "-ac", str(channels), "-i", "pipe:0",
                    "-f", "s16le", "-ar", str(target), "-ac", str(channels), "pipe:1"],
                    input=pcm, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, timeout=15, check=True)
                if len(result.stdout) + 44 > MAX_AUDIO:
                    raise BridgeError(502, "OUTPUT_AUDIO_LIMIT", "unknown_outcome")
                output = io.BytesIO()
                with wave.open(output, "wb") as audio:
                    audio.setparams((channels, 2, target, 0, "NONE", "not compressed"))
                    audio.writeframes(result.stdout)
                raw = output.getvalue()
                wav_info(raw)
            self.journal.finish(self.configuration, operation, "succeeded", raw)
            return raw
        except BridgeError as error:
            self.journal.finish(self.configuration, operation,
                "confirmed_failed" if error.certainty != "unknown_outcome" else "unknown_outcome")
            raise
        except (OSError, http.client.HTTPException, subprocess.SubprocessError, ValueError):
            self.journal.finish(self.configuration, operation, "unknown_outcome")
            raise BridgeError(502, "UPSTREAM_OUTCOME_UNKNOWN", "unknown_outcome") from None
        finally:
            self.active.release()


def make_server(bridge: Bridge, host="127.0.0.1", port=9881):
    address = ipaddress.ip_address(host)
    if not address.is_loopback:
        raise ValueError("The bridge must bind only to loopback")

    class Handler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def setup(self):
            super().setup()
            self.connection.settimeout(10)

        def log_message(self, *args):
            pass  # Never log caller text, tokens, reference paths or engine errors.

        def reply(self, status, body):
            encoded = canonical(body)
            self.close_connection = True
            try:
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(encoded)))
                self.send_header("Cache-Control", "no-store")
                self.send_header("Connection", "close")
                self.send_header(PROTOCOL_HEADER, PROTOCOL)
                if getattr(self, "receipt_request_hash", None) is not None:
                    self.send_header(REQUEST_HASH_HEADER, self.receipt_request_hash)
                self.end_headers()
                self.wfile.write(encoded)
            except OSError:
                pass  # The original journal survives a lost downstream response.

        def authorize(self):
            supplied = self.headers.get("Authorization", "").encode("utf-8")
            if not hmac.compare_digest(supplied, ("Bearer " + bridge.token).encode("ascii")):
                raise BridgeError(401, "BRIDGE_AUTH_REQUIRED")
            if self.headers.get(PROTOCOL_HEADER) != PROTOCOL:
                raise BridgeError(400, "BRIDGE_PROTOCOL_REQUIRED")

        def success(self, raw):
            channels, rate, pcm = wav_info(raw)
            self.reply(200, {"code": 0, "data": {"audio": base64.b64encode(raw).decode("ascii"),
                "sample_rate": rate, "duration": len(pcm) / (channels * 2 * rate)}})

        def do_POST(self):
            try:
                self.authorize()
                if self.path != bridge.path + "/tts":
                    raise BridgeError(404, "BRIDGE_CONFIGURATION_NOT_FOUND")
                lengths = self.headers.get_all("Content-Length") or []
                if (len(lengths) != 1 or not lengths[0].isdigit() or self.headers.get("Transfer-Encoding")
                        or not 0 < int(lengths[0]) <= MAX_JSON):
                    raise BridgeError(413, "REQUEST_BODY_LIMIT")
                if self.headers.get_content_type() != "application/json":
                    raise BridgeError(415, "JSON_REQUIRED")
                operation = self.headers.get("X-Client-Request-Id", "")
                if not OPERATION.fullmatch(operation):
                    raise BridgeError(400, "ORIGINAL_OPERATION_REQUIRED")
                data = self.rfile.read(int(lengths[0]))
                if len(data) != int(lengths[0]):
                    raise BridgeError(400, "REQUEST_BODY_INCOMPLETE")
                try:
                    body = strict_json(data)
                except ValueError:
                    raise BridgeError(400, "JSON_INVALID") from None
                self.success(bridge.synthesize(operation, body))
            except BridgeError as error:
                self.reply(error.status, {"code": error.code, "certainty": error.certainty})
            except (OSError, ValueError, sqlite3.Error):
                self.reply(502, {"code": "BRIDGE_RECEIPT_UNCONFIRMED", "certainty": "unknown_outcome"})

        def do_GET(self):
            try:
                self.authorize()
                if self.path == "/health":
                    self.reply(200, {"protocol": PROTOCOL, "basePath": bridge.path, "configured": True, "liveVerified": False})
                    return
                prefix = bridge.path + "/operations/"
                if not self.path.startswith(prefix) or not OPERATION.fullmatch(self.path[len(prefix):]):
                    raise BridgeError(404, "ORIGINAL_RECEIPT_NOT_FOUND")
                row = bridge.journal.lookup(bridge.configuration, self.path[len(prefix):])
                expected = self.headers.get(REQUEST_HASH_HEADER)
                if expected is not None:
                    if not re.fullmatch(r"[a-f0-9]{64}", expected):
                        raise BridgeError(400, "ORIGINAL_REQUEST_HASH_INVALID")
                    if row is not None and not hmac.compare_digest(expected, row[0]):
                        raise BridgeError(409, "ORIGINAL_REQUEST_MISMATCH", "unknown_outcome")
                if row is not None:
                    self.receipt_request_hash = row[0]
                self.success(bridge.cached(row))
            except BridgeError as error:
                self.reply(error.status, {"code": error.code, "certainty": error.certainty})
            except (OSError, ValueError, sqlite3.Error):
                self.reply(502, {"code": "BRIDGE_RECEIPT_UNCONFIRMED", "certainty": "unknown_outcome"})

    class Server(ThreadingHTTPServer):
        daemon_threads = True
        address_family = socket.AF_INET6 if address.version == 6 else socket.AF_INET

    return Server((host, port), Handler)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--upstream", required=True)
    parser.add_argument("--engine-version", required=True)
    parser.add_argument("--presets", type=Path, required=True)
    parser.add_argument("--reference-root", type=Path, required=True)
    parser.add_argument("--state", type=Path, required=True)
    parser.add_argument("--ffmpeg", default=shutil.which("ffmpeg"))
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=9881)
    parser.add_argument("--max-records", type=int, default=32)
    args = parser.parse_args()
    try:
        bridge = Bridge(upstream=args.upstream, engine_version=args.engine_version,
            presets=read_presets(args.presets, args.reference_root), state=args.state,
            token=os.environ.get("ORAFO_SOVITS_BRIDGE_TOKEN", ""), ffmpeg=args.ffmpeg or "",
            capacity=args.max_records)
        server = make_server(bridge, args.host, args.port)
    except (OSError, ValueError, sqlite3.Error):
        parser.exit(2, "Explicit, valid private bridge configuration is required; no server started.\n")
    print(json.dumps({"basePath": bridge.path, "protocol": PROTOCOL, "liveVerified": False}), flush=True)
    try:
        server.serve_forever()
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
