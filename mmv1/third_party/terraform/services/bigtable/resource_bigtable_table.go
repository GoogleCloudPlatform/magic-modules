package bigtable

import (
	"context"
	"fmt"
	"log"
	"reflect"
	"strings"
	"time"

	"cloud.google.com/go/bigtable"
	"cloud.google.com/go/bigtable/admin/apiv2/adminpb"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/customdiff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
	"github.com/hashicorp/terraform-provider-google/google/verify"
)

func familyHash(v interface{}) int {
	m := v.(map[string]interface{})
	cf := m["family"].(string)
	t, err := getType(m["type"])
	if err != nil {
		panic(err)
	}
	if t == nil {
		// no specified type.
		return tpgresource.Hashcode(cf)
	}
	b, err := bigtable.MarshalJSON(t)
	if err != nil {
		panic(err)
	}
	return tpgresource.Hashcode(cf + string(b))
}

func ResourceBigtableTable() *schema.Resource {
	return &schema.Resource{
		Create: resourceBigtableTableCreate,
		Read:   resourceBigtableTableRead,
		Update: resourceBigtableTableUpdate,
		Delete: resourceBigtableTableDestroy,

		Importer: &schema.ResourceImporter{
			State: resourceBigtableTableImport,
		},

		// Set a longer timeout for table creation as adding column families can be slow.
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(45 * time.Minute),
			Update: schema.DefaultTimeout(20 * time.Minute),
		},

		CustomizeDiff: customdiff.All(
			tpgresource.DefaultProviderDeletionPolicy("DELETE"),
			tpgresource.DefaultProviderProject,
			abpDiffFunc,
		),
		// ----------------------------------------------------------------------
		// IMPORTANT: Do not add any additional ForceNew fields to this resource.
		// Destroying/recreating tables can lead to data loss for users.
		// ----------------------------------------------------------------------
		Schema: map[string]*schema.Schema{
			"name": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: `The name of the table. Must be 1-50 characters and must only contain hyphens, underscores, periods, letters and numbers.`,
			},

			"column_family": {
				Type:        schema.TypeSet,
				Optional:    true,
				Description: `A group of columns within a table which share a common configuration. This can be specified multiple times.`,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"family": {
							Type:        schema.TypeString,
							Required:    true,
							Description: `The name of the column family.`,
						},
						"type": {
							Type:             schema.TypeString,
							Optional:         true,
							Description:      `The type of the column family.`,
							DiffSuppressFunc: typeDiffFunc,
						},
					},
				},
				Set: familyHash,
			},

			"instance_name": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				DiffSuppressFunc: tpgresource.CompareResourceNames,
				Description:      `The name of the Bigtable instance.`,
			},

			"split_keys": {
				Type:        schema.TypeList,
				Optional:    true,
				ForceNew:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: `A list of predefined keys to split the table on. !> Warning: Modifying the split_keys of an existing table will cause Terraform to delete/recreate the entire google_bigtable_table resource.`,
			},

			"project": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				ForceNew:    true,
				Description: `The ID of the project in which the resource belongs. If it is not provided, the provider project is used.`,
			},

			"deletion_protection": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringInSlice([]string{"PROTECTED", "UNPROTECTED"}, false),
				Elem:         &schema.Schema{Type: schema.TypeString},
				Description:  `A field to make the table protected against data loss i.e. when set to PROTECTED, deleting the table, the column families in the table, and the instance containing the table would be prohibited. If not provided, currently deletion protection will be set to UNPROTECTED as it is the API default value.`,
			},

			"change_stream_retention": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: verify.ValidateDuration(),
				Description:  `Duration to retain change stream data for the table. Set to 0 to disable. Must be between 1 and 7 days.`,
			},

			"automated_backup_policy": {
				Type:     schema.TypeSet,
				Optional: true,
				Computed: true,
				MaxItems: 1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"retention_period": {
							Type:         schema.TypeString,
							Optional:     true,
							Computed:     true,
							ValidateFunc: verify.ValidateDuration(),
							Description:  `How long the automated backups should be retained.`,
						},
						"frequency": {
							Type:         schema.TypeString,
							Optional:     true,
							Computed:     true,
							ValidateFunc: verify.ValidateDuration(),
							Description:  `How frequently automated backups should occur.`,
						},
						"locations": {
							Type:     schema.TypeList,
							Optional: true,
							Computed: true,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Description: `A list of Cloud Bigtable zones where automated backups are allowed to be created. If empty, automated backups will be created in all zones of the instance. Locations are in the format projects/{project}/locations/{zone}. This field can only be set for tables in Enterprise Plus instances.`,
						},
						"keep_hot_duration": {
							Type:         schema.TypeString,
							Optional:     true,
							ValidateFunc: verify.ValidateDuration(),
							Description:  `The amount of time that the automated backups remain hot. If specified, the backups created by this policy are HOT backups. If not specified, the backups are STANDARD backups. The value must be at least 24 hours and at most 10 days, and cannot exceed the policy's retention_period. Only SSD instances support HOT automated backups.`,
						},
					},
				},
				Description: `Defines an automated backup policy for a table, specified by Retention Period and Frequency. To _create_ a table with automated backup disabled, either omit the automated_backup_policy argument, or set both Retention Period and Frequency properties to "0". To disable automated backup on an _existing_ table that has automated backup enabled, set _both_ Retention Period and Frequency properties to "0". When updating an existing table, to modify the Retention Period or Frequency properties of the resource's automated backup policy, set the respective property to a non-zero value. If the automated_backup_policy argument is not provided in the configuration on update, the resource's automated backup policy will _not_ be modified.`,
			},
			"granularity": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringInSlice([]string{"MILLIS", "MICROS"}, false),
				Description:  `The granularity (i.e. MILLIS or MICROS) at which timestamps are stored in this table. Timestamps not matching the granularity will be rejected. If unspecified at creation time, the value will be set to MILLIS. MICROS is only allowed on ENTERPRISE_PLUS instances. Possible values: ["MILLIS", "MICROS"]. !> Warning: Modifying the granularity of an existing table will cause Terraform to delete/recreate the entire google_bigtable_table resource.`,
			},
			"row_key_schema": {
				Type:             schema.TypeString,
				Optional:         true,
				DiffSuppressFunc: typeDiffFunc,
				Description: `Defines the row key schema of a table. To create or update a table with a row key schema, specify this argument.
					Note that in-place update is not supported, and any in-place modification to the schema will lead to failure.
				    To update a schema, please clear it (by omitting the field), and update the resource again with a new schema.\n
					
					The schema must be a valid JSON encoded string representing a Type's struct protobuf message. Note that for bytes sequence (like delimited_bytes.delimiter)
					the delimiter must be base64 encoded. For example, if you want to set a delimiter to a single byte character "#", it should be set to "Iw==", which is the base64 encoding of the byte sequence "#".`,
			},
			"tiered_storage_config": {
				Type:     schema.TypeList,
				Optional: true,
				MaxItems: 1,
				Description: `Config for tiered storage. A valid config must have a
				valid TieredStorageRule. Otherwise the whole TieredStorageConfig must be
				unset. By default all data is stored in the SSD tier (only SSD instances
				can configure tiered storage).`,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"infrequent_access": {
							Type:     schema.TypeList,
							Required: true,
							MaxItems: 1,
							Description: `Rule to specify what data is stored in the
							infrequent access(IA) tier. The IA tier allows storing more data
							per node with reduced performance.`,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"include_if_older_than": {
										Type:             schema.TypeString,
										Required:         true,
										ValidateFunc:     verify.ValidateDuration(),
										DiffSuppressFunc: durationDiffSuppress,
										Description:      `Include data older than the given age. Must be at least 30 days.`,
									},
								},
							},
						},
					},
				},
			},
			"ignore_warnings": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: `A boolean flag to ignore warnings when enabling the tiered storage configuration.`,
			},
			//UDP schema start
			"deletion_policy": tpgresource.DeletionPolicySchemaEntry("DELETE"),
			//UDP schema end
		},
		UseJSONNumber: true,
	}
}

