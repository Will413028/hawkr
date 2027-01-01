-- name: LockStoreShipping :exec
SELECT pg_advisory_xact_lock(hashtextextended('shipping.store:' || sqlc.arg(store_id)::bigint::text, 0));

-- name: ShippingSettings :one
WITH wanted AS (
    SELECT p.profile_id, p.position, p.name, p.is_default, p.handling_days, p.version, p.created_at, p.updated_at
    FROM shipping.shipping_profiles p
    WHERE p.store_id = sqlc.arg(store_id) AND (sqlc.arg(every_profile)::boolean OR p.is_default OR p.profile_id = ANY(sqlc.arg(profile_ids)::uuid[]))
)
SELECT jsonb_build_object(
    'profiles', COALESCE((
        SELECT jsonb_agg(jsonb_build_object(
            'id', w.profile_id,
            'position', w.position,
            'name', w.name,
            'isDefault', w.is_default,
            'handlingDays', w.handling_days,
            'version', w.version,
            'createdAt', w.created_at,
            'updatedAt', w.updated_at,
            'zones', COALESCE((
                SELECT jsonb_agg(jsonb_build_object(
                    'id', z.zone_id,
                    'name', z.name,
                    'isRestOfWorld', z.is_rest_of_world,
                    'members', COALESCE((
                        SELECT jsonb_agg(jsonb_build_object('regionCode', m.region_code, 'administrativeArea', m.administrative_area, 'locality', m.locality)
                            ORDER BY m.region_code, m.administrative_area, m.locality)
                        FROM shipping.shipping_zone_members m
                        WHERE m.zone_id = z.zone_id
                    ), '[]'::jsonb),
                    'rates', COALESCE((
                        SELECT jsonb_agg(jsonb_build_object('optionId', r.option_id, 'kind', r.kind, 'amount', r.amount, 'additionalItemAmount', r.additional_item_amount,
                            'freeShippingThreshold', r.free_shipping_threshold, 'currency', r.currency, 'transitDaysMin', r.transit_days_min, 'transitDaysMax', r.transit_days_max)
                            ORDER BY ro.position)
                        FROM shipping.shipping_rates r
                        JOIN shipping.store_shipping_options ro ON ro.option_id = r.option_id
                        WHERE r.zone_id = z.zone_id
                    ), '[]'::jsonb)
                ) ORDER BY z.position)
                FROM shipping.shipping_zones z
                WHERE z.profile_id = w.profile_id
            ), '[]'::jsonb)
        ) ORDER BY w.is_default DESC, w.position)
        FROM wanted w
    ), '[]'::jsonb),
    'options', COALESCE((
        SELECT jsonb_agg(jsonb_build_object('id', o.option_id, 'name', o.name) ORDER BY o.position)
        FROM shipping.store_shipping_options o
        WHERE o.store_id = sqlc.arg(store_id)
    ), '[]'::jsonb)
)::jsonb AS settings;

-- name: ShippingProfileConfigured :one
SELECT EXISTS (
    SELECT 1
    FROM shipping.shipping_profiles
    WHERE store_id = $1 AND is_default
);

-- name: ShippingProfileInStore :one
SELECT EXISTS (
    SELECT 1
    FROM shipping.shipping_profiles
    WHERE store_id = $1 AND profile_id = $2
);

-- name: CountShippingProfiles :one
SELECT count(*)
FROM shipping.shipping_profiles
WHERE store_id = $1;

-- name: InsertShippingProfile :one
INSERT INTO shipping.shipping_profiles (profile_id, store_id, position, name, is_default, handling_days, version, created_at, updated_at)
VALUES (
    @profile_id,
    @store_id,
    (SELECT COALESCE(max(p.position), 0) + 1 FROM shipping.shipping_profiles p WHERE p.store_id = @store_id),
    @name, @is_default, @handling_days, 1, @now, @now
)
RETURNING profile_id, store_id, name, is_default, handling_days, version, created_at, updated_at;

-- name: UpdateShippingProfile :one
UPDATE shipping.shipping_profiles
SET name = @name,
    is_default = @is_default,
    handling_days = @handling_days,
    version = version + 1,
    updated_at = @now
