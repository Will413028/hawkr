CREATE TABLE "im"."content_takedowns" (
  "measure_id" uuid NOT NULL,
  "message_id" uuid NOT NULL,
  CONSTRAINT "content_takedowns_message_id_fkey" FOREIGN KEY ("message_id") REFERENCES "im"."messages" ("id") ON UPDATE NO ACTION ON DELETE CASCADE
);
CREATE UNIQUE INDEX "content_takedowns_measure_message" ON "im"."content_takedowns" ("measure_id", "message_id");
CREATE UNIQUE INDEX "content_takedowns_message" ON "im"."content_takedowns" ("message_id");
