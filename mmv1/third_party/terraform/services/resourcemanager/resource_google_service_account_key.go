package resourcemanager

import (
	"fmt"
	"log"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/services/iambeta"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/customdiff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	iam "google.golang.org/api/iam/v1"
)

func ResourceGoogleServiceAccountKey() *schema.Resource {
	return &schema.Resource{
		Create: resourceGoogleServiceAccountKeyCreate,
		Read:   resourceGoogleServiceAccountKeyRead,
		Update: resourceGoogleServiceAccountKeyUpdate,
		Delete: resourceGoogleServiceAccountKeyDelete,

		Identity: &schema.ResourceIdentity{
			Version: 1,
			SchemaFunc: func() map[string]*schema.Schema {
				return map[string]*schema.Schema{
					"name": {
						Type:              schema.TypeString,
						RequiredForImport: true,
					},
				}
			},
		},

		CustomizeDiff: customdiff.All(
			tpgresource.DefaultProviderDeletionPolicy("DELETE"),
		),

		Schema: map[string]*schema.Schema{
			// Required
			"service_account_id": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: `The ID of the parent service account of the key. This can be a string in the format {ACCOUNT} or projects/{PROJECT_ID}/serviceAccounts/{ACCOUNT}, where {ACCOUNT} is the email address or unique id of the service account. If the {ACCOUNT} syntax is used, the project will be inferred from the provider's configuration.`,
			},
			// Optional
			"key_algorithm": {
				Type:         schema.TypeString,
				Default:      "KEY_ALG_RSA_2048",
				Optional:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringInSlice([]string{"KEY_ALG_UNSPECIFIED", "KEY_ALG_RSA_1024", "KEY_ALG_RSA_2048"}, false),
				Description:  `The algorithm used to generate the key, used only on create. KEY_ALG_RSA_2048 is the default algorithm. Valid values are: "KEY_ALG_RSA_1024", "KEY_ALG_RSA_2048".`,
			},
			"private_key_type": {
				Type:         schema.TypeString,
				Default:      "TYPE_GOOGLE_CREDENTIALS_FILE",
				Optional:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringInSlice([]string{"TYPE_UNSPECIFIED", "TYPE_PKCS12_FILE", "TYPE_GOOGLE_CREDENTIALS_FILE"}, false),
			},
			"public_key_type": {
				Type:         schema.TypeString,
				Default:      "TYPE_X509_PEM_FILE",
				Optional:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringInSlice([]string{"TYPE_NONE", "TYPE_X509_PEM_FILE", "TYPE_RAW_PUBLIC_KEY"}, false),
			},
			"public_key_data": {
				Type:          schema.TypeString,
				Optional:      true,
				ForceNew:      true,
				ConflictsWith: []string{"key_algorithm", "private_key_type"},
				Description:   `A field that allows clients to upload their own public key. If set, use this public key data to create a service account key for given service account. Please note, the expected format for this field is a base64 encoded X509_PEM.`,
			},
			"keepers": {
				Description: "Arbitrary map of values that, when changed, will trigger recreation of resource.",
				Type:        schema.TypeMap,
				Optional:    true,
				ForceNew:    true,
			},
			"disabled": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: `Whether the service account key is disabled. Defaults to false.`,
			},
			// Computed
			"name": {
				Type:        schema.TypeString,
				Computed:    true,
				ForceNew:    true,
				Description: `The name used for this key pair`,
			},
			"public_key": {
				Type:        schema.TypeString,
				Computed:    true,
				ForceNew:    true,
				Description: `The public key, base64 encoded`,
			},
			"private_key": {
				Type:        schema.TypeString,
				Computed:    true,
				Sensitive:   true,
				Description: `The private key in JSON format, base64 encoded. This is what you normally get as a file when creating service account keys through the CLI or web console. This is only populated when creating a new key.`,
			},
			"valid_after": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `The key can be used after this timestamp. A timestamp in RFC3339 UTC "Zulu" format, accurate to nanoseconds. Example: "2014-10-02T15:01:23.045123456Z".`,
			},
			"valid_before": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `The key can be used before this timestamp. A timestamp in RFC3339 UTC "Zulu" format, accurate to nanoseconds. Example: "2014-10-02T15:01:23.045123456Z".`,
			},
			"key_origin": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `The key origin.`,
			},
			"key_type": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `The key type.`,
			},
			"disable_reason": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `If the key is disabled, it may have a disable_reason describing why it was disabled.`,
			},
			"extended_status": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `Extended status provides permanent information about a service account key. For example, if this key was detected as exposed or compromised, that information will remain for the lifetime of the key in extended_status.`,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"key": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `The key for this extended status.`,
						},
						"value": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `The value for the extended status.`,
						},
					},
				},
			},
			//UDP schema start
			"deletion_policy": tpgresource.DeletionPolicySchemaEntry("DELETE"),
			//UDP schema end
		},
		UseJSONNumber: true,
	}
}

