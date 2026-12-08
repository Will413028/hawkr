CREATE TABLE store_exposure (
  store_id    BIGINT      PRIMARY KEY,
  exposable   BOOLEAN     NOT NULL,
  version     BIGINT      NOT NULL CHECK (version > 0),
  updated_at  TIMESTAMPTZ NOT NULL
);

COMMENT ON TABLE store_exposure IS
  '店家可曝光的讀取模型（seller.exposure.changed）；沒有列 = 不可曝光；version 小於或等於現有的事件丟棄';

DROP TABLE product_suspension_snapshot;
