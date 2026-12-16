UPDATE aftersale_cases
   SET status = '60',
       process_deadline = NULL
 WHERE status = '65';

ALTER TABLE aftersale_cases DROP COLUMN reopen_count;
ALTER TABLE aftersale_cases DROP COLUMN max_reopen_count;
