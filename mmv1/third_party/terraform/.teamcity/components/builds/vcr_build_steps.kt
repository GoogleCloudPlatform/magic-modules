/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package builds

import jetbrains.buildServer.configs.kotlin.BuildSteps
import jetbrains.buildServer.configs.kotlin.buildSteps.ScriptBuildStep

fun BuildSteps.checkVcrEnvironmentVariables() {
    step(ScriptBuildStep {
        name = "Setup for running VCR tests: feedback about user-supplied environment variables and available CLI tools"
        scriptContent = """
            #!/bin/bash
            echo "VCR TESTING ENVIRONMENT CHECKS - ENVs and CLI TOOLS"
            if [ "${'$'}VCR_MODE" = "" ]; then
                echo "VCR_MODE is not set"
                exit 1
            fi
            if [ "${'$'}VCR_PATH" = "" ]; then
                echo "VCR_PATH is not set"
                exit 1
            fi
            if [ "${'$'}GOOGLE_INFRA_PROJECT" = "" ]; then
                echo "GOOGLE_INFRA_PROJECT is not set"
                exit 1
            fi
            if [ "${'$'}VCR_BUCKET_NAME" = "" ]; then
                echo "VCR_BUCKET_NAME is not set"
                exit 1
            fi
            if [ "${'$'}TEST" = "" ]; then
                echo "TEST is not set - set it to a value like ./google/..., ./google/services/... or ./google-beta/services/compute"
                exit 1
            fi
            if [ "${'$'}TESTARGS" = "" ]; then
                echo "TESTARGS is not set - set it to a value like -run=TestAccFoobar"
                exit 1
            fi

            if ! command -v gcloud &> /dev/null   
            then
                echo "gcloud CLI not found"
                exit 1
            fi

            if ! command -v gsutil &> /dev/null   
            then
                echo "gsutil CLI not found"
                exit 1
            fi
        """.trimIndent()
        // ${'$'} is required to allow creating a script in TeamCity that contains
        // parts like ${GIT_HASH_SHORT} without having Kotlin syntax issues. For more info see:
        // https://youtrack.jetbrains.com/issue/KT-2425/Provide-a-way-for-escaping-the-dollar-sign-symbol-in-multiline-strings-and-string-templates
    })
}

fun BuildSteps.tagBuildToIndicateVcrMode() {
    step(ScriptBuildStep {
        name = "Set build tag to indicate if build is recording or replaying VCR cassettes"
        scriptContent = """
            #!/bin/bash
            echo "##teamcity[addBuildTag '${'$'}{VCR_MODE}']"
        """.trimIndent()
        // ${'$'} is required to allow creating a script in TeamCity that contains
        // parts like ${GIT_HASH_SHORT} without having Kotlin syntax issues. For more info see:
        // https://youtrack.jetbrains.com/issue/KT-2425/Provide-a-way-for-escaping-the-dollar-sign-symbol-in-multiline-strings-and-string-templates
    })
}

fun BuildSteps.runVcrAcceptanceTests() {
    step(ScriptBuildStep {
        name = "Run Tests"
        scriptContent =  """
        echo "VCR Testing: Running acceptance tests"
        echo "TESTARGS = ${'$'}TESTARGS"
        echo "TEST = ${'$'}TEST"

        go test ${'$'}TEST -v ${'$'}TESTARGS -timeout="%TIMEOUT%h" -test.parallel="%PARALLELISM%" -ldflags="-X=github.com/hashicorp/terraform-provider-google-beta/version.ProviderVersion=acc"
        """.trimIndent()
    })
}

private fun checkTransfer(bucket: String): String {
    // Local settings generation has no context parameters. Actual transfers require a configured bucket.
    require(bucket.matches(Regex("[A-Za-z0-9._-]*"))) { "Invalid VCR bucket configuration" }
    return """
        set -eu
        [[ "${'$'}VCR_MODE" == REPLAYING || "${'$'}VCR_MODE" == RECORDING ]] || { echo "Invalid VCR mode"; exit 1; }
        [[ "${'$'}VCR_PATH" == "${'$'}PWD/fixtures" && ! -L "${'$'}VCR_PATH" ]] || { echo "Invalid fixture directory"; exit 1; }
        [[ -n "${'$'}VCR_BUCKET_NAME" && "${'$'}VCR_BUCKET_NAME" == "$bucket" ]] || { echo "Unexpected VCR bucket"; exit 1; }
        [[ "${'$'}TC_BRANCH" =~ ^[A-Za-z0-9_-][A-Za-z0-9_.-]*(/[A-Za-z0-9_-][A-Za-z0-9_.-]*)*$ ]] ||
            { echo "Invalid cassette branch"; exit 1; }
    """.trimIndent()
}

