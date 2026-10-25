package domain

// ModelMetadata stores presentation and new-dispatch admission separately from
// provider configuration, immutable quotes and existing runtime attempts.
type ModelMetadata struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Modality string `json:"modality"`
	Name     string `json:"name"`
	Summary  string `json:"summary"`
	Tags     string `json:"tags"`
	Status   int    `json:"status"`
	Vendor   string `json:"vendor"`
	Endpoint string `json:"endpoint"`
	Upstream string `json:"upstream"`
}
