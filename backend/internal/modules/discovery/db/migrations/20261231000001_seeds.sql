INSERT INTO discovery.home_layout_state (singleton, version) VALUES (true, 1);

INSERT INTO discovery.home_blocks (position, kind, collection_id, title, intro) VALUES
  (1, 'COLLECTION', '01a21100-0000-7000-8000-000000000001', '{"zh-TW":"編輯推薦","en":"Editor''s picks"}', '{"zh-TW":"這週我們挑的好物","en":"Handpicked this week"}'),
  (2, 'COLLECTION', '01a21100-0000-7000-8000-000000000002', '{"zh-TW":"新上架","en":"New arrivals"}', '{"zh-TW":"剛上架的商品","en":"Just landed"}'),
  (3, 'COLLECTION', '01a21100-0000-7000-8000-000000000003', '{"zh-TW":"限時優惠","en":"On sale"}', '{"zh-TW":"有折扣的商品，售完為止","en":"Discounted while stocks last"}'),
  (4, 'RECOMMENDED_SELLERS', NULL, '{"zh-TW":"推薦店家","en":"Featured shops"}', '{"zh-TW":"值得逛逛的店家","en":"Shops worth a visit"}'),
  (5, 'COLLECTION', '01a21100-0000-7000-8000-000000000004', '{"zh-TW":"穿搭選品","en":"Fashion"}', '{"zh-TW":"上衣、鞋包一次逛","en":"Tops, shoes and bags"}'),
  (6, 'COLLECTION', '01a21100-0000-7000-8000-000000000005', '{"zh-TW":"3C 新品","en":"Tech"}', '{"zh-TW":"手機、耳機與周邊","en":"Phones, audio and accessories"}'),
  (7, 'COLLECTION', '01a21100-0000-7000-8000-000000000006', '{"zh-TW":"居家好物","en":"Home & kitchen"}', '{"zh-TW":"讓家裡更好住","en":"For a better home"}'),
  (8, 'COLLECTION', '01a21100-0000-7000-8000-000000000007', '{"zh-TW":"運動戶外","en":"Sports & outdoors"}', '{"zh-TW":"動起來需要的裝備","en":"Gear to get moving"}'),
  (9, 'POSTS', NULL, '{"zh-TW":"店家動態","en":"From the shops"}', '{"zh-TW":"店家的最新消息","en":"Latest from sellers"}');
