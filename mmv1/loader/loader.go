package loader

import (
	"errors"
	"fmt"
	"log"
	"maps"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	apiresource "github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/utils"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
)

type Loader struct {
	// baseDirectory points to mmv1 root, if cwd can be empty as relative paths are used
	baseDirectory     string
	overrideDirectory string
	compilerTarget    string
	Products          map[string]*api.Product
	version           string
	sysfs             google.ReadDirReadFileFS
}

type Config struct {
	BaseDirectory     string                   // required
	OverrideDirectory string                   // optional
	Version           string                   // required
	Sysfs             google.ReadDirReadFileFS // required
	CompilerTarget    string                   // optional
}

// NewLoader creates a new Loader instance, applying any
// provided options.
func NewLoader(config Config) *Loader {
	// Validation
	if config.Version == "" {
		panic("version is required")
	}
	if config.BaseDirectory == "" {
		panic("a base directory is required")
	}
	if config.Sysfs == nil {
		panic("sysfs is required")
	}

	if config.CompilerTarget == "" {
		config.CompilerTarget = "terraform"
	}

	l := &Loader{
		baseDirectory:     config.BaseDirectory,
		overrideDirectory: config.OverrideDirectory,
		version:           config.Version,
		sysfs:             config.Sysfs,
		compilerTarget:    config.CompilerTarget,
	}

	return l
}

func (l *Loader) LoadProducts() {
	if l.version == "" {
		log.Printf("No version specified, assuming ga")
		l.version = "ga"
	}

	var allProductFiles []string = make([]string, 0)

	files, err := filepath.Glob(filepath.Join(l.baseDirectory, "products/**/product.yaml"))
	if err != nil {
		panic(err)
	}
	for _, filePath := range files {
		dir := filepath.Dir(filePath)
		allProductFiles = append(allProductFiles, fmt.Sprintf("products/%s", filepath.Base(dir)))
	}

	log.Printf("Using base directory %q", l.baseDirectory)
	if l.overrideDirectory != "" {
		log.Printf("Using override directory %q", l.overrideDirectory)
		overrideFiles, err := filepath.Glob(filepath.Join(l.overrideDirectory, "products/**/product.yaml"))
		if err != nil {
			panic(err)
		}
		for _, filePath := range overrideFiles {
			product, err := filepath.Rel(l.overrideDirectory, filePath)
			if err != nil {
				panic(err)
			}
			dir := filepath.Dir(product)
			productFile := fmt.Sprintf("products/%s", filepath.Base(dir))
			if !slices.Contains(allProductFiles, productFile) {
				allProductFiles = append(allProductFiles, productFile)
			}
		}
	}

	l.Products = l.batchLoadProducts(allProductFiles)

	// Set up ResourcePrefixPkgMap now that all products are loaded.
	runtime := api.Runtime{
		// Hardcode a few unusually-named handwritten resources. These are among the oldest resources
		// in the provider; we shouldn't be adding more to this list.
		ResourcePrefixPkgMap: map[string]string{
			"google_project":         "services/resourcemanager",
			"google_folder":          "services/resourcemanager",
			"google_organization":    "services/resourcemanager",
			"google_service_account": "services/resourcemanager",
		},
	}
	prefixCount := map[string]int{}
	for _, p := range l.Products {
		prefix := fmt.Sprintf("google_%s_", p.TerraformName())
		runtime.ResourcePrefixPkgMap[prefix] = "services/" + strings.ToLower(p.ApiName)
		prefixCount[prefix] += 1
		if prefixCount[prefix] > 1 {
			delete(runtime.ResourcePrefixPkgMap, prefix)
		}
		// Always add resources with legacy_name
		for _, r := range p.Objects {
			if r.LegacyName != "" && !strings.HasPrefix(r.LegacyName, prefix) {
				runtime.ResourcePrefixPkgMap[r.LegacyName] = "services/" + strings.ToLower(p.ApiName)
			}
		}
	}
	// For products that share a prefix, add the individual resources instead.
	for _, p := range l.Products {
		prefix := fmt.Sprintf("google_%s_", p.TerraformName())
		if prefixCount[prefix] > 1 {
			for _, r := range p.Objects {
				runtime.ResourcePrefixPkgMap[r.TerraformName()] = "services/" + strings.ToLower(p.ApiName)
			}
		}
	}
	for _, p := range l.Products {
		p.Runtime = runtime
		for _, r := range p.Objects {
			r.Runtime = runtime
		}
	}
}