func typeDiffFunc(k, oldValue, newValue string, d *schema.ResourceData) bool {
	old, err := getType(oldValue)
	if err != nil {
		panic(fmt.Sprintf("old error: %v", err))
	}
	new, err := getType(newValue)
	if err != nil {
		panic(fmt.Sprintf("new error: %v", err))
	}
	return bigtable.Equal(old, new)
}

// The API uses nil to indicate disabled automated backups. Terraform uses nil
// during creation, or a zero-retention/frequency policy during updates, for the
// same purpose. This diff function recognizes these representations as equivalent,
// and also prevents spurious TypeSet diffs when Optional+Computed subfields
// (retention_period, frequency, locations) are omitted in configuration while
// Optional-only keep_hot_duration is unchanged.
func abpDiffFunc(ctx context.Context, diff *schema.ResourceDiff, meta interface{}) error {
	if !diff.HasChange("automated_backup_policy") {
		return nil
	}

	old, new := diff.GetChange("automated_backup_policy")
	oldAbpSet, ok := old.(*schema.Set)
	if !ok {
		return fmt.Errorf("error parsing old automated backup policy: %v", old)
	}
	newAbpSet, ok := new.(*schema.Set)
	if !ok {
		return fmt.Errorf("error parsing new automated backup policy: %v", new)
	}

	// If the state contains nil automated_backup_policy and configuration contains
	// automated_backup_policy with zeros, the two are equivalent
	if oldAbpSet.Len() == 0 && newAbpSet.Len() == 1 {
		newAbpMap := newAbpSet.List()[0].(map[string]interface{})
		if newAbpMap["retention_period"] == "0" && newAbpMap["frequency"] == "0" {
			log.Printf("[DEBUG] Suppressing diff for zero automated backup policy")
			diff.Clear("automated_backup_policy")
			return nil
		}
	}

	if oldAbpSet.Len() == 1 && newAbpSet.Len() == 1 {
		rawCfg := diff.GetRawConfig()
		if rawCfg.IsNull() || !rawCfg.IsKnown() || !rawCfg.Type().IsObjectType() || !rawCfg.Type().HasAttribute("automated_backup_policy") {
			return nil
		}
		abpVal := rawCfg.GetAttr("automated_backup_policy")
		if abpVal.IsNull() || !abpVal.IsKnown() || abpVal.LengthInt() != 1 {
			return nil
		}
		it := abpVal.ElementIterator()
		if !it.Next() {
			return nil
		}
		_, rawAbp := it.Element()
		if rawAbp.IsNull() || !rawAbp.IsKnown() || !rawAbp.Type().IsObjectType() || !rawAbp.IsWhollyKnown() {
			return nil
		}

		attrConfigured := func(name string) bool {
			if !rawAbp.Type().HasAttribute(name) {
				return false
			}
			return !rawAbp.GetAttr(name).IsNull()
		}

		oldAbp := oldAbpSet.List()[0].(map[string]interface{})
		newAbp := newAbpSet.List()[0].(map[string]interface{})

		retSame := !attrConfigured("retention_period") || oldAbp["retention_period"] == newAbp["retention_period"]
		freqSame := !attrConfigured("frequency") || oldAbp["frequency"] == newAbp["frequency"]
		locSame := !attrConfigured("locations") || reflect.DeepEqual(oldAbp["locations"], newAbp["locations"])
		khSame := oldAbp["keep_hot_duration"] == newAbp["keep_hot_duration"]

		if retSame && freqSame && locSame && khSame {
			log.Printf("[DEBUG] Suppressing spurious automated_backup_policy diff where all configured fields are unchanged")
			diff.Clear("automated_backup_policy")
		}
	}

	return nil
}

func durationDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
	if old == new {
		return true
	}
	oldDur, err := ParseDuration(old)
	if err != nil {
		return false
	}
	newDur, err := ParseDuration(new)
	if err != nil {
		return false
	}
	return oldDur == newDur
}

func resourceBigtableTableCreate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	ctx := context.Background()

	project, err := tpgresource.GetProject(d, config)
	if err != nil {
		return err
	}

	instanceName := tpgresource.GetResourceNameFromSelfLink(d.Get("instance_name").(string))
	tableAdminClient, err := NewClientFactory(config, userAgent).NewTableAdminClient()
	if err != nil {
		return fmt.Errorf("Error starting table admin client. %s", err)
	}
	if err := d.Set("instance_name", instanceName); err != nil {
		return fmt.Errorf("Error setting instance_name: %s", err)
	}

	defer tableAdminClient.Close()

	tableId := d.Get("name").(string)
	parent := fmt.Sprintf("projects/%s/instances/%s", project, instanceName)
	tbl := &adminpb.Table{}

	// Check if deletion protection is given
	// If not given, currently tbl.DeletionProtection will be set to false in the API
	deletionProtection := d.Get("deletion_protection")
	if deletionProtection == "PROTECTED" {
		tbl.DeletionProtection = true
	} else if deletionProtection == "UNPROTECTED" {
		tbl.DeletionProtection = false
	}

	if changeStreamRetention, ok := d.GetOk("change_stream_retention"); ok {
		retentionDur, err := time.ParseDuration(changeStreamRetention.(string))
		if err != nil {
			return fmt.Errorf("Error parsing change stream retention: %s", err)
		}
		if retentionDur != 0 {
			tbl.ChangeStreamConfig = &adminpb.ChangeStreamConfig{
				RetentionPeriod: durationpb.New(retentionDur),
			}
		}
	}

	if automatedBackupPolicyField, ok := d.GetOk("automated_backup_policy"); ok {
		automatedBackupPolicyElements := automatedBackupPolicyField.(*schema.Set).List()
		if len(automatedBackupPolicyElements) == 0 {
			return fmt.Errorf("Incomplete automated_backup_policy")
		} else {
			automatedBackupPolicy := automatedBackupPolicyElements[0].(map[string]interface{})
			abpRetentionPeriodField, retentionPeriodExists := automatedBackupPolicy["retention_period"]
			if !retentionPeriodExists {
				return fmt.Errorf("Automated backup policy retention period must be specified")
			}
			abpFrequencyField, frequencyExists := automatedBackupPolicy["frequency"]
			if !frequencyExists {
				return fmt.Errorf("Automated backup policy frequency must be specified")
			}
			abpRetentionPeriod, err := ParseDuration(abpRetentionPeriodField.(string))
			if err != nil {
				return fmt.Errorf("Error parsing automated backup policy retention period: %s", err)
			}
			abpFrequency, err := ParseDuration(abpFrequencyField.(string))
			if err != nil {
				return fmt.Errorf("Error parsing automated backup policy frequency: %s", err)
			}
			if abpFrequency != 0 && abpRetentionPeriod != 0 { // if fields are zero this indicates disable-on-create
				var locations []string
				if v, ok := automatedBackupPolicy["locations"]; ok {
					locations = tpgresource.ConvertStringArr(v.([]interface{}))
				}
				abp := &adminpb.Table_AutomatedBackupPolicy{
					RetentionPeriod: durationpb.New(abpRetentionPeriod),
					Frequency:       durationpb.New(abpFrequency),
					Locations:       locations,
				}
				if v, ok := automatedBackupPolicy["keep_hot_duration"]; ok && v.(string) != "" {
					abpKeepHotDuration, err := ParseDuration(v.(string))
					if err != nil {
						return fmt.Errorf("Error parsing automated backup policy keep hot duration: %s", err)
					}
					abp.KeepHotDuration = durationpb.New(abpKeepHotDuration)
				}
				tbl.AutomatedBackupConfig = &adminpb.Table_AutomatedBackupPolicy_{
					AutomatedBackupPolicy: abp,
				}
			}
		}
	}

	if v, ok := d.GetOk("granularity"); ok {
		if granularityVal, exists := adminpb.Table_TimestampGranularity_value[v.(string)]; exists {
			tbl.Granularity = adminpb.Table_TimestampGranularity(granularityVal)
		}
	}

	// Set the split keys if given.
	var reqSplits []*adminpb.CreateTableRequest_Split
	if v, ok := d.GetOk("split_keys"); ok {
		for _, split := range tpgresource.ConvertStringArr(v.([]interface{})) {
			reqSplits = append(reqSplits, &adminpb.CreateTableRequest_Split{Key: []byte(split)})
		}
	}

	// Set the column families if given.
	columnFamilies := make(map[string]*adminpb.ColumnFamily)
	if d.Get("column_family.#").(int) > 0 {
		columns := d.Get("column_family").(*schema.Set).List()

		for _, co := range columns {
			column := co.(map[string]interface{})

			if v, ok := column["family"]; ok {
				valueType, err := getType(column["type"])
				if err != nil {
					return err
				}
				var typeProto *adminpb.Type
				if valueType != nil {
					marshalledType, err := bigtable.MarshalJSON(valueType)
					if err != nil {
						return err
					}
					typeProto = &adminpb.Type{}
					if err := protojson.Unmarshal(marshalledType, typeProto); err != nil {
						return err
					}
				}
				columnFamilies[v.(string)] = &adminpb.ColumnFamily{
					// By default, there is no GC rules.
					GcRule:    &adminpb.GcRule{},
					ValueType: typeProto,
				}
			}
		}
	}
	tbl.ColumnFamilies = columnFamilies

	// Set the row key schema if given
	if rks, ok := d.GetOk("row_key_schema"); ok {
		parsedSchema, err := getRowKeySchema(rks)
		if err != nil {
			return err
		}
		marshalledSchema, err := bigtable.MarshalJSON(*parsedSchema)
		if err != nil {
			return err
		}
		typeProto := &adminpb.Type{}
		if err := protojson.Unmarshal(marshalledSchema, typeProto); err != nil {
			return err
		}
		tbl.RowKeySchema = typeProto.GetStructType()
	}

	// Set the tiered storage config if given
	if v, ok := d.GetOk("tiered_storage_config"); ok {
		tieredStorageConfig, err := expandTieredStorageConfig(v)
		if err != nil {
			return fmt.Errorf("Error expanding tiered_storage_config: %s", err)
		}
		tbl.TieredStorageConfig = tieredStorageConfig
	}

	// This method may return before the table's creation is complete - we may need to wait until
	// it exists in the future.
	// Set a longer timeout as creating table and adding column families can be pretty slow.
	ctxWithTimeout, cancel := context.WithTimeout(ctx, d.Timeout(schema.TimeoutCreate))
	defer cancel() // Always call cancel.
	_, err = tableAdminClient.CreateTable(ctxWithTimeout, &adminpb.CreateTableRequest{
		Parent:        parent,
		TableId:       tableId,
		Table:         tbl,
		InitialSplits: reqSplits,
	})
	if err != nil {
		return fmt.Errorf("Error creating table. %s", err)
	}

	id, err := tpgresource.ReplaceVars(d, config, "projects/{{project}}/instances/{{instance_name}}/tables/{{name}}")
	if err != nil {
		return fmt.Errorf("Error constructing id: %s", err)
	}
	d.SetId(id)

	return resourceBigtableTableRead(d, meta)
}

func resourceBigtableTableRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}
	ctx := context.Background()

	project, err := tpgresource.GetProject(d, config)
	if err != nil {
		return err
	}

	instanceName := tpgresource.GetResourceNameFromSelfLink(d.Get("instance_name").(string))
	tableAdminClient, err := NewClientFactory(config, userAgent).NewTableAdminClient()
	if err != nil {
		return fmt.Errorf("Error starting table admin client. %s", err)
	}

	defer tableAdminClient.Close()

	name := d.Get("name").(string)
	tableName := fmt.Sprintf("projects/%s/instances/%s/tables/%s", project, instanceName, name)
	table, err := tableAdminClient.GetTable(ctx, &adminpb.GetTableRequest{
		Name: tableName,
		View: adminpb.Table_SCHEMA_VIEW,
	})
	if err != nil {
		if tpgresource.IsNotFoundGrpcError(err) {
			log.Printf("[WARN] Removing %s because it's gone", name)
			d.SetId("")
			return nil
		}
		return err
	}

	if err := d.Set("project", project); err != nil {
		return fmt.Errorf("Error setting project: %s", err)
	}
	familyInfos := make([]bigtable.FamilyInfo, 0, len(table.GetColumnFamilies()))
	for famName, fam := range table.GetColumnFamilies() {
		familyInfos = append(familyInfos, bigtable.FamilyInfo{
			Name:      famName,
			ValueType: bigtable.ProtoToType(fam.GetValueType()),
		})
	}
	families, err := FlattenColumnFamily(familyInfos)
	if err != nil {
		return fmt.Errorf("Error flatenning column families: %v", err)
	}
	if err := d.Set("column_family", families); err != nil {
		return fmt.Errorf("Error setting column_family: %s", err)
	}

	if table.GetDeletionProtection() {
		if err := d.Set("deletion_protection", "PROTECTED"); err != nil {
			return fmt.Errorf("Error setting deletion_protection: %s", err)
		}
	} else {
		if err := d.Set("deletion_protection", "UNPROTECTED"); err != nil {
			return fmt.Errorf("Error setting deletion_protection: %s", err)
		}
	}

	if table.GetChangeStreamConfig() != nil && table.GetChangeStreamConfig().GetRetentionPeriod() != nil {
		if err := d.Set("change_stream_retention", table.GetChangeStreamConfig().GetRetentionPeriod().AsDuration().String()); err != nil {
			return fmt.Errorf("Error setting change_stream_retention: %s", err)
		}
	}

	if table.GetAutomatedBackupConfig() != nil {
		switch automatedBackupConfig := table.GetAutomatedBackupConfig().(type) {
		case *adminpb.Table_AutomatedBackupPolicy_:
			tableAbp := automatedBackupConfig.AutomatedBackupPolicy
			abpRetentionPeriod := ""
			if tableAbp.GetRetentionPeriod() != nil {
				abpRetentionPeriod = tableAbp.GetRetentionPeriod().AsDuration().String()
			}
			abpFrequency := ""
			if tableAbp.GetFrequency() != nil {
				abpFrequency = tableAbp.GetFrequency().AsDuration().String()
			}
			abpKeepHotDuration := ""
			if tableAbp.GetKeepHotDuration() != nil {
				abpKeepHotDuration = tableAbp.GetKeepHotDuration().AsDuration().String()
			}
			// Normalize nil locations to empty list for consistent state representation
			locations := tableAbp.GetLocations()
			if locations == nil {
				locations = []string{}
			}
			abp := []interface{}{
				map[string]interface{}{
					"retention_period":  abpRetentionPeriod,
					"frequency":         abpFrequency,
					"locations":         locations,
					"keep_hot_duration": abpKeepHotDuration,
				},
			}
			if err := d.Set("automated_backup_policy", abp); err != nil {
				return fmt.Errorf("Error setting automated_backup_policy: %s", err)
			}
		default:
			return fmt.Errorf("error: Unknown type of automated backup configuration")
		}
	}

	if table.GetGranularity() != adminpb.Table_TIMESTAMP_GRANULARITY_UNSPECIFIED {
		if err := d.Set("granularity", table.GetGranularity().String()); err != nil {
			return fmt.Errorf("Error setting granularity: %s", err)
		}
	}

	if table.GetRowKeySchema() != nil {
		rowKeyType := bigtable.ProtoToType(&adminpb.Type{
			Kind: &adminpb.Type_StructType{
				StructType: table.GetRowKeySchema(),
			},
		})
		marshalledRowKey, err := bigtable.MarshalJSON(rowKeyType)
		if err != nil {
			return err
		}
		d.Set("row_key_schema", string(marshalledRowKey))
	} else {
		// String value is default to empty string, so need to set it to nil to specify that the row key schema is not set.
		d.Set("row_key_schema", nil)
	}

	if tsc := flattenTieredStorageConfig(table.GetTieredStorageConfig()); tsc != nil {
		if err := d.Set("tiered_storage_config", tsc); err != nil {
			return fmt.Errorf("error setting tiered_storage_config: %v", err)
		}
	} else {
		d.Set("tiered_storage_config", nil)
	}

	if err := tpgresource.DeletionPolicyReadDefault(d, config, "DELETE"); err != nil {
		return err
	}

	return nil
}

