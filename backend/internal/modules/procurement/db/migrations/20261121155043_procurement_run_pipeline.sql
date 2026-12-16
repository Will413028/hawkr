ALTER TABLE "procurement"."agent_run_interrupts" ADD CONSTRAINT "agent_run_interrupts_resolved_check" CHECK (((status = 'RESOLVED'::text) = ((resolved_by_child_run_id IS NOT NULL) AND (resolved_at IS NOT NULL))) AND ((status = 'PENDING'::text) = ((resolved_by_child_run_id IS NULL) AND (resolved_at IS NULL))));
CREATE UNIQUE INDEX "agent_run_interrupts_child" ON "procurement"."agent_run_interrupts" ("resolved_by_child_run_id") WHERE (resolved_by_child_run_id IS NOT NULL);
CREATE UNIQUE INDEX "agent_run_interrupts_pending" ON "procurement"."agent_run_interrupts" ("run_id") WHERE (status = 'PENDING'::text);
ALTER TABLE "procurement"."agent_runs" ALTER COLUMN "quota_period_start" DROP NOT NULL;
CREATE INDEX "agent_runs_buyer_active" ON "procurement"."agent_runs" ("buyer_id") WHERE (status = ANY (ARRAY['QUEUED'::text, 'RUNNING'::text, 'CANCEL_REQUESTED'::text]));
CREATE INDEX "agent_runs_buyer_created" ON "procurement"."agent_runs" ("buyer_id", "created_at" DESC);
DROP TABLE "procurement"."agent_run_artifacts";
