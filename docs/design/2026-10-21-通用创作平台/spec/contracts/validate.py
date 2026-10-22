"""Validate the proposed design contract, not the running ORAFO service.

Dependency: jsonschema==4.26.0. No network or paid service calls.
"""
from __future__ import annotations

import json
from pathlib import Path
import re
import sys

HERE = Path(__file__).resolve().parent
ROOT = next(p for p in HERE.parents if (p / "CONTRIBUTING.md").is_file())
VENDOR = ROOT / ".local" / "r11-design-validator" / "vendor"
if VENDOR.is_dir():
    sys.path.insert(0, str(VENDOR))

from jsonschema import Draft202012Validator, FormatChecker

if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8")


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"Duplicate JSON key: {key}")
        result[key] = value
    return result


def load(name):
    return strict_json((HERE / name).read_text(encoding="utf-8"))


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
    if op == "execution.confirm" and not facts.get("approvedRequestMatches", True):
        return "PREPARED_APPROVAL_MISMATCH"
    if facts.get("originalResultExists", False):
        return "ORIGINAL_RESULT"
    if op == "execution.confirm" and facts.get("sharedGroupBound", False):
        return "ORIGINAL_RESULT" if facts.get("groupRequestMatches", False) else "SHARED_GROUP_BINDING_CONFLICT"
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


def local_refs_only(value):
    if isinstance(value, dict):
        for key, item in value.items():
            if key == "$ref" and not item.startswith("#/"):
                raise ValueError(f"Only self-contained schema refs are allowed: {item}")
            local_refs_only(item)
    elif isinstance(value, list):
        for item in value:
            local_refs_only(item)


def main():
    if not {"date-time", "uuid"}.issubset(FormatChecker.checkers):
        raise ValueError("Install requirements-dev.txt including format dependencies")
    if sys.argv[1:] and not (len(sys.argv) == 3 and sys.argv[1] == "--report"):
        raise ValueError("Usage: python validate.py [--report local-report.json]")
    registry = load("registry.json")
    if registry.get("designOnly") is not True:
        raise ValueError("The registry must remain design-only")
    failures, groups, operation_validators = [], [], {}
    counts = {"strict-json": 0, "schema": 0, "semantic-spec": 0}
    for contract in registry["contracts"]:
        if contract.get("runtimeAvailable") is not False:
            raise ValueError("A design registry cannot enable runtime operations")
        schema = load(contract["schema"])
        local_refs_only(schema)
        Draft202012Validator.check_schema(schema)
        validator = Draft202012Validator(schema, format_checker=FormatChecker())
        operations = contract.get("operations", [])
        if contract["kind"] == "command":
            actual = [branch["properties"]["operation"]["const"] for branch in schema["oneOf"]]
            if sorted(actual) != sorted(operations) or len(actual) != len(set(actual)):
                raise ValueError(f"Registry/schema operation mismatch: {contract['id']}")
            for operation in operations:
                if operation in operation_validators:
                    raise ValueError(f"Operation registered twice: {operation}")
                operation_validators[operation] = validator
        cases = load(contract["cases"])["cases"]
        ids, positive_operations = set(), set()
        group_counts = {key: 0 for key in counts}
        for case in cases:
            name = f"{contract['id']}::{case['id']}"
            if case["id"] in ids:
                failures.append({"id": name, "error": "duplicate case id"})
            ids.add(case["id"])
            expected = case["expected"]
            stage = expected["stage"]
            if stage not in counts:
                raise ValueError(f"Unknown validation stage: {stage}")
            counts[stage] += 1
            group_counts[stage] += 1
            if stage == "strict-json":
                try:
                    strict_json(case["rawCommand"])
                    valid = True
                except (ValueError, json.JSONDecodeError):
                    valid = False
                if valid != expected["valid"]:
                    failures.append({"id": name, "jsonValid": valid})
                continue
            instance = case["response" if contract["kind"] == "response" else "command"]
            errors = list(validator.iter_errors(instance))
            valid = not errors
            if valid and contract["kind"] == "command" and expected.get("valid", True):
                positive_operations.add(instance["operation"])
            if stage == "schema":
                if valid != expected["valid"]:
                    failures.append({"id": name, "schemaValid": valid, "errors": [error.message for error in errors[:3]]})
                continue
            if contract["id"] != "core" or not valid:
                failures.append({"id": name, "error": "semantic cases require the core partial model and valid schema"})
                continue
            actual = normative_guard(instance, case["serverFacts"])
            if actual != expected["code"]:
                failures.append({"id": name, "actual": actual, "expected": expected["code"]})
        missing = sorted(set(operations) - positive_operations)
        if missing:
            failures.append({"id": contract["id"], "error": "operations without a positive case", "operations": missing})
        groups.append({"id": contract["id"], "cases": len(cases), "operations": len(operations), "stages": group_counts})

    example_count, fragment_count, json_count = 0, 0, 0
    for relative in registry["exampleSources"]:
        source = (HERE / relative).resolve()
        for number, block in enumerate(re.findall(r"```json\s*\n(.*?)\n```", source.read_text(encoding="utf-8"), re.S), 1):
            value = strict_json(block)
            json_count += 1
            if not isinstance(value, dict) or not isinstance(value.get("operation"), str):
                continue
            operation = value["operation"]
            if operation not in operation_validators:
                failures.append({"source": relative, "block": number, "error": "unregistered request example", "operation": operation})
                continue
            # Commerce examples intentionally show only the domain fragment. This
            # synthetic wrapper tests that fragment; it is not an HTTP adapter.
            if "schemaVersion" not in value:
                value = {"schemaVersion": "orafo.creative.command/1", "commandId": "a0000000-0000-4000-8000-000000000001", "scope": {"workspaceId": "a0000000-0000-4000-8000-000000009001", "projectId": "a0000000-0000-4000-8000-000000009002", "branchId": "a0000000-0000-4000-8000-000000009003"}, **value}
                fragment_count += 1
            errors = list(operation_validators[operation].iter_errors(value))
            if errors:
                failures.append({"source": relative, "block": number, "operation": operation, "errors": [error.message for error in errors[:2]]})
            example_count += 1
    report = {
        "scope": "design-contract-only",
        "schemaDraft": "2020-12",
        "operationCount": len(operation_validators),
        "caseCount": sum(group["cases"] for group in groups),
        "groups": groups,
        "stages": counts,
        "sourceExamples": {"jsonBlocks": json_count, "requests": example_count, "syntheticEnvelopeFragments": fragment_count},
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
