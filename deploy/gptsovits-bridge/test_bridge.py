"""Local protocol tests: a strict stock-api simulator, never a GPU/provider."""
import base64
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import http.client
import io
import hashlib
import json
import os
from pathlib import Path
import shutil
import socket
import tempfile
import threading
import time
import unittest
import wave

import bridge

TOKEN = "test-bridge-token-abcdefghijklmnopqrstuvwxyz"
FFMPEG = os.environ.get("ORAFO_TEST_FFMPEG") or shutil.which("ffmpeg")


def wav(rate=32000, seconds=0.1):
    out = io.BytesIO()
    with wave.open(out, "wb") as audio:
        audio.setparams((1, 2, rate, 0, "NONE", "not compressed"))
        audio.writeframes(b"\x01\x00" * int(rate * seconds))
    return out.getvalue()


class BridgeTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        if not FFMPEG:
            raise RuntimeError("Install FFmpeg or set ORAFO_TEST_FFMPEG; this suite must not silently skip resampling")

    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="orafo-sovits-test-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.reference = self.root / "refs"
        self.reference.mkdir()
        (self.reference / "reference.wav").write_bytes(wav())
        self.preset_file = self.root / "presets.json"
        self.preset_file.write_bytes(bridge.canonical({"schemaVersion": 1, "voices": {
            "narrator": {"ref_audio_path": "reference.wav", "prompt_lang": "zh", "prompt_text": "参考台词。"}}}))
        self.calls = []
        self.mode = "ok"
        self.slow_finished = threading.Event()
        owner = self

        class Stock(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def handle(self):
                try:
                    super().handle()
                except ConnectionError:
                    pass  # Deliberate drop/limit fixtures close this connection.

            def log_message(self, *args):
                pass

            def do_POST(self):
                body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                owner.calls.append((self.path, body))
                # Enforce native API fields and binary output. The old invented
                # {voice,media_type:base64} "native" request cannot pass this.
                expected = {"text", "text_lang", "ref_audio_path", "prompt_lang", "prompt_text", "media_type", "streaming_mode"}
                owner.assertEqual(set(body), expected)
                owner.assertEqual(self.path, "/tts")
                owner.assertEqual(body["ref_audio_path"], str((owner.reference / "reference.wav").resolve()))
                owner.assertEqual(body["prompt_lang"], "zh")
                owner.assertEqual(body["prompt_text"], "参考台词。")
                owner.assertEqual(body["media_type"], "wav")
                owner.assertIs(body["streaming_mode"], False)
                if owner.mode == "slow-headers":
                    try:
                        self.wfile.write(b"HTTP/1.1 200 OK\r\n")
                        self.wfile.flush()
                        for i in range(80):
                            self.wfile.write(("X-Slow-"+str(i)+": yes\r\n").encode())
                            self.wfile.flush()
                            time.sleep(0.05)  # Each read is fast; total is >deadline.
                    except OSError:
                        pass
                    finally:
                        owner.slow_finished.set()
                        self.close_connection = True
                    return
                if owner.mode == "drop":
                    self.close_connection = True
                    self.connection.shutdown(socket.SHUT_RDWR)
                    self.connection.close()
                    return
                if owner.mode in {"500", "400", "redirect"}:
                    self.send_response({"500": 500, "400": 400, "redirect": 307}[owner.mode])
                    self.send_header("Location", "/other")
                    self.send_header("Content-Length", "0")
                    self.end_headers()
                    return
                raw = wav()
                mime = "audio/wav"
                if owner.mode == "json":
                    raw, mime = b'{"audio":"fake"}', "application/json"
                elif owner.mode == "invalid":
                    raw = b"not-a-wav"
                self.send_response(200)
                self.send_header("Content-Type", mime)
                if owner.mode == "connection-close":
                    self.send_header("Connection", "close")
                    self.close_connection = True
                self.send_header("Content-Length", str(bridge.MAX_AUDIO + 1 if owner.mode == "oversize" else len(raw)))
                self.end_headers()
                if owner.mode == "oversize":
                    self.close_connection = True
                    return
                if owner.mode == "slow":
                    self.wfile.write(raw[:10]); self.wfile.flush()
                    time.sleep(1.2)
                    try:
                        self.wfile.write(raw[10:])
                    except OSError:
                        pass
                    return
                if owner.mode == "truncated":
                    self.wfile.write(raw[:30]); self.wfile.flush()
                    self.close_connection = True
                    return
                self.wfile.write(raw)

        self.engine = ThreadingHTTPServer(("127.0.0.1", 0), Stock)
        self.start(self.engine)
        self.upstream = "http://127.0.0.1:" + str(self.engine.server_port)
        self.settings = dict(upstream=self.upstream, engine_version="test-official-api-v2-fixed-revision",
            presets=bridge.read_presets(self.preset_file, self.reference), state=self.root / "state",
            token=TOKEN, ffmpeg=FFMPEG, capacity=32, timeout=1)
        self.bridge = bridge.Bridge(**self.settings)
        self.server = bridge.make_server(self.bridge, port=0)
        self.start(self.server)
        self.body = {"text": "你好。", "text_lang": "zh", "voice": "narrator", "media_type": "base64", "sample_rate": 24000}

    def start(self, server):
        thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": 0.01}, daemon=True)
        thread.start()
        self.addCleanup(lambda: (server.shutdown(), server.server_close(), thread.join(timeout=2)))

    def request(self, *, body=None, operation="op-1", method="POST", path=None, token=TOKEN, protocol=bridge.PROTOCOL, raw=None, request_hash=None):
        connection = http.client.HTTPConnection("127.0.0.1", self.server.server_port, timeout=4)
        headers = {"Authorization": "Bearer " + token, bridge.PROTOCOL_HEADER: protocol,
                   "Content-Type": "application/json", "X-Client-Request-Id": operation}
        if request_hash is not None:
            headers[bridge.REQUEST_HASH_HEADER] = request_hash
        payload = raw if raw is not None else bridge.canonical(self.body if body is None else body)
        try:
            connection.request(method, path or self.bridge.path + "/tts", body=payload if method == "POST" else None, headers=headers)
            response = connection.getresponse()
            self.assertEqual(response.getheader(bridge.PROTOCOL_HEADER), bridge.PROTOCOL)
            if request_hash is not None and response.status in {200, 422}:
                self.assertEqual(response.getheader(bridge.REQUEST_HASH_HEADER), request_hash)
            return response.status, json.loads(response.read())
        finally:
            connection.close()

    def test_native_binary_protocol_and_actual_resampling(self):
        status, out = self.request()
        self.assertEqual(status, 200)
        raw = base64.b64decode(out["data"]["audio"])
        channels, rate, pcm = bridge.wav_info(raw)
        self.assertEqual((channels, rate, len(pcm)), (1, 24000, 4800))
        self.assertEqual(out["data"]["sample_rate"], rate)
        self.assertAlmostEqual(out["data"]["duration"], 0.1)
        self.assertEqual(len(self.calls), 1)
        english = dict(self.body, text="Open the gate.", text_lang="en", sample_rate=32000)
        self.assertEqual(self.request(body=english, operation="english")[0], 200)
        self.assertEqual(self.calls[-1][1]["text_lang"], "en")

    def test_original_operation_is_cached_across_restart_and_get_is_read_only(self):
        first = self.request()
        self.assertEqual(first[0], 200)
        self.assertEqual(self.request(), first)
        self.assertEqual(self.request(method="GET", path=self.bridge.path+"/operations/op-1"), first)
        restarted = bridge.Bridge(**self.settings)
        self.assertEqual(restarted.path, self.bridge.path)
        self.assertEqual(restarted.synthesize("op-1", self.body), base64.b64decode(first[1]["data"]["audio"]))
        self.assertEqual(len(self.calls), 1)
        self.assertEqual(self.request(body=dict(self.body, text="changed"))[0], 409)
        self.assertEqual(len(self.calls), 1)

    def test_downstream_loss_still_recovers_original_without_repost(self):
        connection = http.client.HTTPConnection("127.0.0.1", self.server.server_port)
        connection.request("POST", self.bridge.path+"/tts", body=bridge.canonical(self.body), headers={
            "Authorization": "Bearer "+TOKEN, bridge.PROTOCOL_HEADER: bridge.PROTOCOL,
            "Content-Type": "application/json", "X-Client-Request-Id": "lost"})
        # Wait for the completed server-side journal, then drop response unread.
        for _ in range(200):
            row = self.bridge.journal.lookup(self.bridge.configuration, "lost")
            if row is not None and row[1] == "succeeded":
                break
            time.sleep(0.01)
        connection.close()
        self.assertEqual(row[1], "succeeded")
        self.assertEqual(self.request(method="GET", path=self.bridge.path+"/operations/lost")[0], 200)
        self.assertEqual(self.request(operation="lost")[0], 200)
        self.assertEqual(len(self.calls), 1)

    def test_cached_get_checks_original_request_hash_without_dispatch(self):
        body = dict(self.body, text="中<>&\u2028\u2029\\u2028\n\"")
        first = self.request(body=body)
        self.assertEqual(first[0], 200)
        path = self.bridge.path + "/operations/op-1"
        expected = hashlib.sha256(bridge.canonical(body)).hexdigest()
        self.assertEqual(self.request(method="GET", path=path, request_hash=expected), first)
        self.assertEqual(self.request(method="GET", path=path, request_hash="0"*64)[0], 409)
        self.assertEqual(self.request(method="GET", path=path, request_hash="invalid")[0], 400)
        self.assertEqual(self.request(method="GET", path=path+"-missing", request_hash=expected)[0], 404)
        self.assertEqual(len(self.calls), 1)

    def test_invalid_caller_fields_auth_limits_never_reach_engine(self):
        invalid = [dict(self.body, voice="missing"), dict(self.body, voice="../reference.wav"),
            dict(self.body, voice="https://evil/ref.wav"), dict(self.body, ref_audio_path="/etc/passwd"),
            dict(self.body, text="字"*2001), dict(self.body, text=" "), dict(self.body, sample_rate=44100),
            dict(self.body, sample_rate=True), dict(self.body, text_lang=[]), dict(self.body, media_type="raw")]
        for i, body in enumerate(invalid):
            with self.subTest(body=body):
                self.assertEqual(self.request(body=body, operation="bad-"+str(i))[0], 400)
        self.assertEqual(self.request(token="wrong")[0], 401)
        self.assertEqual(self.request(token="é")[0], 401)
        self.assertEqual(self.request(protocol="wrong")[0], 400)
        self.assertEqual(self.request(operation="../id")[0], 400)
        self.assertEqual(self.request(raw=b"x"*(bridge.MAX_JSON+1))[0], 413)
        self.assertEqual(self.request(raw=b'{"voice":"a","voice":"b"}')[0], 400)
        self.assertEqual(self.calls, [])

    def test_ambiguous_engine_outcomes_are_durable_and_never_reposted(self):
        for mode in ["500", "drop", "redirect", "json", "invalid", "oversize", "truncated", "slow"]:
            with self.subTest(mode=mode):
                self.mode = mode
                before = len(self.calls)
                status, out = self.request(operation=mode)
                self.assertEqual((status, out["certainty"]), (502, "unknown_outcome"))
                self.assertEqual(self.request(operation=mode)[0], 502)
                self.assertEqual(self.request(method="GET", path=self.bridge.path+"/operations/"+mode)[0], 502)
                self.assertEqual(len(self.calls), before+1)
        self.mode = "ok"

    def test_explicit_native_rejection_is_not_reposted(self):
        self.mode = "400"
        self.assertEqual(self.request()[0], 422)
        self.assertEqual(self.request()[1]["certainty"], "confirmed_failed")
        expected = hashlib.sha256(bridge.canonical(self.body)).hexdigest()
        self.assertEqual(self.request(method="GET", path=self.bridge.path+"/operations/op-1", request_hash=expected)[0], 422)
        self.assertEqual(len(self.calls), 1)

    def test_total_deadline_interrupts_slow_headers_and_releases_connection_and_timer(self):
        self.mode = "slow-headers"
        started = time.monotonic()
        status, out = self.request(operation="slow-headers")
        self.assertEqual((status, out["certainty"]), (502, "unknown_outcome"))
        self.assertLess(time.monotonic() - started, 2.5)
        self.assertTrue(self.slow_finished.wait(timeout=2), "engine connection was not released")
        self.assertFalse(any(t.name == "orafo-sovits-deadline" and t.is_alive() for t in threading.enumerate()))
        self.mode = "ok"
        self.assertEqual(self.request(operation="slow-headers")[1]["certainty"], "unknown_outcome")
        self.assertEqual(self.request(method="GET", path=self.bridge.path+"/operations/slow-headers")[0], 502)
        self.assertEqual(len(self.calls), 1)

    def test_connection_close_native_audio_is_complete_and_cached(self):
        self.mode = "connection-close"
        first = self.request()
        self.assertEqual(first[0], 200)
        self.assertEqual(self.request(), first)
        self.assertEqual(len(self.calls), 1)

    def test_missing_presets_unsafe_origins_and_reference_escape_fail_closed(self):
        for upstream in ["http://10.0.0.1:9880", "https://example.com", "http://user@127.0.0.1", self.upstream+"/tts", self.upstream+"?q=x", "file:///tmp/tts"]:
            with self.subTest(upstream=upstream), self.assertRaises(ValueError):
                bridge.Bridge(**dict(self.settings, upstream=upstream))
        for updates in [{"token": ""}, {"presets": {}}, {"engine_version": ""}]:
            with self.assertRaises(ValueError):
                bridge.Bridge(**dict(self.settings, **updates))
        with self.assertRaises(ValueError):
            bridge.make_server(self.bridge, host="0.0.0.0", port=0)
        for value in ["../presets.json", "missing.wav", "https://evil/ref"]:
            self.preset_file.write_bytes(bridge.canonical({"schemaVersion": 1, "voices": {"narrator": {"ref_audio_path": value, "prompt_lang": "zh"}}}))
            with self.assertRaises((ValueError, OSError)):
                bridge.read_presets(self.preset_file, self.reference)
        self.assertEqual(self.calls, [])

    def test_configuration_change_invalidates_old_endpoint_and_mutated_reference_blocks_dispatch(self):
        for updates in [{"state": self.root/"new-state"}, {"engine_version": "new-revision"}, {"token": "x"*32}]:
            changed = bridge.Bridge(**dict(self.settings, **updates))
            self.assertNotEqual(changed.path, self.bridge.path)
        (self.reference/"reference.wav").write_bytes(wav(seconds=0.2))
        status, out = self.request()
        self.assertEqual((status, out["certainty"]), (409, "not_dispatched"))
        self.assertEqual(self.calls, [])
        self.assertEqual(self.request(path="/v1/"+"0"*64+"/tts")[0], 404)

    def test_in_progress_and_full_journal_never_dispatch(self):
        digest = bridge.hashlib.sha256(bridge.canonical(self.body)).hexdigest()
        self.bridge.journal.reserve(self.bridge.configuration, "op-1", digest)
        self.assertEqual(self.request()[1]["certainty"], "unknown_outcome")
        self.bridge.journal.capacity = 1
        self.assertEqual(self.request(operation="new")[0], 429)
        self.assertEqual(self.calls, [])

    def test_health_does_not_claim_live_engine_acceptance(self):
        status, out = self.request(method="GET", path="/health")
        self.assertEqual(status, 200)
        self.assertIs(out["liveVerified"], False)
        self.assertEqual(out["basePath"], self.bridge.path)
        self.assertEqual(self.calls, [])

    def test_corrupt_cached_audio_and_malformed_wav_remain_unknown(self):
        self.assertEqual(self.request()[0], 200)
        with self.bridge.journal.connect() as db:
            db.execute("UPDATE receipts SET audio=? WHERE operation='op-1'", (b"corrupt",))
        self.assertEqual(self.request()[1]["certainty"], "unknown_outcome")
        self.assertEqual(len(self.calls), 1)
        valid = wav()
        variants = [valid[:-1], valid+b"trailing"]
        for offset in [4, 20, 28, 32, 40]:
            broken = bytearray(valid); broken[offset] += 1
            variants.append(bytes(broken))
        for raw in variants:
            with self.subTest(bytes=len(raw)), self.assertRaises(bridge.BridgeError) as error:
                bridge.wav_info(raw)
            self.assertEqual(error.exception.certainty, "unknown_outcome")


if __name__ == "__main__":
    unittest.main()
