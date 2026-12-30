
There is no automation around this configuration, and it is expected to be run locally by an administrator. It specifies the configuration needed for a test environment where the full set of acceptance tests can be run.

Googlers can find record of internal requests at b/268353203.

## Enabling a new GCP service

Editing `main.tf` (`module "project-services".activate_apis`) does **not** enable an API on live CI projects—it only records the service for environment turnup and rebuilds.

When acceptance tests need a GCP service that is not yet listed in `main.tf`:

1. **Manually enable the API on the appropriate live CI projects first** (if you have access), so VCR presubmit and nightly runs on feature PRs do not fail or wait on the `.ci` PR:
   - `ci-test-project-188019` — Magic Modules PR VCR presubmits
   - `ci-test-project-nightly-beta` — `google-beta` nightly tests
   - `ci-test-project-nightly-ga` — `google` (GA) nightly tests (when applicable)

   ```bash
   gcloud services enable <service>.googleapis.com --project=<project>
   ```

   If you do not have access to these shared CI projects, ask a reviewer or maintainer to enable the service on the appropriate projects.
2. **Open a separate PR** adding `<service>.googleapis.com` (in alphabetical order) to `module "project-services".activate_apis` in `main.tf` with a `release-note:none` block. Do not bundle `.ci/` edits into a feature PR—keeping it separate keeps feature PRs single-purpose and avoids blocking them on `.ci/` review or checks. Once the API is enabled live, feature PRs do not need to wait for the `.ci` PR to merge.

Prerequisites:
- An existing organization (`var.org_id`, hosts the primary test project)
- A second existing organization (`var.org2_id`, dedicated per-environment target organization for org-level tests)
- An existing billing account where charges can be applied
- A second existing billing account where charges can be applied (used only for `TestAccProject_billing`)
- An existing billing account where subaccounts can be created
- A BeyondCorp subscription on the organization

After applying this configuration:
- Grant `roles/billing.user` to the new `hashicorp-test-runner` service account on `var.billing_account_id` (managed externally by the billing account administrators, not by this Terraform config)
- (Internal setup) Enable stubbed calls for GKE MultiCloud resources
- (Internal setup) Verify ownership of `hashicorptest.com` for new service account
- Enable Media CDN
- Enable Access Boundary permissions
- Enable BigQuery Table IAM conditions
- Deploy "Hello World" app: https://cloud.google.com/appengine/docs/flexible/go/create-app
    ```
    gcloud components install app-engine-go
    git clone https://github.com/GoogleCloudPlatform/golang-samples
    cp -r golang-samples/appengine_flexible/helloworld ./.
    cd helloworld
    gcloud app deploy --project=<project> --billing-project=<project>
    ```
- Create repo for "Hello World" function: https://cloud.google.com/source-repositories/docs/deploy-cloud-functions-version-control
    ```
    gcloud source repos create cloudfunctions-test-do-not-delete --project=<project>
    gcloud source repos clone cloudfunctions-test-do-not-delete --project=<project>
    cd cloudfunctions-test-do-not-delete
    curl https://raw.githubusercontent.com/GoogleCloudPlatform/magic-modules/main/mmv1/third_party/terraform/test-fixtures/http_trigger.js > index.js
    git add .
    git commit -m "Initial commit"
    git push origin main
    git checkout -b master
    git push origin master
    ```
- Enable Multi-Tenancy
    ```
    curl --header "Authorization: Bearer $(gcloud auth print-access-token -q)" --header "X-Goog-User-Project: <project>" -X POST https://identitytoolkit.googleapis.com/v2/projects/<project>/identityPlatform:initializeAuth
    curl --header "Content-Type: application/json" --header "Authorization: Bearer $(gcloud auth print-access-token -q)" --header "X-Goog-User-Project: <project>" -X PATCH https://identitytoolkit.googleapis.com/admin/v2/projects/<project>/config?updateMask=multiTenant -d '{"multiTenant": {"allowTenants": true}}'
    ```
- Add Group Admin role to new service account in the Google Workspace Admin Console: https://admin.google.com/ac/roles
- Add a new test user in the Google Workspace Admin Console: https://admin.google.com/ac/users
- Create a `support@` group in the Google Workspace Admin Console, add new service account as a member, and make it an owner
- Enroll in Cloud Armor Managed Protection Plus tier
- Add Cloud Identity Premium Plan to the Google Workspace domain
- Perform the Privileged Access Manager set-up https://pantheon.corp.google.com/iam-admin/pam/setup
- Upload a model with the name `tf-static-1` to the Vertex AI model registry
  - This should only be necessary until uploading new models is supported in the provider.
- (Org only) Enroll the org in the Premium tier of Security Control Center
- (Org only) Enable Compliance Manager https://cloud.google.com/security-command-center/docs/compliance-manager-enable
- Cross-project Artifact Registry reader grant for SaaS Runtime (ALM) UnitKind / Release tests:
    Grant the test runner service account and/or ALM service agent read access to the external test image repository:
    ```
    gcloud artifacts repositories add-iam-policy-binding test-repo \
        --project=<project> \
        --location=us-central1 \
        --member="serviceAccount:<test-service-account>" \
        --role="roles/artifactregistry.reader"
    gcloud iam service-accounts add-iam-policy-binding <service-account> \
        --project=<project> \
        --member="serviceAccount:<test-service-account>" \
        --role="roles/iam.serviceAccountUser"
    ```

Quotas that will need to be adjusted to support all tests:
- Project quota for the new service account
- Project quota for the billing account
- CPUS quota in `us-central1`
- AlloyDB cluster quota in `us-central1`
- Cloud Workstation cluster quota in `us-central1`
- VMWare Engine nodes per region in `southamerica-west1`
- VMWare Engine nodes across regions
- Looker `EnterpriseSubscriptionInstancesPerProjectPerRegion`. This must be requested manually from their team, and can't be self-served in the Cloud Console.
- aiplatform.googleapis.com/feature_store_online_serving_nodes (us-central1)
- compute.googleapis.com/firewalls
- compute.googleapis.com/global_in_use_addresses
- compute.googleapis.com/instance_group_managers (us-central1)
- compute.googleapis.com/networks
- compute.googleapis.com/read_requests_per_region (us-central1)
- compute.googleapis.com/regional_in_use_addresses (us-central1)
- compute.googleapis.com/regional_static_addresses (us-central1)
- compute.googleapis.com/routers
- compute.googleapis.com/c2_cpus (us-central1)
- compute.googleapis.com/n2_cpus (us-central1) to 36+
- VMware Engine standard 72 vCPUs nodes per region - southamerica-east1 to 21
- logging.googleapis.com/log_buckets_count to 200
- "Reasoning engine write requests per minute" for us-central1 to 20+
- aiplatform.googleapis.com/in_use_customer_managed_encryption_keys to 5+
