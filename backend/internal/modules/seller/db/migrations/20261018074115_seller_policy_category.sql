DO $$
DECLARE
  other_findings text;
BEGIN
  SELECT string_agg(v.id::text, ', ' ORDER BY v.id) INTO other_findings
  FROM "seller"."violations" v WHERE v.category = 'OTHER';
  IF other_findings IS NOT NULL THEN
    RAISE EXCEPTION '認定的類別 OTHER 沒有對應的政策分類（OTHER 只給檢舉人選），請先人工處理這些認定或重建本機資料庫後重跑：%', other_findings;
  END IF;
END
$$;
ALTER TABLE "seller"."reports" DROP CONSTRAINT "reports_category_check";
ALTER TABLE "seller"."violations" DROP CONSTRAINT "violations_category_check";
UPDATE "seller"."reports" SET "category" = 'UNLICENSED_SALE' WHERE "category" = 'UNAUTHORIZED_SALE';
UPDATE "seller"."violations" SET "category" = 'UNLICENSED_SALE' WHERE "category" = 'UNAUTHORIZED_SALE';
ALTER TABLE "seller"."reports" ADD CONSTRAINT "reports_category_check" CHECK (category = ANY (ARRAY['FOOD_SAFETY'::text, 'PROHIBITED_GOODS'::text, 'UNLICENSED_SALE'::text, 'MISLEADING_INFO'::text, 'FAKE_CERTIFICATION'::text, 'COUNTERFEIT'::text, 'IP_INFRINGEMENT'::text, 'FRAUD'::text, 'OFF_PLATFORM_TRADE'::text, 'PRIVACY'::text, 'IMPERSONATION'::text, 'OTHER'::text]));
ALTER TABLE "seller"."violations" ADD CONSTRAINT "violations_category_check" CHECK (category = ANY (ARRAY['FOOD_SAFETY'::text, 'PROHIBITED_GOODS'::text, 'UNLICENSED_SALE'::text, 'MISLEADING_INFO'::text, 'FAKE_CERTIFICATION'::text, 'COUNTERFEIT'::text, 'IP_INFRINGEMENT'::text, 'FRAUD'::text, 'OFF_PLATFORM_TRADE'::text, 'PRIVACY'::text, 'IMPERSONATION'::text, 'PLATFORM_ABUSE'::text]));
