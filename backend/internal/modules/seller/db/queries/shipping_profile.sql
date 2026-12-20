-- name: ShippingProfilesByStore :many
SELECT profile_id, store_id, name, is_default, handling_days, version, created_at, updated_at
FROM seller.shipping_profiles
WHERE store_id = $1
ORDER BY is_default DESC, profile_id;

-- name: ShippingProfile :one
SELECT profile_id, store_id, name, is_default, handling_days, version, created_at, updated_at
FROM seller.shipping_profiles
WHERE store_id = $1 AND profile_id = $2;

-- name: ShippingProfileConfigured :one
SELECT EXISTS (
    SELECT 1
    FROM seller.shipping_profiles
    WHERE store_id = $1 AND is_default
);

-- name: ShippingProfileInStore :one
SELECT EXISTS (
    SELECT 1
    FROM seller.shipping_profiles
    WHERE store_id = $1 AND profile_id = $2
    FOR SHARE
);

-- name: ShippingProfileForUpdate :one
SELECT profile_id, store_id, name, is_default, handling_days, version, created_at, updated_at
FROM seller.shipping_profiles
WHERE store_id = $1 AND profile_id = $2
FOR UPDATE;

-- name: DefaultShippingProfileID :one
SELECT profile_id
FROM seller.shipping_profiles
WHERE store_id = $1 AND is_default;

-- name: CountShippingProfiles :one
SELECT count(*)
FROM seller.shipping_profiles
WHERE store_id = $1;

-- name: ShippingZonesByProfiles :many
SELECT zone_id, profile_id, position, name, is_rest_of_world
FROM seller.shipping_zones
WHERE profile_id = ANY(@profile_ids::bigint[])
ORDER BY profile_id, position;

-- name: ShippingZoneMembersByProfiles :many
SELECT m.zone_id, m.region_code, m.administrative_area, m.locality
FROM seller.shipping_zone_members m
JOIN seller.shipping_zones z ON z.zone_id = m.zone_id
WHERE z.profile_id = ANY(@profile_ids::bigint[])
ORDER BY m.zone_id, m.region_code, m.administrative_area, m.locality;

-- name: ShippingRatesByProfiles :many
SELECT r.zone_id, r.option_id, r.kind, r.amount, r.additional_item_amount, r.free_shipping_threshold, r.currency, r.transit_days_min, r.transit_days_max
FROM seller.shipping_rates r
JOIN seller.shipping_zones z ON z.zone_id = r.zone_id
WHERE z.profile_id = ANY(@profile_ids::bigint[])
ORDER BY r.zone_id, r.option_id;

-- name: InsertShippingProfile :one
INSERT INTO seller.shipping_profiles (store_id, name, is_default, handling_days, version, created_at, updated_at)
VALUES (@store_id, @name, @is_default, @handling_days, 1, @now, @now)
RETURNING profile_id, store_id, name, is_default, handling_days, version, created_at, updated_at;

-- name: UpdateShippingProfile :one
UPDATE seller.shipping_profiles
SET name = @name,
    is_default = @is_default,
    handling_days = @handling_days,
    version = version + 1,
    updated_at = @now
WHERE store_id = @store_id AND profile_id = @profile_id AND version = @expected_version
RETURNING profile_id, store_id, name, is_default, handling_days, version, created_at, updated_at;

-- name: DemoteDefaultShippingProfile :execrows
UPDATE seller.shipping_profiles
SET is_default = FALSE,
    version = version + 1,
    updated_at = @now
WHERE store_id = @store_id AND is_default AND profile_id <> @profile_id;

-- name: DeleteShippingZones :exec
DELETE FROM seller.shipping_zones
WHERE profile_id = $1;

-- name: InsertShippingZone :one
INSERT INTO seller.shipping_zones (profile_id, position, name, is_rest_of_world)
VALUES (@profile_id, @position, @name, @is_rest_of_world)
RETURNING zone_id;

-- name: InsertShippingZoneMember :exec
INSERT INTO seller.shipping_zone_members (zone_id, region_code, administrative_area, locality)
VALUES (@zone_id, @region_code, @administrative_area, @locality);

-- name: InsertShippingRate :exec
INSERT INTO seller.shipping_rates (zone_id, option_id, kind, amount, additional_item_amount, free_shipping_threshold, currency, transit_days_min, transit_days_max)
VALUES (@zone_id, @option_id, @kind, @amount, @additional_item_amount, @free_shipping_threshold, @currency, @transit_days_min, @transit_days_max);

-- name: DeleteShippingProfile :exec
DELETE FROM seller.shipping_profiles
WHERE store_id = @store_id AND profile_id = @profile_id;

-- name: StoreShippingOptions :many
SELECT o.option_id, o.store_id, o.name, o.version, o.created_at, o.updated_at,
       (SELECT count(DISTINCT r.zone_id) FROM seller.shipping_rates r WHERE r.option_id = o.option_id)::integer AS zone_count
FROM seller.store_shipping_options o
WHERE o.store_id = $1
ORDER BY o.option_id;

-- name: StoreShippingOptionForUpdate :one
SELECT option_id, store_id, name, version, created_at, updated_at
FROM seller.store_shipping_options
WHERE store_id = $1 AND option_id = $2
FOR UPDATE;

-- name: CountStoreShippingOptions :one
SELECT count(*)::integer FROM seller.store_shipping_options WHERE store_id = $1;

-- name: InsertStoreShippingOption :one
INSERT INTO seller.store_shipping_options (store_id, name, version, created_at, updated_at)
VALUES (@store_id, @name, 1, @now, @now)
RETURNING option_id, store_id, name, version, created_at, updated_at;

-- name: UpdateStoreShippingOption :one
UPDATE seller.store_shipping_options
SET name = @name, version = version + 1, updated_at = @now
WHERE store_id = @store_id AND option_id = @option_id AND version = @expected_version
RETURNING option_id, store_id, name, version, created_at, updated_at;

-- name: DeleteStoreShippingOption :exec
DELETE FROM seller.store_shipping_options
WHERE store_id = @store_id AND option_id = @option_id;

-- name: ShippingOptionIDsInStore :many
SELECT option_id FROM seller.store_shipping_options
WHERE store_id = @store_id AND option_id = ANY(@option_ids::bigint[]);

-- name: ZonesLeftWithoutRateByOption :one
SELECT count(*)::integer FROM seller.shipping_rates r
WHERE r.option_id = @option_id
  AND NOT EXISTS (SELECT 1 FROM seller.shipping_rates o WHERE o.zone_id = r.zone_id AND o.option_id <> @option_id);

-- name: BumpProfilesUsingOption :execrows
UPDATE seller.shipping_profiles p
SET version = p.version + 1, updated_at = @now
WHERE p.store_id = @store_id
  AND p.profile_id IN (
      SELECT z.profile_id FROM seller.shipping_zones z
      JOIN seller.shipping_rates r ON r.zone_id = z.zone_id
      WHERE r.option_id = @option_id
  );
