package kms

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
	"google.golang.org/api/cloudkms/v1"
)

var (
	_ ephemeral.EphemeralResource              = &googleEphemeralKmsSecret{}
	_ ephemeral.EphemeralResourceWithConfigure = &googleEphemeralKmsSecret{}
)

func init() {
	registry.FrameworkEphemeralResource{
		Name:        "google_kms_secret",
		ProductName: "kms",
		Func:        GoogleEphemeralKmsSecret,
	}.Register()
}

func GoogleEphemeralKmsSecret() ephemeral.EphemeralResource {
	return &googleEphemeralKmsSecret{}
}

type googleEphemeralKmsSecret struct {
	providerConfig *transport_tpg.Config
}

type ephemeralKmsSecretModel struct {
	CryptoKey                   types.String `tfsdk:"crypto_key"`
	Ciphertext                  types.String `tfsdk:"ciphertext"`
	AdditionalAuthenticatedData types.String `tfsdk:"additional_authenticated_data"`
	Plaintext                   types.String `tfsdk:"plaintext"`
}

func (p *googleEphemeralKmsSecret) Metadata(ctx context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_kms_secret"
}

func (p *googleEphemeralKmsSecret) Schema(ctx context.Context, req ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Provides ephemeral access to secret data encrypted with Google Cloud KMS.",
		MarkdownDescription: "Provides ephemeral access to secret data encrypted with Google Cloud KMS.",
		Attributes: map[string]schema.Attribute{
			"crypto_key": schema.StringAttribute{
				Description:         "The id of the CryptoKey that will be used to decrypt the provided ciphertext. Accepted formats: {projectId}/{location}/{keyRingName}/{cryptoKeyName}, {location}/{keyRingName}/{cryptoKeyName} (uses the provider project), or projects/{projectId}/locations/{location}/keyRings/{keyRingName}/cryptoKeys/{cryptoKeyName}.",
				MarkdownDescription: "The id of the CryptoKey that will be used to decrypt the provided ciphertext. Accepted formats: `{projectId}/{location}/{keyRingName}/{cryptoKeyName}`, `{location}/{keyRingName}/{cryptoKeyName}` (uses the provider project), or `projects/{projectId}/locations/{location}/keyRings/{keyRingName}/cryptoKeys/{cryptoKeyName}`.",
				Required:            true,
			},
			"ciphertext": schema.StringAttribute{
				Description:         "The ciphertext to be decrypted, encoded in base64.",
				MarkdownDescription: "The ciphertext to be decrypted, encoded in base64.",
				Required:            true,
			},
			"additional_authenticated_data": schema.StringAttribute{
				Description:         "The additional authenticated data used for integrity checks during encryption and decryption, encoded in base64.",
				MarkdownDescription: "The additional authenticated data used for integrity checks during encryption and decryption, encoded in base64.",
				Optional:            true,
			},
			"plaintext": schema.StringAttribute{
				Description:         "Contains the result of decrypting the provided ciphertext.",
				MarkdownDescription: "Contains the result of decrypting the provided ciphertext.",
				Computed:            true,
				Sensitive:           true,
			},
		},
	}
}

func (p *googleEphemeralKmsSecret) Configure(ctx context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	pd, ok := req.ProviderData.(*transport_tpg.Config)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Ephemeral Resource Configure Type",
			fmt.Sprintf("Expected *transport_tpg.Config, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	p.providerConfig = pd
}

func (p *googleEphemeralKmsSecret) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	var data ephemeralKmsSecretModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	config := p.providerConfig
	userAgent := config.UserAgent

	cryptoKeyId, err := ParseKmsCryptoKeyId(data.CryptoKey.ValueString(), config)
	if err != nil {
		resp.Diagnostics.AddError("Error parsing crypto_key", err.Error())
		return
	}

	kmsDecryptRequest := &cloudkms.DecryptRequest{
		Ciphertext: data.Ciphertext.ValueString(),
	}

	if !data.AdditionalAuthenticatedData.IsNull() {
		kmsDecryptRequest.AdditionalAuthenticatedData = data.AdditionalAuthenticatedData.ValueString()
	}

	kmsClient := NewClientWithCtx(ctx, config, userAgent)
	if kmsClient == nil {
		resp.Diagnostics.AddError("Error creating KMS client", "Failed to instantiate Google Cloud KMS client.")
		return
	}

	decryptCall := kmsClient.Projects.Locations.KeyRings.CryptoKeys.Decrypt(cryptoKeyId.CryptoKeyId(), kmsDecryptRequest)
	if config.UserProjectOverride {
		billingProject := cryptoKeyId.KeyRingId.Project
		if config.BillingProject != "" {
			billingProject = config.BillingProject
		}
		decryptCall.Header().Set("X-Goog-User-Project", billingProject)
	}

	decryptResponse, err := decryptCall.Context(ctx).Do()
	if err != nil {
		resp.Diagnostics.AddError("Error decrypting ciphertext", err.Error())
		return
	}

	plaintext, err := base64.StdEncoding.DecodeString(decryptResponse.Plaintext)
	if err != nil {
		resp.Diagnostics.AddError("Error decoding base64 response", err.Error())
		return
	}

	data.Plaintext = types.StringValue(string(plaintext))
	resp.Diagnostics.Append(resp.Result.Set(ctx, &data)...)
}