private val authenticateVcrStorage = """
    umask 077
    export CLOUDSDK_CONFIG
    CLOUDSDK_CONFIG=$(mktemp -d)
    trap 'rm -rf -- "${'$'}CLOUDSDK_CONFIG"' EXIT
    echo "${'$'}{GOOGLE_CREDENTIALS}" > "${'$'}CLOUDSDK_CONFIG/account.json"
    unset GOOGLE_CREDENTIALS
    gcloud auth activate-service-account --key-file="${'$'}CLOUDSDK_CONFIG/account.json"
""".trimIndent()

fun BuildSteps.runVcrTestRecordingSetup(bucket: String) {
    step(ScriptBuildStep {
        name = "Setup for running VCR tests: if in REPLAY mode, download existing cassettes"
        scriptContent = """
            #!/bin/bash
            ${checkTransfer(bucket).prependIndent("            ").trimStart()}
            mkdir -p "${'$'}VCR_PATH"

            if [ "${'$'}VCR_MODE" = "RECORDING" ]; then
                echo "RECORDING MODE - skipping this build step; nothing needed from Cloud Storage bucket"
                exit 0
            fi

            echo "REPLAY MODE- retrieving cassettes from Cloud Storage bucket"

            ${authenticateVcrStorage.prependIndent("            ").trimStart()}

            echo "Copying files present in gs://${'$'}VCR_BUCKET_NAME/beta/fixtures/"
            gsutil -m cp "gs://${'$'}VCR_BUCKET_NAME/beta/fixtures/*" "${'$'}VCR_PATH"

            branch_files="gs://${'$'}VCR_BUCKET_NAME/beta/${'$'}TC_BRANCH/fixtures/*"
            if error=$(gsutil ls "${'$'}branch_files" 2>&1 >/dev/null); then
                gsutil -m cp "${'$'}branch_files" "${'$'}VCR_PATH"
            elif [[ "${'$'}error" == "CommandException: One or more URLs matched no objects." ]]; then
                echo "No branch cassettes; using the base fixtures"
            else
                echo "Cannot list branch cassettes: ${'$'}error" >&2
                exit 1
            fi

            echo "Finished"
        """.trimIndent()
        // ${'$'} is required to allow creating a script in TeamCity that contains
        // parts like ${GIT_HASH_SHORT} without having Kotlin syntax issues. For more info see:
        // https://youtrack.jetbrains.com/issue/KT-2425/Provide-a-way-for-escaping-the-dollar-sign-symbol-in-multiline-strings-and-string-templates
    })
}

fun BuildSteps.runVcrTestRecordingSaveCassettes(bucket: String) {
    step(ScriptBuildStep {
        name = "Tasks after running VCR tests: if in RECORDING mode, push new cassettes to GCS"
        scriptContent = """
            #!/bin/bash
            ${checkTransfer(bucket).prependIndent("            ").trimStart()}
            if [ "${'$'}VCR_MODE" = "REPLAYING" ]; then
                echo "REPLAYING MODE - skipping upload"
                exit 0
            fi

            shopt -s nullglob
            files=("${'$'}VCR_PATH"/*)
            recordings=("${'$'}VCR_PATH"/*.yaml)
            if (( ${'$'}{#recordings[@]} == 0 )); then
                echo "No cassette files found locally to upload to Cloud Storage bucket"
                exit 1
            fi

            for file in "${'$'}{files[@]}"; do
                [[ -f "${'$'}file" && ! -L "${'$'}file" && "${'$'}{file##*/}" =~ ^TestAcc[A-Za-z0-9_.-]*\.(yaml|seed)$ ]] ||
                    { echo "Unexpected cassette file" >&2; exit 1; }
            done
            ${authenticateVcrStorage.prependIndent("            ").trimStart()}
            destination="gs://${'$'}VCR_BUCKET_NAME/beta"
            if [[ "${'$'}TC_BRANCH" != refs/heads/main ]]; then
                destination+="/${'$'}TC_BRANCH"
            fi
            gsutil -m cp "${'$'}{files[@]}" "${'$'}destination/fixtures/"

            echo "Finished"
        """.trimIndent()
        // ${'$'} is required to allow creating a script in TeamCity that contains
        // parts like ${GIT_HASH_SHORT} without having Kotlin syntax issues. For more info see:
        // https://youtrack.jetbrains.com/issue/KT-2425/Provide-a-way-for-escaping-the-dollar-sign-symbol-in-multiline-strings-and-string-templates
    })
}