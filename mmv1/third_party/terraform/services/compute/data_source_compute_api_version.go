package compute

// computeDataSourceApiVersion is the Compute Engine interface-based versioning
// (IBV) API version sent by handwritten compute data sources and actions that
// call the API directly. Requests using it must be sent to
// transport_tpg.VersionedUrl(Product, config).
const computeDataSourceApiVersion = "2026-11-01"