func toFamilyMap(set *schema.Set) (map[string]bigtable.Family, error) {
	result := map[string]bigtable.Family{}
	for _, item := range set.List() {
		column := item.(map[string]interface{})

		if v, ok := column["family"]; ok && v != "" {
			valueType, err := getType(column["type"])
			if err != nil {
				return nil, err
			}
			result[v.(string)] = bigtable.Family{
				ValueType: valueType,
			}
		}
	}
	return result, nil
}

// familyMapDiffKeys returns a new map that is the result of a-b, comparing keys
func familyMapDiffKeys(a, b map[string]bigtable.Family) map[string]bigtable.Family {
	result := map[string]bigtable.Family{}
	for k, v := range a {
		if _, ok := b[k]; !ok {
			result[k] = v
		}
	}
	return result
}

// familyMapDiffValueTypes returns a new map that is the result of a-b, where a and b share keys but have different value types
func familyMapDiffValueTypes(a, b map[string]bigtable.Family) map[string]bigtable.Family {
	result := map[string]bigtable.Family{}
	for k, va := range a {
		if vb, ok := b[k]; ok {
			if !bigtable.Equal(va.ValueType, vb.ValueType) {
				result[k] = va
			}
		}
	}
	return result
}

func resourceBigtableTableUpdate(d *schema.ResourceData, meta interface{}) error {

	if tpgresource.DeletionPolicyPreUpdate(d, ResourceBigtableTable) {
		return ResourceBigtableTable().Read(d, meta)
	}

	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}
	ctx := context.Background()

	project, err := tpgresource.GetProject(d, config)
	if err != nil {
		return err
	}

	instanceName := tpgresource.GetResourceNameFromSelfLink(d.Get("instance_name").(string))
	clientFactory := NewClientFactory(config, userAgent)
	c, err := clientFactory.NewAdminClient(project, instanceName)
	if err != nil {
		return fmt.Errorf("Error starting admin client. %s", err)
	}
	defer c.Close()

	tableAdminClient, err := clientFactory.NewTableAdminClient()
	if err != nil {
		return fmt.Errorf("Error starting table admin client. %s", err)
	}
	defer tableAdminClient.Close()

	o, n := d.GetChange("column_family")
	name := d.Get("name").(string)
	tableName := fmt.Sprintf("projects/%s/instances/%s/tables/%s", project, instanceName, name)

	oMap, err := toFamilyMap(o.(*schema.Set))
	if err != nil {
		return err
	}
	nMap, err := toFamilyMap(n.(*schema.Set))
	if err != nil {
		return err
	}

	for cfn, cf := range familyMapDiffKeys(nMap, oMap) {
		log.Printf("[DEBUG] adding column family %q", cfn)
		if err := c.CreateColumnFamilyWithConfig(ctx, name, cfn, cf); err != nil {
			return fmt.Errorf("Error creating column family %q: %s", cfn, err)
		}
	}
	for cfn := range familyMapDiffKeys(oMap, nMap) {
		log.Printf("[DEBUG] removing column family %q", cfn)
		if err := c.DeleteColumnFamily(ctx, name, cfn); err != nil {
			return fmt.Errorf("Error deleting column family %q: %s", cfn, err)
		}
	}
	for cfn, cf := range familyMapDiffValueTypes(nMap, oMap) {
		log.Printf("[DEBUG] updating column family: %q", cfn)
		if err := c.UpdateFamily(ctx, name, cfn, cf); err != nil {
			return fmt.Errorf("Error update column family %q: %s", cfn, err)
		}
	}

	ctxWithTimeout, cancel := context.WithTimeout(ctx, d.Timeout(schema.TimeoutCreate))
	defer cancel()
	if d.HasChange("deletion_protection") {
		deletionProtection := d.Get("deletion_protection")
		if deletionProtection == "PROTECTED" {
			if err := c.UpdateTableWithDeletionProtection(ctxWithTimeout, name, bigtable.Protected); err != nil {
				return fmt.Errorf("Error updating deletion protection in table %v: %s", name, err)
			}
		} else if deletionProtection == "UNPROTECTED" {
			if err := c.UpdateTableWithDeletionProtection(ctxWithTimeout, name, bigtable.Unprotected); err != nil {
				return fmt.Errorf("Error updating deletion protection in table %v: %s", name, err)
			}
		}
	}

	if d.HasChange("change_stream_retention") {
		changeStreamRetention := d.Get("change_stream_retention")
		changeStream, err := time.ParseDuration(changeStreamRetention.(string))
		if err != nil {
			return fmt.Errorf("Error parsing change stream retention: %s", err)
		}
		if changeStream == 0 {
			if err := c.UpdateTableDisableChangeStream(ctxWithTimeout, name); err != nil {
				return fmt.Errorf("Error disabling change stream retention in table %v: %s", name, err)
			}
		} else {
			if err := c.UpdateTableWithChangeStream(ctxWithTimeout, name, changeStream); err != nil {
				return fmt.Errorf("Error updating change stream retention in table %v: %s", name, err)
			}
		}
	}

	if d.HasChange("automated_backup_policy") {
		oldAbpRaw, newAbpRaw := d.GetChange("automated_backup_policy")
		oldAbpElements := oldAbpRaw.(*schema.Set).List()
		automatedBackupPolicyElements := newAbpRaw.(*schema.Set).List()
		// If the automated_backup_policy field is being removed, do not modify the automated_backup_policy on the resource when applying changes
		if len(automatedBackupPolicyElements) == 0 {
			log.Printf("[DEBUG] automated_backup_policy field removed from configuration, will not modify automated_backup_policy on resource")
		} else {
			automatedBackupPolicy := automatedBackupPolicyElements[0].(map[string]interface{})
			abpProto := &adminpb.Table_AutomatedBackupPolicy{}
			var updateMaskPaths []string

			var abpRetentionPeriod time.Duration
			var retentionPeriodSet bool
			abpRetentionPeriodField, retentionPeriodExists := automatedBackupPolicy["retention_period"]
			if retentionPeriodExists && abpRetentionPeriodField != "" {
				abpRetentionPeriod, err = ParseDuration(abpRetentionPeriodField.(string))
				if err != nil {
					return fmt.Errorf("Error parsing automated backup policy retention period: %s", err)
				}
				retentionPeriodSet = true
				if abpRetentionPeriod != 0 {
					abpProto.RetentionPeriod = durationpb.New(abpRetentionPeriod)
					updateMaskPaths = append(updateMaskPaths, "automated_backup_policy.retention_period")
				}
			}

			var abpFrequency time.Duration
			var frequencySet bool
			abpFrequencyField, frequencyExists := automatedBackupPolicy["frequency"]
			if frequencyExists && abpFrequencyField != "" {
				abpFrequency, err = ParseDuration(abpFrequencyField.(string))
				if err != nil {
					return fmt.Errorf("Error parsing automated backup policy frequency: %s", err)
				}
				frequencySet = true
				if abpFrequency != 0 {
					abpProto.Frequency = durationpb.New(abpFrequency)
					updateMaskPaths = append(updateMaskPaths, "automated_backup_policy.frequency")
				}
			}

			if v, ok := automatedBackupPolicy["locations"]; ok && v != nil {
				if len(v.([]interface{})) == 0 {
					abpProto.Locations = []string{}
				} else {
					abpProto.Locations = tpgresource.ConvertStringArr(v.([]interface{}))
				}
				updateMaskPaths = append(updateMaskPaths, "automated_backup_policy.locations")
			}

			oldKeepHotDuration := ""
			if len(oldAbpElements) > 0 {
				if v, ok := oldAbpElements[0].(map[string]interface{})["keep_hot_duration"]; ok && v != nil {
					oldKeepHotDuration = v.(string)
				}
			}
			newKeepHotDuration := ""
			if v, ok := automatedBackupPolicy["keep_hot_duration"]; ok && v != nil {
				newKeepHotDuration = v.(string)
			}
			if newKeepHotDuration != "" {
				abpKeepHotDuration, err := ParseDuration(newKeepHotDuration)
				if err != nil {
					return fmt.Errorf("Error parsing automated backup policy keep hot duration: %s", err)
				}
				abpProto.KeepHotDuration = durationpb.New(abpKeepHotDuration)
				updateMaskPaths = append(updateMaskPaths, "automated_backup_policy.keep_hot_duration")
			} else if oldKeepHotDuration != "" {
				// Include keep_hot_duration in the update mask while leaving it nil in the proto to clear it.
				updateMaskPaths = append(updateMaskPaths, "automated_backup_policy.keep_hot_duration")
			}

			if retentionPeriodSet && abpRetentionPeriod == 0 && frequencySet && abpFrequency == 0 {
				// Disable Automated Backups
				if err := c.UpdateTableDisableAutomatedBackupPolicy(ctxWithTimeout, name); err != nil {
					return fmt.Errorf("Error disabling automated backup configuration on table %v: %s", name, err)
				}
			} else {
				// Update Automated Backups config
				req := &adminpb.UpdateTableRequest{
					Table: &adminpb.Table{
						Name: tableName,
						AutomatedBackupConfig: &adminpb.Table_AutomatedBackupPolicy_{
							AutomatedBackupPolicy: abpProto,
						},
					},
					UpdateMask: &fieldmaskpb.FieldMask{
						Paths: updateMaskPaths,
					},
				}
				op, err := tableAdminClient.UpdateTable(ctxWithTimeout, req)
				if err != nil {
					return fmt.Errorf("Error updating automated backup configuration on table %v: %s", name, err)
				}
				if _, err := op.Wait(ctxWithTimeout); err != nil {
					return fmt.Errorf("Error waiting for automated backup configuration update on table %v: %s", name, err)
				}
			}
		}
	}

	if d.HasChange("row_key_schema") {
		changedRks := d.Get("row_key_schema").(string)
		if len(changedRks) == 0 {
			if err := c.UpdateTableRemoveRowKeySchema(ctxWithTimeout, name); err != nil {
				return fmt.Errorf("error removing row key schema on table %v: %v", name, err)
			}
		} else {
			rks, err := getRowKeySchema(changedRks)
			if err != nil {
				return fmt.Errorf("failed to parse row key schema string %v: %v", changedRks, err)
			}
			if err = c.UpdateTableWithRowKeySchema(ctxWithTimeout, name, *rks); err != nil {
				return fmt.Errorf("failed to update row key schema for table %v: %v", name, err)
			}
		}
	}

	if d.HasChange("tiered_storage_config") {
		tieredStorageConfig, err := expandTieredStorageConfig(d.Get("tiered_storage_config"))
		if err != nil {
			return fmt.Errorf("Error expanding tiered_storage_config: %s", err)
		}

		oldTsc, _ := d.GetChange("tiered_storage_config")
		isTieredStorageEnabled := len(oldTsc.([]interface{})) == 0 && tieredStorageConfig != nil
		ignoreWarnings := d.Get("ignore_warnings").(bool)

		// Only check ignore_warnings when enabling tiered storage.
		if isTieredStorageEnabled && !ignoreWarnings {
			return fmt.Errorf("Enabling tiered storage on an existing table can increase read latency if appropriate time range filters are missing (https://docs.cloud.google.com/bigtable/docs/tiered-storage#filter-time-range). To proceed, resend the request with ignore_warnings = true.")
		}

		req := &adminpb.UpdateTableRequest{
			Table: &adminpb.Table{
				Name:                tableName,
				TieredStorageConfig: tieredStorageConfig,
			},
			UpdateMask: &fieldmaskpb.FieldMask{
				Paths: []string{"tiered_storage_config"},
			},
			IgnoreWarnings: ignoreWarnings,
		}
		updateCtxWithTimeout, updateCancel := context.WithTimeout(ctx, d.Timeout(schema.TimeoutUpdate))
		defer updateCancel()
		op, err := tableAdminClient.UpdateTable(updateCtxWithTimeout, req)
		if err != nil {
			return fmt.Errorf("Error updating tiered_storage_config on table %v: %s", name, err)
		}
		if _, err := op.Wait(updateCtxWithTimeout); err != nil {
			return fmt.Errorf("Error waiting for tiered_storage_config update on table %v: %s", name, err)
		}
	}

	return resourceBigtableTableRead(d, meta)
}

