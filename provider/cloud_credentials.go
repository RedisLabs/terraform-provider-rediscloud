package provider

import (
	"os"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The two halves of the mux and the Iris services must authenticate with the same
// Cloud key and secret, so each half resolves them once, here, and hands the result
// to every client it builds. A client that reads the environment again for itself
// would pick another credential whenever the configuration sets a value to the
// empty string.

// resolveCloudCredential returns the value of one Cloud credential. A configured
// value replaces the environment variable even when it is empty, because setting
// the argument to "" is how a configuration refuses an inherited credential.
// configured is nil when the provider block does not set the argument.
func resolveCloudCredential(configured *string, env string) string {
	if configured != nil {
		return *configured
	}
	return os.Getenv(env)
}

// frameworkConfigured returns the value of a Framework provider argument, or nil
// when the configuration leaves it unset.
func frameworkConfigured(value types.String) *string {
	if value.IsNull() {
		return nil
	}
	configured := value.ValueString()
	return &configured
}

// sdkConfigured returns the value of an SDK provider argument, or nil when the
// configuration leaves it unset. The SDK's own accessors return "" for both an
// unset and an empty argument, so the raw configuration tells them apart.
func sdkConfigured(d *schema.ResourceData, name string) *string {
	if raw := d.GetRawConfig(); !raw.IsNull() && raw.IsKnown() && raw.Type().IsObjectType() && raw.Type().HasAttribute(name) {
		value := raw.GetAttr(name)
		if value.IsNull() || !value.IsKnown() {
			return nil
		}
		configured := value.AsString()
		return &configured
	}
	// Without a raw configuration, as in unit tests that build the data directly,
	// an empty value cannot be told apart from an unset one.
	if configured := d.Get(name).(string); configured != "" {
		return &configured
	}
	return nil
}