func resourceGoogleServiceAccountKeyCreate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	serviceAccountName, err := tpgresource.ServiceAccountFQN(d.Get("service_account_id").(string), d, config)
	if err != nil {
		return err
	}

	var sak *iam.ServiceAccountKey

	if d.Get("public_key_data").(string) != "" {
		ru := &iam.UploadServiceAccountKeyRequest{
			PublicKeyData: d.Get("public_key_data").(string),
		}
		sak, err = iambeta.NewClient(config, userAgent).Projects.ServiceAccounts.Keys.Upload(serviceAccountName, ru).Do()
		if err != nil {
			return fmt.Errorf("Error creating service account key: %s", err)
		}
	} else {
		rc := &iam.CreateServiceAccountKeyRequest{
			KeyAlgorithm:   d.Get("key_algorithm").(string),
			PrivateKeyType: d.Get("private_key_type").(string),
		}
		sak, err = iambeta.NewClient(config, userAgent).Projects.ServiceAccounts.Keys.Create(serviceAccountName, rc).Do()
		if err != nil {
			return fmt.Errorf("Error creating service account key: %s", err)
		}
	}

	d.SetId(sak.Name)
	if err := tpgresource.SetResourceIdentityAttributes(d, map[string]interface{}{
		"name": sak.Name,
	}); err != nil {
		return err
	}
	// Data only available on create.
	if err := d.Set("valid_after", sak.ValidAfterTime); err != nil {
		return fmt.Errorf("Error setting valid_after: %s", err)
	}
	if err := d.Set("valid_before", sak.ValidBeforeTime); err != nil {
		return fmt.Errorf("Error setting valid_before: %s", err)
	}
	if err := d.Set("private_key", sak.PrivateKeyData); err != nil {
		return fmt.Errorf("Error setting private_key: %s", err)
	}

	err = ServiceAccountKeyWaitTime(iambeta.NewClient(config, userAgent).Projects.ServiceAccounts.Keys, d.Id(), d.Get("public_key_type").(string), "Creating Service account key", 4*time.Minute, config.SleepUnit)
	if err != nil {
		return err
	}

	// We can't guarantee complete consistency even after waiting on
	// the results, so sleep for some additional time to reduce the
	// likelihood of eventual consistency failures.
	time.Sleep(10 * config.SleepUnit)

	if d.Get("disabled").(bool) {
		_, err = iambeta.NewClient(config, userAgent).Projects.ServiceAccounts.Keys.Disable(d.Id(), &iam.DisableServiceAccountKeyRequest{}).Do()
		if err != nil {
			return fmt.Errorf("Error disabling service account key: %s", err)
		}

		err = transport_tpg.PollingWaitTime(
			resourceServiceAccountKeyPollRead(d, meta),
			pollCheckServiceAccountKeyDisabled(true),
			"Disabling Service Account Key",
			1*time.Minute,
			3, // Number of consecutive occurrences.
			config.SleepUnit,
		)
		if err != nil {
			return err
		}

		time.Sleep(5 * config.SleepUnit)
	}

	return resourceGoogleServiceAccountKeyRead(d, meta)
}

func resourceGoogleServiceAccountKeyRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	publicKeyType := d.Get("public_key_type").(string)

	// Confirm the service account key exists
	sak, err := iambeta.NewClient(config, userAgent).Projects.ServiceAccounts.Keys.Get(d.Id()).PublicKeyType(publicKeyType).Do()
	if err != nil {
		if err = transport_tpg.HandleNotFoundError(err, d, fmt.Sprintf("Service Account Key %q", d.Id())); err == nil {
			return nil
		} else {
			// This resource also returns 403 when it's not found.
			if transport_tpg.IsGoogleApiErrorWithCode(err, 403) {
				log.Printf("[DEBUG] Got a 403 error trying to read service account key %s, assuming it's gone.", d.Id())
				d.SetId("")
				return nil
			} else {
				return err
			}
		}
	}

	if err := flattenServiceAccountKey(d, config, sak); err != nil {
		return err
	}

	return tpgresource.SetResourceIdentityAttributes(d, map[string]interface{}{
		"name": sak.Name,
	})
}

func flattenServiceAccountKey(d *schema.ResourceData, config *transport_tpg.Config, sak *iam.ServiceAccountKey) error {
	if err := d.Set("name", sak.Name); err != nil {
		return fmt.Errorf("Error setting name: %s", err)
	}
	if err := d.Set("key_algorithm", sak.KeyAlgorithm); err != nil {
		return fmt.Errorf("Error setting key_algorithm: %s", err)
	}
	if err := d.Set("public_key", sak.PublicKeyData); err != nil {
		return fmt.Errorf("Error setting public_key: %s", err)
	}
	if sak.ValidAfterTime != "" {
		if err := d.Set("valid_after", sak.ValidAfterTime); err != nil {
			return fmt.Errorf("Error setting valid_after: %s", err)
		}
	}
	if sak.ValidBeforeTime != "" {
		if err := d.Set("valid_before", sak.ValidBeforeTime); err != nil {
			return fmt.Errorf("Error setting valid_before: %s", err)
		}
	}
	if err := d.Set("key_origin", sak.KeyOrigin); err != nil {
		return fmt.Errorf("Error setting key_origin: %s", err)
	}
	if err := d.Set("key_type", sak.KeyType); err != nil {
		return fmt.Errorf("Error setting key_type: %s", err)
	}
	if err := d.Set("disabled", sak.Disabled); err != nil {
		return fmt.Errorf("Error setting disabled: %s", err)
	}
	if err := d.Set("disable_reason", sak.DisableReason); err != nil {
		return fmt.Errorf("Error setting disable_reason: %s", err)
	}
	if err := d.Set("extended_status", flattenServiceAccountKeyExtendedStatus(sak.ExtendedStatus)); err != nil {
		return fmt.Errorf("Error setting extended_status: %s", err)
	}

	if err := tpgresource.DeletionPolicyReadDefault(d, config, "DELETE"); err != nil {
		return err
	}

	return nil
}

func flattenServiceAccountKeyExtendedStatus(extendedStatus []*iam.ExtendedStatus) []interface{} {
	if len(extendedStatus) == 0 {
		return nil
	}
	transformed := make([]interface{}, 0, len(extendedStatus))
	for _, item := range extendedStatus {
		if item == nil {
			continue
		}
		transformed = append(transformed, map[string]interface{}{
			"key":   item.Key,
			"value": item.Value,
		})
	}
	return transformed
}

