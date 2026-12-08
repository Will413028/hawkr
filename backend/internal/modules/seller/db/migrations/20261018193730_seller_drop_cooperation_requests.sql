DO $$ DECLARE ids text; BEGIN
  SELECT string_agg(DISTINCT report_id::text, ', ' ORDER BY report_id::text) INTO ids FROM seller.report_cooperation_requests;
  IF ids IS NOT NULL THEN RAISE EXCEPTION '舊的要求賣家配合沒有對應的詢問內容，請重建本機資料庫或人工刪除後重跑：%', ids; END IF;
END $$;
DROP TABLE "seller"."report_cooperation_requests";
