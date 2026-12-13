package delegation

type Capability string

const (
	CapProductsRead    Capability = "products.read"
	CapProductsWrite   Capability = "products.write"
	CapProductsPublish Capability = "products.publish"
	CapOrdersRead      Capability = "orders.read"
)