func resourceServiceAccountKeyPollRead(d *schema.ResourceData, meta interface{}) transport_tpg.PollReadFunc {
	return func() (map[string]interface{}, error) {
		config := meta.(*transport_tpg.Config)
		userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
		if err != nil {
			return nil, err
		}

		publicKeyType := d.Get("public_key_type").(string)
		sak, err := iambeta.NewClient(config, userAgent).Projects.ServiceAccounts.Keys.Get(d.Id()).PublicKeyType(publicKeyType).Do()
		if err != nil {
			return nil, err
		}

		return map[string]interface{}{
			"disabled": sak.Disabled,
		}, nil
	}
}

func pollCheckServiceAccountKeyDisabled(expected bool) transport_tpg.PollCheckResponseFunc {
	return func(resp map[string]interface{}, respErr error) transport_tpg.PollResult {
		if respErr != nil {
			return transport_tpg.ErrorPollResult(respErr)
		}
		if resp == nil {
			return transport_tpg.ErrorPollResult(fmt.Errorf("Polling did not return a response"))
		}
		current, ok := resp["disabled"].(bool)
		if !ok {
			return transport_tpg.ErrorPollResult(fmt.Errorf("Field 'disabled' was not included in the response"))
		}
		if current != expected {
			return transport_tpg.PendingStatusPollResult(
				fmt.Sprintf("Field 'disabled' is not updated. Expected %t but was %t", expected, current))
		}
		return transport_tpg.SuccessPollResult()
	}
}

func resourceGoogleServiceAccountKeyUpdate(d *schema.ResourceData, meta interface{}) error {
	if tpgresource.DeletionPolicyPreUpdate(d, ResourceGoogleServiceAccountKey) {
		return ResourceGoogleServiceAccountKey().Read(d, meta)
	}

	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	if d.HasChange("disabled") {
		disabled := d.Get("disabled").(bool)
		if disabled {
			_, err = iambeta.NewClient(config, userAgent).Projects.ServiceAccounts.Keys.Disable(d.Id(), &iam.DisableServiceAccountKeyRequest{}).Do()
			if err != nil {
				return fmt.Errorf("Error disabling service account key: %s", err)
			}
		} else {
			_, err = iambeta.NewClient(config, userAgent).Projects.ServiceAccounts.Keys.Enable(d.Id(), &iam.EnableServiceAccountKeyRequest{}).Do()
			if err != nil {
				return fmt.Errorf("Error enabling service account key: %s", err)
			}
		}

		err = transport_tpg.PollingWaitTime(
			resourceServiceAccountKeyPollRead(d, meta),
			pollCheckServiceAccountKeyDisabled(disabled),
			"Updating Service Account Key",
			1*time.Minute,
			3, // Number of consecutive occurrences.
			config.SleepUnit,
		)
		if err != nil {
			return err
		}

		// This API is meant to be synchronous, but in practice it can return the old value
		// briefly due to eventual consistency.
		time.Sleep(5 * config.SleepUnit)
	}

	return resourceGoogleServiceAccountKeyRead(d, meta)
}

func resourceGoogleServiceAccountKeyDelete(d *schema.ResourceData, meta interface{}) error {

	if ok, err := tpgresource.DeletionPolicyPreDelete(d); err != nil {
		return err
	} else if ok {
		return nil
	}

	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	_, err = iambeta.NewClient(config, userAgent).Projects.ServiceAccounts.Keys.Delete(d.Id()).Do()

	if err != nil {
		if err = transport_tpg.HandleNotFoundError(err, d, fmt.Sprintf("Service Account Key %q", d.Id())); err == nil {
			return nil
		} else {
			// This resource also returns 403 when it's not found.
			if transport_tpg.IsGoogleApiErrorWithCode(err, 403) {
				log.Printf("[DEBUG] Got a 403 error trying to read service account key %s, assuming it's gone.", d.Id())
				d.SetId("")
				return nil
			} else {
				return err
			}
		}
	}

	d.SetId("")
	return nil
}

func init() {
	registry.Schema{
		Name:        "google_service_account_key",
		ProductName: "resourcemanager",
		Type:        registry.SchemaTypeResource,
		Schema:      ResourceGoogleServiceAccountKey(),
	}.Register()
}
