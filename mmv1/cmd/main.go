package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/provider"
)

var versionFlag = flag.String("version", "", "provider version to generate")
var productNameFlag = flag.String("product_name", "", "name of the product referenced by --product")
var productFlag = flag.String("product", "", "path to product.yaml input file")
var productOverrideFlag = flag.String("product_override", "", "path to a product override input file")
var resourceFlags stringSliceFlag
var resourceOverrideFlag = flag.String("resource_override", "", "path to a resource override input file")
var outputPathFlag = flag.String("output", "", "output path for generated files")
var typeFlag = flag.String("type", "", "type of output to generate [product|product_test_main|resource|operation]")
var providerFlag = flag.String("provider", "", "target provider")
var verboseFlag = flag.Bool("verbose", false, "enable verbose logging")

func main() {
	flag.Var(&resourceFlags, "resource", "path to resource.yaml input file (repeatable)")
	flag.Parse()

	google.VerboseLogging = *verboseFlag

	if *versionFlag == "" {
		log.Fatal("--version is required")
	}
	if *providerFlag == "" {
		log.Fatal("--provider is required")
	}
	if *outputPathFlag == "" {
		log.Fatal("--output is required")
	}
	if *productNameFlag == "" {
		log.Fatal("--product_name is required")
	}
	if *productFlag == "" {
		log.Fatal("--product is required")
	}

	switch *typeFlag {
	case "":
		log.Fatal("--type is required")
	case "product", "product_test_main":
	case "resource":
		if len(resourceFlags) == 0 {
			log.Fatal("--resource is required with --type=resource")
		}
	case "metadata":
		if len(resourceFlags) == 0 {
			log.Fatal("--resource is required with --type=metadata")
		}
	case "operation":
		if len(resourceFlags) == 0 {
			log.Fatal("--resource is required with --type=operation")
		}
	case "sweeper":
		if len(resourceFlags) == 0 {
			log.Fatal("--resource is required with --type=sweeper")
		}
	default:
		log.Fatalf("unrecognized --type %q", *typeFlag)
	}

	var product api.Product
	api.Compile(*productFlag, &product)
	if *productOverrideFlag != "" {
		var override api.Product
		api.Compile(*productOverrideFlag, &override)
		api.Merge(reflect.ValueOf(product), reflect.ValueOf(override), *versionFlag)
	}
	if !product.ExistsAtVersionOrLower(*versionFlag) {
		log.Fatalf("product %q does not support version %q", *productNameFlag, *versionFlag)
	}
	product.Version = product.VersionObjOrClosest(*versionFlag)

	for _, resPath := range resourceFlags {
		var resource api.Resource
		api.Compile(resPath, &resource)
		if *resourceOverrideFlag != "" {
			var override api.Resource
			api.Compile(*resourceOverrideFlag, &override)
			api.Merge(reflect.ValueOf(resource), reflect.ValueOf(override), *versionFlag)
		}
		resource.TargetVersionName = *versionFlag
		resource.SetDefault(&product)
		resource.Properties = resource.AddExtraFields(resource.PropertiesWithExcluded(), nil)
		resource.SetDefault(&product)
		resource.ExcludeIfNotInVersion(product.Version)
		product.Objects = append(product.Objects, &resource)
	}

	product.Validate()

	wd, err := os.Getwd()
	if err != nil {
		log.Fatalf("could not find wd: %v", err)
	}
	fsys := os.DirFS(filepath.Join(wd, "mmv1"))

	switch *providerFlag {
	case "tgc", "tgc_cai2hcl", "tgc_next", "oics":
		log.Fatalf("--provider %q is not yet supported", *providerFlag)
	case "tpg":
	default:
		log.Fatalf("unrecognized --provider %q", *providerFlag)
	}

	generator := provider.NewTerraform(&product, *versionFlag, time.Now(), fsys)

	switch *typeFlag {
	case "product":
		generator.GenerateProductFile(*outputPathFlag)
	case "product_test_main":
		generator.GenerateProductTestMainFile(*outputPathFlag)
	case "resource":
		generator.GenerateResourceFile(*product.Objects[0], *outputPathFlag)
	case "metadata":
		generator.GenerateResourceMetadataFile(*product.Objects[0], *outputPathFlag)
	case "operation":
		generator.GenerateOperationFile(*product.Objects[0], *outputPathFlag)
	case "sweeper":
		generator.GenerateResourceSweeperFile(*product.Objects[0], *outputPathFlag)
	}
}

// stringSliceFlag implements flag.Value for repeatable string flags (used by
// --resource when generating product-level files that span multiple resources).
type stringSliceFlag []string

func (s *stringSliceFlag) String() string { return strings.Join(*s, ",") }
func (s *stringSliceFlag) Set(v string) error {
	if v != "" {
		*s = append(*s, v)
	}
	return nil
}
