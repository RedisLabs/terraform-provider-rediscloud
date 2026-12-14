package iris

type agentMemoryCreateRequest struct {
	Database           memoryDatabase     `json:"database"`
	CustomMemoryTypes  []memoryCustomType `json:"customMemoryTypes,omitempty"`
	ExtractionStrategy *string            `json:"extractionStrategy,omitempty"`
	agentMemorySettings
}
type agentMemorySettings struct {
	ExtractionCadence        *memoryCadence        `json:"extractionCadence,omitempty"`
	LongTermMemory           *longTermMemoryConfig `json:"longTermMemory,omitempty"`
	LongTermMemoryExclusions *memoryExclusions     `json:"longTermMemoryExclusions,omitempty"`
	Name                     *string               `json:"name,omitempty"`
	Ownership                *memoryOwnership      `json:"ownership,omitempty"`
	ShortMemory              *memoryTTL            `json:"shortMemory,omitempty"`
	Summarization            *memorySummarization  `json:"summarization,omitempty"`
}
type agentMemoryResponse struct {
	CreatedAt          *string          `json:"createdAt"`
	Database           *memoryDatabase  `json:"database"`
	Endpoints          []memoryEndpoint `json:"endpoints"`
	ExtractionStrategy *string          `json:"extractionStrategy"`
	Failure            *memoryFailure   `json:"failure"`
	State              *string          `json:"state"`
	StoreID            *string          `json:"storeId"`
	SubscriptionID     *string          `json:"subscriptionId"`
	agentMemorySettings
}
