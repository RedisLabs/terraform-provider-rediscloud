package customtypes

// DistinctSetElements coalesces duplicate API values as SDKv2 TypeSet did.
// Terraform rejects duplicate elements when validating Framework sets.
func DistinctSetElements[T comparable](values []T) []T {
	seen := make(map[T]bool, len(values))
	distinct := make([]T, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			distinct = append(distinct, value)
			seen[value] = true
		}
	}
	return distinct
}
