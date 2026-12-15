/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package builds

import jetbrains.buildServer.configs.kotlin.BuildStep
import jetbrains.buildServer.configs.kotlin.BuildSteps
import jetbrains.buildServer.configs.kotlin.buildSteps.ScriptBuildStep

private val vcrInputs = """
    [[ "${'$'}VCR_MODE" == RECORDING || "${'$'}VCR_MODE" == REPLAYING ]]
    [[ "${'$'}VCR_PATH" == "${'$'}PWD/fixtures" && ! -L "${'$'}VCR_PATH" ]]
    [[ "${'$'}GOOGLE_INFRA_PROJECT" =~ ^[a-z0-9][a-z0-9-]*$ ]]
    [[ "${'$'}VCR_BUCKET_NAME" =~ ^[a-z0-9][a-z0-9._-]*$ ]]
    [[ "${'$'}TC_BRANCH" =~ ^[A-Za-z0-9_][-A-Za-z0-9_./+@]*$ && "${'$'}TC_BRANCH" != *..* ]]
"""

private val vcrTests = """
    [[ "${'$'}TEST" != *[[:cntrl:]]* ]]
    read -r -a packages <<< "${'$'}TEST"
    (( ${'$'}{#packages[@]} > 0 ))
    for package in "${'$'}{packages[@]}"; do
        [[ "${'$'}package" =~ ^\./google(-beta)?(/[a-zA-Z0-9_-]+)*(/\.\.\.)?$ ]]
    done
    [[ "${'$'}TESTARGS" == -run=?* && "${'$'}TESTARGS" != *[[:cntrl:]]* ]]
"""

private val authenticate = """
    mkdir -m 700 .vcr-gcloud
    export CLOUDSDK_CONFIG="${'$'}PWD/.vcr-gcloud"
    trap 'rm -rf -- "${'$'}CLOUDSDK_CONFIG"' EXIT
    cat > "${'$'}CLOUDSDK_CONFIG/account.json" <<< "${'$'}GOOGLE_CREDENTIALS"
    gcloud auth activate-service-account --key-file="${'$'}CLOUDSDK_CONFIG/account.json"
    bucket="gs://${'$'}VCR_BUCKET_NAME/beta"
"""

fun BuildSteps.checkVcrEnvironmentVariables() {
    step(ScriptBuildStep {
        name = "Check VCR inputs and CLI tools"
        scriptContent = bash(vcrInputs, vcrTests, """
            command -v gcloud
            command -v gsutil
        """)
    })
}

fun BuildSteps.tagBuildToIndicateVcrMode() {
    step(ScriptBuildStep {
        name = "Set build tag to indicate if build is recording or replaying VCR cassettes"
        scriptContent = bash(vcrInputs, """echo "##teamcity[addBuildTag '${'$'}VCR_MODE']"""")
    })
}

fun BuildSteps.runVcrAcceptanceTests() {
    step(ScriptBuildStep {
        name = "Run Tests"
        scriptContent = bash(testInputs, vcrInputs, vcrTests, """
            go test "${'$'}{packages[@]}" -v "${'$'}TESTARGS" -timeout="${'$'}{TC_TIMEOUT}h" \
                -test.parallel="${'$'}TC_PARALLELISM" -ldflags="-X=github.com/hashicorp/terraform-provider-google-beta/version.ProviderVersion=acc"
        """)
    })
}

fun BuildSteps.runVcrTestRecordingSetup() {
    step(ScriptBuildStep {
        name = "Setup for running VCR tests: if in REPLAY mode, download existing cassettes"
        scriptContent = bash(vcrInputs, """
            mkdir -p -- "${'$'}VCR_PATH"
            [[ "${'$'}VCR_MODE" == REPLAYING ]] || exit 0
        """, authenticate, """
            gsutil -m cp "${'$'}bucket/fixtures/*" "${'$'}VCR_PATH"
            gsutil -m cp "${'$'}bucket/${'$'}TC_BRANCH/fixtures/*" "${'$'}VCR_PATH" || echo "Optional branch cassettes unavailable"
        """)
    })
}

fun BuildSteps.runVcrTestRecordingSaveCassettes() {
    step(ScriptBuildStep {
        name = "Tasks after running VCR tests: if in RECORDING mode, push new cassettes to GCS"
        executionMode = BuildStep.ExecutionMode.RUN_ON_FAILURE
        scriptContent = bash(vcrInputs, """
            [[ "${'$'}VCR_MODE" == RECORDING ]] || exit 0
            shopt -s nullglob
            files=("${'$'}VCR_PATH"/*)
            (( ${'$'}{#files[@]} > 0 ))
        """, authenticate, """
            if [[ "${'$'}TC_BRANCH" != refs/heads/main ]]; then
                bucket="${'$'}bucket/${'$'}TC_BRANCH"
            fi
            gsutil -m cp "${'$'}{files[@]}" "${'$'}bucket/fixtures/"
        """)
    })
}