func (l *Loader) batchLoadProducts(productNames []string) map[string]*api.Product {
	products := make(map[string]*api.Product)

	// Create result type for clarity
	type loadResult struct {
		name    string
		product *api.Product
		err     error
	}

	// Buffered channel to prevent goroutine blocking
	productChan := make(chan loadResult, len(productNames))

	// Use WaitGroup for proper synchronization
	var wg sync.WaitGroup

	// Launch all goroutines
	for _, productName := range productNames {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()

			start := time.Now()
			product, err := l.LoadProduct(name)
			google.LogVerbose("%s: loaded in %s", name, time.Since(start).Round(time.Millisecond))
			productChan <- loadResult{
				name:    name,
				product: product,
				err:     err,
			}
		}(productName)
	}

	wg.Wait()
	close(productChan)

	// Collect results as they complete
	loadFailureCount := 0
	for result := range productChan {
		if result.err != nil {
			// Check if the error is the specific "version not found" error
			var versionErr *ErrProductVersionNotFound
			if errors.As(result.err, &versionErr) {
				continue
			}

			loadFailureCount++
			log.Printf("Error loading %s: %v", result.name, result.err)
			continue
		}
		products[result.name] = result.product
	}
	if loadFailureCount > 0 {
		log.Fatalf("Failed to load %d products", loadFailureCount)
	}

	return products
}

// Load compiles a product with all its resources from the given path and optional overrides
// This loads the product configuration and all its resources into memory without generating any files
func (l *Loader) LoadProduct(productName string) (*api.Product, error) {
	p := &api.Product{}
	productYamlPath := filepath.Join(productName, "product.yaml")

	var productOverridePath string
	if l.overrideDirectory != "" {
		productOverridePath = filepath.Join(l.overrideDirectory, productYamlPath)
	}

	baseProductPath := filepath.Join(l.baseDirectory, productYamlPath)

	baseProductExists := Exists(baseProductPath)
	overrideProductExists := Exists(productOverridePath)

	if !(baseProductExists || overrideProductExists) {
		return nil, fmt.Errorf("%s does not contain a product.yaml file", productName)
	}

	// Compile the product configuration
	if overrideProductExists {
		if baseProductExists {
			api.Compile(baseProductPath, p)
			overrideApiProduct := &api.Product{}
			api.Compile(productOverridePath, overrideApiProduct)
			api.Merge(reflect.ValueOf(p).Elem(), reflect.ValueOf(*overrideApiProduct), l.version)
		} else {
			api.Compile(productOverridePath, p)
		}
	} else {
		api.Compile(baseProductPath, p)
	}

	// Check if product exists at the requested l.Version
	if !p.ExistsAtVersionOrLower(l.version) {
		return nil, &ErrProductVersionNotFound{ProductName: productName, Version: l.version}
	}

	// Compile all resources
	p.PackagePath = productName
	resources, err := l.loadResources(p)
	if err != nil {
		return nil, err
	}

	p.Version = p.VersionObjOrClosest(l.version)

	p.Objects = resources
	p.SetCompiler(l.compilerTarget)
	p.Validate()

	return p, nil
}

type varsReplacingFS struct {
	google.ReadDirReadFileFS
}

func (v varsReplacingFS) ReadFile(name string) ([]byte, error) {
	content, err := v.ReadDirReadFileFS.ReadFile(name)
	if err != nil {
		return nil, err
	}

	if strings.Contains(name, "examples/") {
		modified := strings.ReplaceAll(string(content), "$.Vars", "$.ResourceIdVars")
		return []byte(modified), nil
	}
	return content, nil
}

func NewVarsReplacingFS(inner google.ReadDirReadFileFS) google.ReadDirReadFileFS {
	return varsReplacingFS{inner}
}

// resourceLoadSem bounds how many resources are loaded concurrently across all products.
var resourceLoadSem = make(chan struct{}, runtime.GOMAXPROCS(0))

