DROP FUNCTION seller.pub_review_items(timestamptz);
DROP FUNCTION seller.pub_exposable_stores(timestamptz);
DROP FUNCTION seller.review_payuni_bind_retry(timestamptz);
DROP VIEW seller.store_requirement_flags;

DELETE FROM "seller"."kyc_review_issues" WHERE field NOT IN ('product_type', 'website_url', 'business.company_name', 'business.tax_id', 'business.company_register_date', 'business.company_address', 'business.company_phone', 'business.company_documents');
DELETE FROM "seller"."kyc_review_issues" WHERE review_id IN (SELECT review_id FROM "seller"."kyc_reviews" WHERE action = 'REBIND');
DELETE FROM "seller"."agreement_acceptances" WHERE kind = 'PAYUNI_TERMS' OR submission_review_id IN (SELECT review_id FROM "seller"."kyc_reviews" WHERE action = 'REBIND');
DELETE FROM "seller"."kyc_reviews" WHERE action = 'REBIND';
DELETE FROM "seller"."account_identity_hashes" WHERE field NOT IN ('TAX_ID', 'BANK_FINGERPRINT');
DELETE FROM "seller"."measure_identities" WHERE kind NOT IN ('TAX_ID', 'BANK_ACCOUNT');
DELETE FROM "seller"."kyc_documents" WHERE slot <> 'COMPANY_DOCUMENT';
DELETE FROM "seller"."kyc_document_accesses";
