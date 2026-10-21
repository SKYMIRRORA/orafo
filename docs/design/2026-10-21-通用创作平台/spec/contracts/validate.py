"""Validate the proposed design contract, not the running ORAFO service.

Dependency: jsonschema==4.26.0. No network or paid service calls.
"""
from __future__ import annotations

import json
from pathlib import Path
import sys

HERE = Path(__file__).resolve().parent
ROOT = next(p for p in HERE.parents if (p / "CONTRIBUTING.md").is_file())
VENDOR = ROOT / ".local" / "r11-design-validator" / "vendor"
if VENDOR.is_dir():
    sys.path.insert(0, str(VENDOR))

from jsonschema import Draft202012Validator


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"Duplicate JSON key: {key}")
        result[key] = value
    return result


def load(name):
    return json.loads((HERE / name).read_text(encoding="utf-8"), object_pairs_hook=unique_object)


def strict_json(raw):
    def reject_constant(value):
        raise ValueError(f"Invalid JSON numeric constant: {value}")
    return json.loads(raw, object_pairs_hook=unique_object, parse_constant=reject_constant)


def normative_guard(command, facts):
    """A partial specification model using synthetic trusted facts.

    This is NOT authentication, database locking, provider recovery or billing.
    Cases must be reimplemented against actual services during implementation.
    """
    op, payload = command["operation"], command["payload"]
    if not facts["authorized"]:
        return "FORBIDDEN"
    if not facts.get("scopeMatches", True):
        return "REFERENCE_SCOPE_MISMATCH"
    if not facts.get("sameCommandDigest", True):
        return "COMMAND_ID_REUSED"
    if facts.get("originalResultExists", False):
        return "ORIGINAL_RESULT"
    if not facts["revisionsCurrent"]:
        return "REVISION_CONFLICT"
    if op in ("execution.prepare", "execution.confirm", "candidate.adopt") and not facts.get("sourceBindingsCurrent", True):
        return "STALE_INPUT"
    if op == "brief.patch" and not payload["changes"]:
        return "EMPTY_PATCH"
    if op == "layout.patch" and not facts.get("layerPatchAllowed", True):
        return "LAYER_PROTECTED"
    if op == "mask.create" and (
        payload["maskWidth"] != payload["originalWidth"]
        or payload["maskHeight"] != payload["originalHeight"]
    ):
        return "MASK_DIMENSION_MISMATCH"
    if op == "timeline.patch":
        for patch in payload["ops"]:
            if patch["kind"] == "replace_take" and not facts.get("replacementPlanCurrent", True):
                return "REPLACEMENT_PLAN_STALE"
            if patch["kind"] != "trim":
                continue
            span = patch["range"]
            if facts.get("sourceTimebase", span["timebase"]) != span["timebase"]:
                if not facts.get("timingAdapterAvailable", False):
                    return "TIMEBASE_ADAPTER_REQUIRED"
            if span["end"] <= span["start"]:
                return "INVALID_INTERVAL"
            if span["end"] > facts.get("sourceDurationTicks", span["end"]):
                return "SOURCE_RANGE_EXCEEDED"
    if op == "variant.freeze":
        item_ids = [item["itemId"] for item in payload["items"]]
        if len(set(item_ids)) != len(item_ids):
            return "DUPLICATE_VARIANT"
    if op in ("execution.prepare", "rework.prepare") and facts["originalUnknown"]:
        return "RESULT_UNKNOWN"
    if op == "rework.prepare":
        if not facts["readsTarget"]:
            return "REVIEWED_REF_MISMATCH"
    if op == "observation.attach" and not facts["receiptTrusted"]:
        return "UNTRUSTED_OBSERVATION"
    if op == "observation.attach" and not facts.get("receiptMatchesAsset", True):
        return "OBSERVATION_ASSET_MISMATCH"
    if op == "candidate.adopt" and not facts["hardChecksCurrent"]:
        return "MANDATORY_CHECK_INCOMPLETE"
    if op in ("execution.prepare", "execution.confirm"):
        if not facts["profileSupported"]:
            return "CAPABILITY_UNAVAILABLE"
    if op == "execution.confirm":
        if not facts["manifestMatches"]:
            return "MANIFEST_MISMATCH"
        if not facts["quoteCurrent"]:
            return "QUOTE_STALE"
    if op in ("execution.prepare", "execution.confirm", "delivery.prepare"):
        if not facts["offerValid"]:
            return "OFFER_NOT_EFFECTIVE"
    if op == "delivery.prepare" and payload["mode"] == "final":
        if not facts["hardChecksCurrent"]:
            return "MANDATORY_CHECK_INCOMPLETE"
    return "OK"


def main():
    schema = load("creative-command.schema.json")
    Draft202012Validator.check_schema(schema)
    validator = Draft202012Validator(schema)
    cases = load("cases.json")["cases"]
    failures, counts, ids = [], {"strict-json": 0, "schema": 0, "semantic-spec": 0}, set()
    for case in cases:
        if case["id"] in ids:
            failures.append({"id": case["id"], "error": "duplicate case id"})
        ids.add(case["id"])
        expected = case["expected"]
        stage = expected["stage"]
        counts[stage] += 1
        if stage == "strict-json":
            try:
                strict_json(case["rawCommand"])
                valid = True
            except (ValueError, json.JSONDecodeError):
                valid = False
            if valid != expected["valid"]:
                failures.append({"id": case["id"], "jsonValid": valid})
            continue
        valid = validator.is_valid(case["command"])
        if stage == "schema":
            if valid != expected["valid"]:
                failures.append({"id": case["id"], "schemaValid": valid})
            continue
        if not valid:
            failures.append({"id": case["id"], "error": "semantic case failed schema first"})
            continue
        actual = normative_guard(case["command"], case["serverFacts"])
        if actual != expected["code"]:
            failures.append({"id": case["id"], "actual": actual, "expected": expected["code"]})
    report = {
        "scope": "design-contract-only",
        "schemaDraft": "2020-12",
        "caseCount": len(cases),
        "stages": counts,
        "failures": failures,
        "notValidated": ["runtime", "auth", "DB concurrency", "billing", "providers", "content quality"],
    }
    print(json.dumps(report, ensure_ascii=False, indent=2))
    if len(sys.argv) == 3 and sys.argv[1] == "--report":
        destination = Path(sys.argv[2])
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    return bool(failures)


if __name__ == "__main__":
    raise SystemExit(main())