// loadResources loads all resources for a product
func (l *Loader) loadResources(product *api.Product) ([]*api.Resource, error) {
	var resources []*api.Resource

	// Get base resource files
	resourceFiles, err := filepath.Glob(filepath.Join(l.baseDirectory, product.PackagePath, "*"))
	if err != nil {
		return nil, fmt.Errorf("cannot get resource files: %v", err)
	}

	// Collect base resources to compile (skip those that will be merged with overrides)
	var baseResourcePaths []string
	for _, resourceYamlPath := range resourceFiles {
		if filepath.Base(resourceYamlPath) == "product.yaml" || filepath.Ext(resourceYamlPath) != ".yaml" {
			continue
		}
		relPath, err := filepath.Rel(l.baseDirectory, resourceYamlPath)
		if err != nil {
			return nil, fmt.Errorf("returned %q is not relative to %q", resourceYamlPath, l.baseDirectory)
		}

		// Skip if resource will be merged in the override loop
		if l.overrideDirectory != "" {
			overrideResourceExists := Exists(l.overrideDirectory, relPath)
			if overrideResourceExists {
				continue
			}
		}
		baseResourcePaths = append(baseResourcePaths, resourceYamlPath)
	}

	// Compile base resources concurrently. Loading a resource only touches that
	// resource (and reads the product), so resources within a product are
	// independent. Products already load in parallel with one another, but the
	// largest product would otherwise be the critical path of the load phase.
	resources = make([]*api.Resource, len(baseResourcePaths))
	var wg sync.WaitGroup
	for i, resourceYamlPath := range baseResourcePaths {
		wg.Add(1)
		go func(i int, resourceYamlPath string) {
			defer wg.Done()
			resourceLoadSem <- struct{}{}
			defer func() { <-resourceLoadSem }()
			resources[i] = l.loadResource(product, resourceYamlPath, "")
		}(i, resourceYamlPath)
	}
	wg.Wait()

	// Compile override resources
	if l.overrideDirectory != "" {
		resources, err = l.reconcileOverrideResources(product, resources)
		if err != nil {
			return nil, err
		}
	}
	// Sort resources by name for consistent output
	slices.SortFunc(resources, func(a, b *api.Resource) int {
		return strings.Compare(a.Name, b.Name)
	})

	return resources, nil
}

// reconcileOverrideResources handles resolution of override resources
func (l *Loader) reconcileOverrideResources(product *api.Product, resources []*api.Resource) ([]*api.Resource, error) {
	overrideFiles, err := filepath.Glob(filepath.Join(l.overrideDirectory, product.PackagePath, "*"))
	if err != nil {
		return nil, fmt.Errorf("cannot get override files: %v", err)
	}

	for _, overrideYamlPath := range overrideFiles {
		if filepath.Base(overrideYamlPath) == "product.yaml" || filepath.Ext(overrideYamlPath) != ".yaml" {
			continue
		}

		baseResourcePath := filepath.Join(l.baseDirectory, product.PackagePath, filepath.Base(overrideYamlPath))
		resource := l.loadResource(product, baseResourcePath, overrideYamlPath)
		resources = append(resources, resource)
	}

	return resources, nil
}

// loadResource loads a single resource with optional override
// baseResourcePath and overrideResourcePath are expected to be absolute paths.
func (l *Loader) loadResource(product *api.Product, baseResourcePath string, overrideResourcePath string) *api.Resource {
	resource := &api.Resource{}

	// Check if base resource exists
	baseResourceExists := Exists(baseResourcePath)
	baseRelPath, _ := filepath.Rel(l.baseDirectory, baseResourcePath)

	if baseResourceExists {
		resource.SourceYamlFile = baseRelPath
	} else {
		relPath, _ := filepath.Rel(l.overrideDirectory, overrideResourcePath)
		resource.SourceYamlFile = relPath
	}

	if overrideResourcePath != "" {
		if baseResourceExists {
			// Merge base and override
			api.Compile(baseResourcePath, resource)
			overrideResource := &api.Resource{}
			api.Compile(overrideResourcePath, overrideResource)
			api.Merge(reflect.ValueOf(resource).Elem(), reflect.ValueOf(*overrideResource), l.version)
		} else {
			// Override only
			api.Compile(overrideResourcePath, resource)
		}
	} else {
		// Base only
		api.Compile(baseResourcePath, resource)
		resource.SourceYamlFile = baseRelPath
	}

	// Set resource defaults and validate
	resource.TargetVersionName = l.version

	if resource.IamPolicy != nil && resource.IamPolicy.SampleConfigBody == "" {
		resource.IamPolicy.SampleConfigBody = resource.IamPolicy.ExampleConfigBody
		resource.IamPolicy.ExampleConfigBody = ""
	}

	// Convert Examples to Samples in memory after overrides are applied
	if len(resource.Examples) > 0 {
		var convertedSamples []*apiresource.Sample
		for _, e := range resource.Examples {
			// Create an in-memory custom wrapper over the fs for legacy template files
			if e.ConfigPath == "" {
				e.ConfigPath = fmt.Sprintf("templates/terraform/examples/%s.tf.tmpl", e.Name)
			}

			steps := []*apiresource.Step{
				{
					Name:              e.Name,
					ConfigPath:        e.ConfigPath,
					ResourceIdVars:    e.Vars,
					TestEnvVars:       e.TestEnvVars,
					TestVarsOverrides: e.TestVarsOverrides,
					OicsVarsOverrides: e.OicsVarsOverrides,
					MinVersion:        e.MinVersion,
					IgnoreReadExtra:   e.IgnoreReadExtra,
					ExcludeImportTest: e.ExcludeImportTest,
				},
			}
			sample := &apiresource.Sample{
				Name:                e.Name,
				SkipVcr:             e.SkipVcr,
				SkipTest:            e.SkipTest,
				SkipFunc:            e.SkipFunc,
				ExcludeTest:         e.ExcludeTest,
				ExcludeBasicDoc:     e.ExcludeDocs,
				ExternalProviders:   e.ExternalProviders,
				BootstrapIam:        e.BootstrapIam,
				MinVersion:          e.MinVersion,
				PrimaryResourceId:   e.PrimaryResourceId,
				PrimaryResourceType: e.PrimaryResourceType,
				RegionOverride:      e.RegionOverride,
				TGCSkipTest:         e.TGCSkipTest,
				Steps:               steps,
			}
			convertedSamples = append(convertedSamples, sample)
		}
		resource.Samples = append(convertedSamples, resource.Samples...)
		resource.Examples = nil
	}

	// SetDefault before AddExtraFields to ensure relevant metadata is available on existing fields
	resource.SetDefault(product)
	resource.TestSampleSetUp(l.sysfs)

	for _, e := range resource.Examples {
		if err := e.LoadHCLText(l.sysfs); err != nil {
			log.Fatal(err)
		}
	}

	return resource
}

