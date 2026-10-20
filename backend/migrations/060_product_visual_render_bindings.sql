CREATE TABLE product_visual_render_bindings (
  plan_id text PRIMARY KEY REFERENCES production_plans(id),
  task_id text NOT NULL UNIQUE REFERENCES production_tasks(id),
  run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id),
  generation integer NOT NULL CHECK (generation = 1),
  workspace_id uuid NOT NULL REFERENCES workspaces(id),
  project_id uuid NOT NULL REFERENCES projects(id),
  branch_id uuid NOT NULL REFERENCES branches(id),
  actor_id uuid NOT NULL REFERENCES users(id),
  canonical_request text NOT NULL,
  request_hash text NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
  binding jsonb NOT NULL,
  binding_hash text NOT NULL CHECK (binding_hash ~ '^[0-9a-f]{64}$'),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE FUNCTION product_visual_binding_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'fixed product visual render binding cannot be rewritten';
END;
$$;
CREATE TRIGGER product_visual_binding_no_update BEFORE UPDATE ON product_visual_render_bindings FOR EACH ROW EXECUTE FUNCTION product_visual_binding_immutable();
