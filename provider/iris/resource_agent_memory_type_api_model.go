package iris

type agentMemoryTypeCreateRequest struct {
	Description        *string           `json:"description,omitempty"`
	ExtractionStrategy *memoryExtraction `json:"extractionStrategy,omitempty"`
	Fields             []memoryField     `json:"fields,omitempty"`
	Name               *string           `json:"name,omitempty"`
}
type agentMemoryTypeUpdateRequest struct {
	ExtractionStrategy *memoryExtraction `json:"extractionStrategy,omitempty"`
	ExpectedRevision   string            `json:"expectedRevision"`
}
type agentMemoryTypeResponse struct {
	Description        *string           `json:"description"`
	ExtractionStrategy *memoryExtraction `json:"extractionStrategy"`
	Fields             []memoryField     `json:"fields"`
	Name               *string           `json:"name"`
	Revision           *string           `json:"revision"`
}