func resourceBigtableTableDestroy(d *schema.ResourceData, meta interface{}) error {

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

	ctx := context.Background()

	project, err := tpgresource.GetProject(d, config)
	if err != nil {
		return err
	}

	instanceName := tpgresource.GetResourceNameFromSelfLink(d.Get("instance_name").(string))
	c, err := NewClientFactory(config, userAgent).NewAdminClient(project, instanceName)
	if err != nil {
		return fmt.Errorf("Error starting admin client. %s", err)
	}

	defer c.Close()

	name := d.Get("name").(string)
	err = c.DeleteTable(ctx, name)
	if err != nil {
		return fmt.Errorf("Error deleting table. %s", err)
	}

	d.SetId("")

	return nil
}

func FlattenColumnFamily(families []bigtable.FamilyInfo) ([]map[string]interface{}, error) {
	result := make([]map[string]interface{}, 0, len(families))

	for _, f := range families {
		data := make(map[string]interface{})
		data["family"] = f.Name
		if _, ok := f.ValueType.(bigtable.AggregateType); ok {
			marshalled, err := bigtable.MarshalJSON(f.ValueType)
			if err != nil {
				return nil, err
			}
			data["type"] = string(marshalled)
		}
		result = append(result, data)
	}

	return result, nil
}

// TODO: Fix the stored import format after rebasing 3.0.0
func resourceBigtableTableImport(d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	config := meta.(*transport_tpg.Config)
	if err := tpgresource.ParseImportId([]string{
		"^projects/(?P<project>[^/]+)/instances/(?P<instance_name>[^/]+)/tables/(?P<name>[^/]+)$",
		"^(?P<project>[^/]+)/(?P<instance_name>[^/]+)/(?P<name>[^/]+)$",
		"^(?P<instance_name>[^/]+)/(?P<name>[^/]+)$",
	}, d, config); err != nil {
		return nil, err
	}

	// Replace import id for the resource id
	id, err := tpgresource.ReplaceVars(d, config, "projects/{{project}}/instances/{{instance_name}}/tables/{{name}}")
	if err != nil {
		return nil, fmt.Errorf("Error constructing id: %s", err)
	}
	d.SetId(id)

	return []*schema.ResourceData{d}, nil
}

