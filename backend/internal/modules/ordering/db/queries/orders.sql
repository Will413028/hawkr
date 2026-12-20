-- name: OwnsOrder :one
SELECT EXISTS (SELECT 1 FROM ordering.orders WHERE order_no = @order_no);
