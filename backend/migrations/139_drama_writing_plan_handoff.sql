-- Forward-only extension of the original purpose fence. Existing events and
-- their immutable receipt/command identities are retained.
ALTER TABLE drama_agent_handoff_events
  DROP CONSTRAINT drama_agent_handoff_events_purpose_check;
ALTER TABLE drama_agent_handoff_events
  ADD CONSTRAINT drama_agent_handoff_events_purpose_check
  CHECK (purpose IN ('candidate_for_review','diagnostic_reference','reviewed_writing_plan_v1'));