func getType(input interface{}) (bigtable.Type, error) {
	if input == nil || input.(string) == "" {
		return nil, nil
	}
	inputType := strings.TrimSuffix(input.(string), "\n")
	switch inputType {
	case "intsum":
		return bigtable.AggregateType{
			Input:      bigtable.Int64Type{},
			Aggregator: bigtable.SumAggregator{},
		}, nil
	case "intmin":
		return bigtable.AggregateType{
			Input:      bigtable.Int64Type{},
			Aggregator: bigtable.MinAggregator{},
		}, nil
	case "intmax":
		return bigtable.AggregateType{
			Input:      bigtable.Int64Type{},
			Aggregator: bigtable.MaxAggregator{},
		}, nil
	case "inthll":
		return bigtable.AggregateType{
			Input:      bigtable.Int64Type{},
			Aggregator: bigtable.HllppUniqueCountAggregator{},
		}, nil
	}

	output, err := bigtable.UnmarshalJSON([]byte(inputType))
	if err != nil {
		return nil, err
	}
	return output, nil
}

func getRowKeySchema(input interface{}) (*bigtable.StructType, error) {
	rks, err := getType(input)
	if err != nil {
		return nil, err
	}
	structRks, ok := rks.(bigtable.StructType)
	if !ok {
		return nil, fmt.Errorf("only struct type is accepted as row key schema")
	}
	return &structRks, nil
}

