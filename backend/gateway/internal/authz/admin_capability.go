package authz

type AdminCapability string

const (
	AdminCapStorefrontRead AdminCapability = "storefront.read"

	AdminCapStorefrontWrite AdminCapability = "storefront.write"

	AdminCapProductsRead AdminCapability = "products.read"

	AdminCapProductsWrite AdminCapability = "products.write"

	AdminCapProductsPublish AdminCapability = "products.publish"

	AdminCapPostsRead AdminCapability = "posts.read"

	AdminCapPostsWrite AdminCapability = "posts.write"

	AdminCapPostsPublish AdminCapability = "posts.publish"

	AdminCapOrdersRead AdminCapability = "orders.read"

	AdminCapMediaUpload AdminCapability = "media.upload"
)

var AllAdminCapabilities = []AdminCapability{
	AdminCapStorefrontRead,
	AdminCapStorefrontWrite,
	AdminCapProductsRead,
	AdminCapProductsWrite,
	AdminCapProductsPublish,
	AdminCapPostsRead,
	AdminCapPostsWrite,
	AdminCapPostsPublish,
	AdminCapOrdersRead,
	AdminCapMediaUpload,
}

func IsKnownAdmin(cap AdminCapability) bool {
	for _, c := range AllAdminCapabilities {
		if c == cap {
			return true
		}
	}
	return false
}

var adminCapabilityDependencies = map[AdminCapability][]AdminCapability{
	AdminCapStorefrontRead:  {},
	AdminCapStorefrontWrite: {AdminCapStorefrontRead},
	AdminCapProductsRead:    {},
	AdminCapProductsWrite:   {AdminCapProductsRead},
	AdminCapProductsPublish: {AdminCapProductsRead, AdminCapProductsWrite},
	AdminCapPostsRead:       {},
	AdminCapPostsWrite:      {AdminCapPostsRead},
	AdminCapPostsPublish:    {AdminCapPostsRead, AdminCapPostsWrite},
	AdminCapOrdersRead:      {},
	AdminCapMediaUpload:     {},
}

const (
	AdminCapRiskLow    = "low"
	AdminCapRiskMedium = "medium"
	AdminCapRiskHigh   = "high"
)

var adminCapabilityRisks = map[AdminCapability]string{
	AdminCapStorefrontRead:  AdminCapRiskLow,
	AdminCapStorefrontWrite: AdminCapRiskMedium,
	AdminCapProductsRead:    AdminCapRiskLow,
	AdminCapProductsWrite:   AdminCapRiskMedium,
	AdminCapProductsPublish: AdminCapRiskHigh,
	AdminCapPostsRead:       AdminCapRiskLow,
	AdminCapPostsWrite:      AdminCapRiskMedium,
	AdminCapPostsPublish:    AdminCapRiskHigh,
	AdminCapOrdersRead:      AdminCapRiskHigh,
	AdminCapMediaUpload:     AdminCapRiskLow,
}

func AdminCapabilityDependsOn(cap AdminCapability) []AdminCapability {
	deps := adminCapabilityDependencies[cap]
	out := make([]AdminCapability, len(deps))
	copy(out, deps)
	return out
}

func AdminCapabilityRisk(cap AdminCapability) string {
	return adminCapabilityRisks[cap]
}

func MissingAdminCapabilityDependencies(caps []AdminCapability) []AdminCapability {
	have := make(map[AdminCapability]struct{}, len(caps))
	for _, c := range caps {
		have[c] = struct{}{}
	}

	missing := make(map[AdminCapability]struct{})
	queue := append([]AdminCapability(nil), caps...)
	visited := make(map[AdminCapability]struct{}, len(caps))
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if _, seen := visited[cur]; seen {
			continue
		}
		visited[cur] = struct{}{}
		for _, dep := range adminCapabilityDependencies[cur] {
			if _, ok := have[dep]; !ok {
				missing[dep] = struct{}{}
			}
			queue = append(queue, dep)
		}
	}

	out := make([]AdminCapability, 0, len(missing))
	for _, c := range AllAdminCapabilities {
		if _, ok := missing[c]; ok {
			out = append(out, c)
		}
	}
	return out
}