func (l *Loader) AddExtraFields() error {
	if l.Products == nil {
		return errors.New("products have not been loaded into memory")
	}

	for _, product := range l.Products {
		for _, resource := range product.Objects {
			resource.Properties = resource.AddExtraFields(resource.PropertiesWithExcluded(), nil)
			// SetDefault after AddExtraFields to ensure relevant metadata is available for the newly generated fields
			resource.SetDefault(product)
		}
	}

	return nil
}

func (l *Loader) validateErrors(colorize bool) []error {
	if l.Products == nil {
		return []error{errors.New("products have not been loaded into memory")}
	}

	prefixErr := func(source string, e error) error {
		if colorize {
			return fmt.Errorf("%s%s%s: %w", utils.ColorRed, source, utils.ColorReset, e)
		}
		return fmt.Errorf("%s: %w", source, e)
	}

	var allErrs []error
	for _, pk := range slices.Sorted(maps.Keys(l.Products)) {
		product := l.Products[pk]
		// Validate sequential_test_group across all YAML-active resources before
		// ExcludeIfNotInVersion mutates obj.Exclude for the target version.
		if es := product.ValidateSequentialTestGroups(); len(es) > 0 {
			source := product.PackagePath
			if source == "" {
				source = product.Name
			}
			allErrs = append(allErrs, utils.TransformErrs(func(e error) error {
				return prefixErr(source, e)
			}, es)...)
		}

		ver := product.VersionObjOrClosest(l.version)
		for _, resource := range product.Objects {
			resource.ExcludeIfNotInVersion(ver)
			if es := resource.Validate(); len(es) > 0 {
				allErrs = append(allErrs, utils.TransformErrs(func(e error) error {
					return prefixErr(resource.SourceYamlFile, e)
				}, es)...)
			}
		}
	}
	return allErrs
}

// ValidateErrors runs product-level and resource-level validations across all
// loaded products in deterministic order and returns every error found.
func (l *Loader) ValidateErrors() []error {
	return l.validateErrors(false)
}

func (l *Loader) Validate() {
	if allErrs := l.validateErrors(true); len(allErrs) > 0 {
		log.Fatalf("%v", errors.Join(allErrs...))
	}
}

// CountProductsAndResources returns the number of products and resources that will be generated
// based on the productsToGenerate list and optional resourceToGenerate filter.
func (l *Loader) CountProductsAndResources(productsToGenerate []string, resourceToGenerate string) (int, int) {
	if l.Products == nil {
		return 0, 0
	}

	var productCount, resourceCount int
	for _, productApi := range l.Products {
		if len(productsToGenerate) > 0 && !slices.Contains(productsToGenerate, productApi.PackagePath) {
			continue
		}
		productCount++
		ver := productApi.VersionObjOrClosest(l.version)
		for _, object := range productApi.Objects {
			object.ExcludeIfNotInVersion(ver)
			if resourceToGenerate != "" && object.Name != resourceToGenerate {
				continue
			}
			if !object.IsExcluded() {
				resourceCount++
			}
		}
	}

	return productCount, resourceCount
}
