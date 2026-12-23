package datalossprevention_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/datalossprevention"
)

func TestAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withSensitivityScore(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project": envvar.GetTestProjectFromEnv(),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDataLossPreventionInspectTemplateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withSensitivityScoreBasic(context),
			},
			{
				ResourceName:      "google_data_loss_prevention_inspect_template.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withSensitivityScoreUpdate(context),
			},
			{
				ResourceName:      "google_data_loss_prevention_inspect_template.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withSensitivityScoreUpdate2(context),
			},
			{
				ResourceName:      "google_data_loss_prevention_inspect_template.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withSensitivityScoreBasic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_data_loss_prevention_inspect_template" "basic" {
	parent       = "projects/%{project}"
	description  = "Description"
	display_name = "Display"
	
	inspect_config {
		custom_info_types {
			info_type {
				name = "MY_CUSTOM_TYPE"
				sensitivity_score {
					score = "SENSITIVITY_MODERATE"
				}
			}
			sensitivity_score {
				score = "SENSITIVITY_HIGH"
			}
			surrogate_type {}
		}
		info_types {
			name = "EMAIL_ADDRESS"
			sensitivity_score {
				score = "SENSITIVITY_MODERATE"
			}
		}
		info_types {
			name    = "PERSON_NAME"
			version = "latest"
		}
		info_types {
			name = "LAST_NAME"
		}
		info_types {
			name = "DOMAIN_NAME"
		}
		info_types {
			name = "PHONE_NUMBER"
		}
		info_types {
			name = "FIRST_NAME"
		}
	
		min_likelihood = "UNLIKELY"
		rule_set {
			info_types {
				name = "EMAIL_ADDRESS"
			}
			rules {
				exclusion_rule {
					exclude_info_types {
						info_types {
							name = "LAST_NAME"
							sensitivity_score {
								score = "SENSITIVITY_LOW"
							}
						}
					}
					matching_type = "MATCHING_TYPE_FULL_MATCH"
				}
			}
		}
		rule_set {
			info_types {
				name = "EMAIL_ADDRESS"
				sensitivity_score {
					score = "SENSITIVITY_LOW"
				}
			}
			info_types {
				name = "DOMAIN_NAME"
			}
			info_types {
				name = "PHONE_NUMBER"
			}
			info_types {
				name = "PERSON_NAME"
			}
			info_types {
				name = "FIRST_NAME"
			}
			rules {
				exclusion_rule {
					dictionary {
						word_list {
							words = ["TEST"]
						}
					}
					matching_type = "MATCHING_TYPE_PARTIAL_MATCH"
				}
			}
		}
	
		limits {
			max_findings_per_item    = 10
			max_findings_per_request = 50
			max_findings_per_info_type {
				max_findings = "75"
				info_type {
					name = "PERSON_NAME"
					sensitivity_score {
						score = "SENSITIVITY_HIGH"
					}
				}
			}
			max_findings_per_info_type {
				max_findings = "80"
				info_type {
					name = "LAST_NAME"
				}
			}
		}
	}
}
`, context)
}

func testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withSensitivityScoreUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_data_loss_prevention_inspect_template" "basic" {
	parent       = "projects/%{project}"
	description  = "Description"
	display_name = "Display"
	
	inspect_config {
		custom_info_types {
			info_type {
				name = "MY_CUSTOM_TYPE"
			}
			sensitivity_score {
				score = "SENSITIVITY_LOW"
			}
			surrogate_type {}
		}
		info_types {
			name = "EMAIL_ADDRESS"
			sensitivity_score {
				score = "SENSITIVITY_LOW"
			}
		}
		info_types {
			name    = "PERSON_NAME"
			version = "latest"
		}
		info_types {
			name = "LAST_NAME"
		}
		info_types {
			name = "DOMAIN_NAME"
		}
		info_types {
			name = "PHONE_NUMBER"
		}
		info_types {
			name = "FIRST_NAME"
		}
	
		min_likelihood = "UNLIKELY"
		rule_set {
			info_types {
				name = "EMAIL_ADDRESS"
			}
			rules {
				exclusion_rule {
					exclude_info_types {
						info_types {
							name = "LAST_NAME"
						}
					}
					matching_type = "MATCHING_TYPE_FULL_MATCH"
				}
			}
		}
		rule_set {
			info_types {
				name = "EMAIL_ADDRESS"
			}
			info_types {
				name = "DOMAIN_NAME"
			}
			info_types {
				name = "PHONE_NUMBER"
			}
			info_types {
				name = "PERSON_NAME"
			}
			info_types {
				name = "FIRST_NAME"
			}
			rules {
				exclusion_rule {
					dictionary {
						word_list {
							words = ["TEST"]
						}
					}
					matching_type = "MATCHING_TYPE_PARTIAL_MATCH"
				}
			}
		}
	
		limits {
			max_findings_per_item    = 10
			max_findings_per_request = 50
			max_findings_per_info_type {
				max_findings = "75"
				info_type {
					name = "PERSON_NAME"
					sensitivity_score {
						score = "SENSITIVITY_MODERATE"
					}
				}
			}
			max_findings_per_info_type {
				max_findings = "80"
				info_type {
					name = "LAST_NAME"
				}
			}
		}
	}
}
`, context)
}

func testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withSensitivityScoreUpdate2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_data_loss_prevention_inspect_template" "basic" {
	parent       = "projects/%{project}"
	description  = "Description"
	display_name = "Display"
	
	inspect_config {
		custom_info_types {
			info_type {
				name = "MY_CUSTOM_TYPE"
				sensitivity_score {
					score = "SENSITIVITY_LOW"
				}
			}
			surrogate_type {}
		}
		info_types {
			name = "EMAIL_ADDRESS"
			sensitivity_score {
				score = "SENSITIVITY_HIGH"
			}
		}
		info_types {
			name    = "PERSON_NAME"
			version = "latest"
		}
		info_types {
			name = "LAST_NAME"
		}
		info_types {
			name = "DOMAIN_NAME"
		}
		info_types {
			name = "PHONE_NUMBER"
		}
		info_types {
			name = "FIRST_NAME"
		}
	
		min_likelihood = "UNLIKELY"
		rule_set {
			info_types {
				name = "EMAIL_ADDRESS"
			}
			rules {
				exclusion_rule {
					exclude_info_types {
						info_types {
							name = "LAST_NAME"
							sensitivity_score {
								score = "SENSITIVITY_HIGH"
							}
						}
					}
					matching_type = "MATCHING_TYPE_FULL_MATCH"
				}
			}
		}
		rule_set {
			info_types {
				name = "EMAIL_ADDRESS"
			}
			info_types {
				name = "DOMAIN_NAME"
			}
			info_types {
				name = "PHONE_NUMBER"
			}
			info_types {
				name = "PERSON_NAME"
			}
			info_types {
				name = "FIRST_NAME"
			}
			rules {
				exclusion_rule {
					dictionary {
						word_list {
							words = ["TEST"]
						}
					}
					matching_type = "MATCHING_TYPE_PARTIAL_MATCH"
				}
			}
		}
	
		limits {
			max_findings_per_item    = 10
			max_findings_per_request = 50
			max_findings_per_info_type {
				max_findings = "75"
				info_type {
					name = "PERSON_NAME"
					sensitivity_score {
						score = "SENSITIVITY_LOW"
					}
				}
			}
			max_findings_per_info_type {
				max_findings = "80"
				info_type {
					name = "LAST_NAME"
				}
			}
		}
	}
}
`, context)
}

func TestAccDataLossPreventionInspectTemplate_dlpInspectTemplate_allowLimitedAvailabilityInfoTypes(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project": envvar.GetTestProjectFromEnv(),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDataLossPreventionInspectTemplateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withAllowLimitedAvailabilityInfoTypes(context),
			},
			{
				ResourceName:      "google_data_loss_prevention_inspect_template.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withAllowLimitedAvailabilityInfoTypesUpdate(context),
			},
			{
				ResourceName:      "google_data_loss_prevention_inspect_template.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withAllowLimitedAvailabilityInfoTypes(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_data_loss_prevention_inspect_template" "basic" {
	parent = "projects/%{project}"
	description = "Description"
	display_name = "Display"

	inspect_config {
		info_types {
			name = "EMAIL_ADDRESS"
		}
		info_types {
			name    = "PERSON_NAME"
			version = "latest"
		}
		info_types {
			name = "LAST_NAME"
		}
		info_types {
			name = "DOMAIN_NAME"
		}
		info_types {
			name = "PHONE_NUMBER"
		}
		info_types {
			name = "FIRST_NAME"
		}
	}
	allow_limited_availability_info_types = true
}
`, context)
}

func testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withAllowLimitedAvailabilityInfoTypesUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_data_loss_prevention_inspect_template" "basic" {
	parent = "projects/%{project}"
	description = "Updated"
	display_name = "Different"

	inspect_config {
		info_types {
			name    = "PERSON_NAME"
			version = "latest"
		}
		info_types {
			name = "LAST_NAME"
		}
		info_types {
			name = "DOMAIN_NAME"
		}
		info_types {
			name = "PHONE_NUMBER"
		}
		info_types {
			name = "FIRST_NAME"
		}
	}
	allow_limited_availability_info_types = false
}
`, context)
}

func TestAccDataLossPreventionInspectTemplate_dlpInspectTemplate_minLikelihoodPerInfoType(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project": envvar.GetTestProjectFromEnv(),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDataLossPreventionInspectTemplateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withMinLikelihoodPerInfoType(context),
			},
			{
				ResourceName:      "google_data_loss_prevention_inspect_template.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withMinLikelihoodPerInfoTypeUpdate(context),
			},
			{
				ResourceName:      "google_data_loss_prevention_inspect_template.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withMinLikelihoodPerInfoType(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_data_loss_prevention_inspect_template" "basic" {
	parent = "projects/%{project}"
	description = "Description"
	display_name = "Display"

	inspect_config {
		info_types {
			name = "EMAIL_ADDRESS"
		}
		info_types {
			name    = "PERSON_NAME"
			version = "latest"
		}
		info_types {
			name = "LAST_NAME"
		}
		info_types {
			name = "DOMAIN_NAME"
		}
		info_types {
			name = "PHONE_NUMBER"
		}
		info_types {
			name = "FIRST_NAME"
		}
		min_likelihood_per_info_type {
			info_type {
				name    = "PERSON_NAME"
				version = "latest"
			}
			min_likelihood = "UNLIKELY"
		}
	}
}
`, context)
}

func testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_withMinLikelihoodPerInfoTypeUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_data_loss_prevention_inspect_template" "basic" {
	parent = "projects/%{project}"
	description = "Updated"
	display_name = "Different"

	inspect_config {
		info_types {
			name    = "PERSON_NAME"
			version = "latest"
		}
		info_types {
			name = "LAST_NAME"
		}
		info_types {
			name = "DOMAIN_NAME"
		}
		info_types {
			name = "PHONE_NUMBER"
		}
		info_types {
			name = "FIRST_NAME"
		}
		min_likelihood_per_info_type {
			info_type {
				name    = "PERSON_NAME"
				version = "latest"
			}
			min_likelihood = "POSSIBLE"
		}
		min_likelihood_per_info_type {
			info_type {
				name    = "PHONE_NUMBER"
			}
			min_likelihood = "VERY_LIKELY"
		}
	}
}
`, context)
}

func TestAccDataLossPreventionInspectTemplate_dlpInspectTemplate_customInfoTypeRulesAndImageExclusion(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project": envvar.GetTestProjectFromEnv(),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDataLossPreventionInspectTemplateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_customInfoTypeRulesAndImageExclusionBasic(context),
			},
			{
				ResourceName:      "google_data_loss_prevention_inspect_template.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_customInfoTypeRulesAndImageExclusionUpdate(context),
			},
			{
				ResourceName:      "google_data_loss_prevention_inspect_template.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_customInfoTypeRulesAndImageExclusionBasic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_data_loss_prevention_inspect_template" "basic" {
	parent       = "projects/%{project}"
	description  = "Description"
	display_name = "Display"

	inspect_config {
		content_options = ["CONTENT_TEXT", "CONTENT_IMAGE"]
		min_likelihood  = "UNLIKELY"

		info_types {
			name = "EMAIL_ADDRESS"
		}
		info_types {
			name = "OBJECT_TYPE/PERSON"
		}
		info_types {
			name = "OBJECT_TYPE/PERSON/PASSPORT"
		}

		custom_info_types {
			info_type {
				name    = "MY_CUSTOM_TYPE"
				version = "0.1"
				sensitivity_score {
					score = "SENSITIVITY_LOW"
				}
			}
			likelihood = "UNLIKELY"
			regex {
				pattern       = "test.*"
				group_indexes = [0]
			}
		}

		custom_info_types {
			info_type {
				name = "MY_METADATA_KV_TYPE"
			}
			likelihood = "POSSIBLE"
			metadata_key_value_expression {
				key_regex   = "key.*"
				value_regex = "val.*"
			}
		}

		rule_set {
			info_types {
				name = "OBJECT_TYPE/PERSON"
			}
			rules {
				exclusion_rule {
					matching_type = "MATCHING_TYPE_RULE_SPECIFIC"
					exclude_by_image_findings {
						info_types {
							name    = "OBJECT_TYPE/PERSON/PASSPORT"
							version = "latest"
							sensitivity_score {
								score = "SENSITIVITY_LOW"
							}
						}
						image_containment_type {
							encloses {}
						}
					}
				}
			}
			rules {
				exclusion_rule {
					matching_type = "MATCHING_TYPE_RULE_SPECIFIC"
					exclude_by_image_findings {
						info_types {
							name    = "OBJECT_TYPE/PERSON/PASSPORT"
							version = "latest"
							sensitivity_score {
								score = "SENSITIVITY_MODERATE"
							}
						}
						image_containment_type {
							fully_inside {}
						}
					}
				}
			}
			rules {
				exclusion_rule {
					matching_type = "MATCHING_TYPE_RULE_SPECIFIC"
					exclude_by_image_findings {
						info_types {
							name    = "OBJECT_TYPE/PERSON/PASSPORT"
							version = "latest"
							sensitivity_score {
								score = "SENSITIVITY_HIGH"
							}
						}
						image_containment_type {
							overlaps {}
						}
					}
				}
			}
		}
	}
}
`, context)
}

func testAccDataLossPreventionInspectTemplate_dlpInspectTemplate_customInfoTypeRulesAndImageExclusionUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_data_loss_prevention_inspect_template" "basic" {
	parent       = "projects/%{project}"
	description  = "Updated"
	display_name = "Different"

	inspect_config {
		content_options = ["CONTENT_TEXT", "CONTENT_IMAGE"]
		min_likelihood  = "POSSIBLE"

		info_types {
			name = "EMAIL_ADDRESS"
		}
		info_types {
			name = "OBJECT_TYPE/PERSON"
		}
		info_types {
			name = "OBJECT_TYPE/PERSON/PASSPORT"
		}

		custom_info_types {
			info_type {
				name    = "MY_CUSTOM_TYPE"
				version = "0.2"
				sensitivity_score {
					score = "SENSITIVITY_HIGH"
				}
			}
			likelihood = "POSSIBLE"
			regex {
				pattern       = "test.*"
				group_indexes = [0]
			}
		}

		custom_info_types {
			info_type {
				name = "MY_METADATA_KV_TYPE"
			}
			likelihood = "LIKELY"
			metadata_key_value_expression {
				key_regex   = "newkey.*"
				value_regex = "newval.*"
			}
		}

		rule_set {
			info_types {
				name = "OBJECT_TYPE/PERSON"
			}
			rules {
				exclusion_rule {
					matching_type = "MATCHING_TYPE_RULE_SPECIFIC"
					exclude_by_image_findings {
						info_types {
							name    = "OBJECT_TYPE/PERSON/PASSPORT"
							version = "latest"
							sensitivity_score {
								score = "SENSITIVITY_HIGH"
							}
						}
						image_containment_type {
							overlaps {}
						}
					}
				}
			}
			rules {
				exclusion_rule {
					matching_type = "MATCHING_TYPE_RULE_SPECIFIC"
					exclude_by_image_findings {
						info_types {
							name    = "OBJECT_TYPE/PERSON/PASSPORT"
							version = "latest"
							sensitivity_score {
								score = "SENSITIVITY_LOW"
							}
						}
						image_containment_type {
							encloses {}
						}
					}
				}
			}
		}
	}
}
`, context)
}