func expandTieredStorageConfig(v interface{}) (*adminpb.TieredStorageConfig, error) {
	if v == nil {
		return nil, nil
	}
	list := v.([]interface{})
	if len(list) == 0 || list[0] == nil {
		return nil, nil
	}
	m := list[0].(map[string]interface{})
	iaList, ok := m["infrequent_access"].([]interface{})
	if !ok || len(iaList) == 0 || iaList[0] == nil {
		return nil, nil
	}
	iaMap := iaList[0].(map[string]interface{})
	includeIfOlderThan, ok := iaMap["include_if_older_than"].(string)
	if !ok || includeIfOlderThan == "" {
		return nil, nil
	}
	dur, err := ParseDuration(includeIfOlderThan)
	if err != nil {
		return nil, fmt.Errorf("Error parsing tiered_storage_config.infrequent_access.include_if_older_than: %s", err)
	}
	return &adminpb.TieredStorageConfig{
		InfrequentAccess: &adminpb.TieredStorageRule{
			Rule: &adminpb.TieredStorageRule_IncludeIfOlderThan{
				IncludeIfOlderThan: durationpb.New(dur),
			},
		},
	}, nil
}

func flattenTieredStorageConfig(cfg *adminpb.TieredStorageConfig) []interface{} {
	if cfg == nil || cfg.GetInfrequentAccess() == nil || cfg.GetInfrequentAccess().GetIncludeIfOlderThan() == nil {
		return nil
	}
	return []interface{}{
		map[string]interface{}{
			"infrequent_access": []interface{}{
				map[string]interface{}{
					"include_if_older_than": cfg.GetInfrequentAccess().GetIncludeIfOlderThan().AsDuration().String(),
				},
			},
		},
	}
}

func init() {
	registry.Schema{
		Name:        "google_bigtable_table",
		ProductName: "bigtable",
		Type:        registry.SchemaTypeResource,
		Schema:      ResourceBigtableTable(),
	}.Register()
}
