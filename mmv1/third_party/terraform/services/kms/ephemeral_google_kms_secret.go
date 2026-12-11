// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0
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

func (p *googleEphemeralKmsSecret) Metadata(ctx context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_kms_secret"
}

type ephemeralKmsSecretModel struct {
	CryptoKey                   types.String `tfsdk:"crypto_key"`
	Ciphertext                  types.String `tfsdk:"ciphertext"`
	AdditionalAuthenticatedData types.String `tfsdk:"additional_authenticated_data"`
	Plaintext                   types.String `tfsdk:"plaintext"`
}

func (p *googleEphemeralKmsSecret) Schema(ctx context.Context, req ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Decrypts secret data with Google Cloud KMS without storing the plaintext in Terraform state.",
		MarkdownDescription: "Decrypts secret data with Google Cloud KMS without storing the plaintext in Terraform state.",
		Attributes: map[string]schema.Attribute{
			// Arguments
			"crypto_key": schema.StringAttribute{
				Description: "The id of the CryptoKey that will be used to decrypt the provided ciphertext. This is represented by the format `{projectId}/{location}/{keyRingName}/{cryptoKeyName}`.",
				Required:    true,
			},
			"ciphertext": schema.StringAttribute{
				Description: "The ciphertext to be decrypted, encoded in base64.",
				Required:    true,
			},
			"additional_authenticated_data": schema.StringAttribute{
				Description: "The additional authenticated data used for integrity checks during encryption and decryption, encoded in base64.",
				Optional:    true,
			},
			// Attributes
			"plaintext": schema.StringAttribute{
				Description: "Contains the result of decrypting the provided ciphertext.",
				Computed:    true,
				Sensitive:   true,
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

	// Required for accessing userAgent and passing as an argument into NewClientWithCtx
	p.providerConfig = pd
}

func (p *googleEphemeralKmsSecret) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	var data ephemeralKmsSecretModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if p.providerConfig == nil {
		resp.Diagnostics.AddError(
			"Unconfigured Provider",
			"Expected configured provider data, got nil. Please report this issue to the provider developers.",
		)
		return
	}

	config := p.providerConfig
	userAgent := p.providerConfig.UserAgent

	cryptoKeyId, err := ParseKmsCryptoKeyId(data.CryptoKey.ValueString(), config)
	if err != nil {
		resp.Diagnostics.AddError("Error parsing KMS crypto key ID", err.Error())
		return
	}

	kmsDecryptRequest := &cloudkms.DecryptRequest{
		Ciphertext: data.Ciphertext.ValueString(),
	}

	if !data.AdditionalAuthenticatedData.IsNull() && !data.AdditionalAuthenticatedData.IsUnknown() {
		kmsDecryptRequest.AdditionalAuthenticatedData = data.AdditionalAuthenticatedData.ValueString()
	}

	client := NewClientWithCtx(ctx, config, userAgent)
	if client == nil {
		resp.Diagnostics.AddError("Error creating KMS client", "Failed to instantiate Google Cloud KMS client.")
		return
	}

	decryptResponse, err := client.Projects.Locations.KeyRings.CryptoKeys.Decrypt(cryptoKeyId.CryptoKeyId(), kmsDecryptRequest).Do()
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
	resp.Diagnostics.Append(resp.Result.Set(ctx, data)...)
}