WHERE store_id = @store_id AND profile_id = @profile_id AND version = @expected_version
RETURNING profile_id, store_id, name, is_default, handling_days, version, created_at, updated_at;

-- name: DemoteDefaultShippingProfile :execrows
UPDATE shipping.shipping_profiles
SET is_default = FALSE,
    version = version + 1,
    updated_at = @now
WHERE store_id = @store_id AND is_default AND profile_id <> @profile_id;

-- name: DeleteShippingZones :exec
DELETE FROM shipping.shipping_zones
WHERE profile_id = $1;

-- name: InsertShippingZone :exec
INSERT INTO shipping.shipping_zones (zone_id, profile_id, position, name, is_rest_of_world)
VALUES (@zone_id, @profile_id, @position, @name, @is_rest_of_world);

-- name: InsertShippingZoneMember :exec
INSERT INTO shipping.shipping_zone_members (zone_id, region_code, administrative_area, locality)
VALUES (@zone_id, @region_code, @administrative_area, @locality);

-- name: InsertShippingRate :exec
INSERT INTO shipping.shipping_rates (zone_id, option_id, kind, amount, additional_item_amount, free_shipping_threshold, currency, transit_days_min, transit_days_max)
VALUES (@zone_id, @option_id, @kind, @amount, @additional_item_amount, @free_shipping_threshold, @currency, @transit_days_min, @transit_days_max);

-- name: DeleteShippingProfile :exec
DELETE FROM shipping.shipping_profiles
WHERE store_id = @store_id AND profile_id = @profile_id;

-- name: StoreShippingOptions :many
SELECT o.option_id, o.store_id, o.name, o.version, o.created_at, o.updated_at,
       (SELECT count(DISTINCT r.zone_id) FROM shipping.shipping_rates r WHERE r.option_id = o.option_id)::integer AS zone_count
FROM shipping.store_shipping_options o
WHERE o.store_id = $1
ORDER BY o.position;

-- name: CountStoreShippingOptions :one
SELECT count(*)::integer FROM shipping.store_shipping_options WHERE store_id = $1;

-- name: InsertStoreShippingOption :one
INSERT INTO shipping.store_shipping_options (option_id, store_id, position, name, version, created_at, updated_at)
VALUES (
    @option_id,
    @store_id,
    (SELECT COALESCE(max(o.position), 0) + 1 FROM shipping.store_shipping_options o WHERE o.store_id = @store_id),
    @name, 1, @now, @now
)
RETURNING option_id, store_id, name, version, created_at, updated_at;

-- name: UpdateStoreShippingOption :one
UPDATE shipping.store_shipping_options
SET name = @name, version = version + 1, updated_at = @now
WHERE store_id = @store_id AND option_id = @option_id AND version = @expected_version
RETURNING option_id, store_id, name, version, created_at, updated_at;

-- name: DeleteStoreShippingOption :exec
DELETE FROM shipping.store_shipping_options
WHERE store_id = @store_id AND option_id = @option_id;

-- name: ShippingOptionIDsInStore :many
SELECT option_id FROM shipping.store_shipping_options
WHERE store_id = @store_id AND option_id = ANY(@option_ids::uuid[]);

-- name: ZonesLeftWithoutRateByOption :one
SELECT count(*)::integer FROM shipping.shipping_rates r
WHERE r.option_id = @option_id
  AND NOT EXISTS (SELECT 1 FROM shipping.shipping_rates o WHERE o.zone_id = r.zone_id AND o.option_id <> @option_id);

-- name: BumpProfilesUsingOption :execrows
UPDATE shipping.shipping_profiles p
SET version = p.version + 1, updated_at = @now
WHERE p.store_id = @store_id
  AND p.profile_id IN (
      SELECT z.profile_id FROM shipping.shipping_zones z
      JOIN shipping.shipping_rates r ON r.zone_id = z.zone_id
      WHERE r.option_id = @option_id
  );
-- name: StoreShippingOption :one
SELECT option_id, store_id, name, version, created_at, updated_at
FROM shipping.store_shipping_options
WHERE store_id = $1 AND option_id = $2;
