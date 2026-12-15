/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package builds

import jetbrains.buildServer.configs.kotlin.BuildSteps
import jetbrains.buildServer.configs.kotlin.buildSteps.ScriptBuildStep

// NOTE: this file includes Extensions of the Kotlin DSL class BuildSteps
// This allows us to reuse code in the config easily, while ensuring the same build steps can be used across builds.
// See the class's documentation: https://teamcity.jetbrains.com/app/dsl-documentation/root/build-steps/index.html

fun BuildSteps.configureGoEnv() {
    step(ScriptBuildStep {
        name = "Configure Go version using .go-version file"
        scriptContent = """
            #!/bin/bash
            set -e

            unset GOOGLE_CREDENTIALS_GCS
            for level in "${'$'}TF_LOG" "${'$'}TF_LOG_CORE" "${'$'}TF_LOG_SDK_FRAMEWORK"; do
                case "${'$'}level" in
                    ${logLevels.joinToString("|")}) ;;
                    *) echo "Unsupported Terraform logging level"; exit 1 ;;
                esac
            done
            GO_VERSION=$(goenv local)
            goenv install -s "${'$'}{GO_VERSION}"
            goenv rehash

            # Verify the goenv-installed Go toolchain itself (pinned via GOENV_VERSION and
            # GOTOOLCHAIN=local) because `goenv install -s` skips reinstalling whenever the
            # version's `bin/` directory exists, even after a truncated extraction:
            #   1. `go version`: `go` binary is present and runnable
            #   2. `go tool compile -V`: compiler binary under `pkg/tool` is intact
            #   3. `go tool link -V`: linker binary under `pkg/tool` is intact
            #   4. `go list -deps net/http testing unsafe`: stdlib `src/` packages are present
            #      (explicit packages are required because `go list std` exits 0 with a warning
            #      when `src/` is truncated)
            # A non-zero exit code from any of these (e.g. `package ... is not in std`) signals
            # a corrupted installation and triggers a clean reinstall.
            verify_go_install() {
                GOENV_VERSION="${'$'}{GO_VERSION}" GOTOOLCHAIN=local go version >/dev/null &&
                GOENV_VERSION="${'$'}{GO_VERSION}" GOTOOLCHAIN=local go tool compile -V >/dev/null &&
                GOENV_VERSION="${'$'}{GO_VERSION}" GOTOOLCHAIN=local go tool link -V >/dev/null &&
                GOENV_VERSION="${'$'}{GO_VERSION}" GOTOOLCHAIN=local go list -deps net/http testing unsafe >/dev/null
            }

            if ! VERIFY_OUTPUT=$(verify_go_install 2>&1); then
                echo "Detected corrupted Go ${'$'}{GO_VERSION} installation:"
                echo "${'$'}{VERIFY_OUTPUT}"
                echo "Reinstalling Go ${'$'}{GO_VERSION}..."
                goenv uninstall -f "${'$'}{GO_VERSION}"
                goenv install -f "${'$'}{GO_VERSION}"
                goenv rehash
                verify_go_install
            fi
        """.trimIndent()
        // ${'$'} is required to allow creating a script in TeamCity that contains
        // parts like ${GO_VERSION} without having Kotlin syntax issues. For more info see:
        // https://youtrack.jetbrains.com/issue/KT-2425/Provide-a-way-for-escaping-the-dollar-sign-symbol-in-multiline-strings-and-string-templates
    })
}

fun BuildSteps.setGitCommitBuildId() {
    step(ScriptBuildStep {
        name = "Set build id as shortened git commit hash"
        scriptContent = """
            #!/bin/bash
            GIT_HASH="${'$'}TC_REVISION"
            [[ "${'$'}GIT_HASH" =~ ^[a-fA-F0-9]{7,64}$ ]] || { echo "Invalid revision"; exit 1; }
            GIT_HASH_SHORT=${'$'}{GIT_HASH:0:7}
            echo "##teamcity[buildNumber '${'$'}{GIT_HASH_SHORT}']"
        """.trimIndent()
        // ${'$'} is required to allow creating a script in TeamCity that contains
        // parts like ${GIT_HASH_SHORT} without having Kotlin syntax issues. For more info see:
        // https://youtrack.jetbrains.com/issue/KT-2425/Provide-a-way-for-escaping-the-dollar-sign-symbol-in-multiline-strings-and-string-templates
    })
}

fun BuildSteps.tagBuildToIndicateTriggerMethod() {
    step(ScriptBuildStep {
        name = "Set build tag to indicate if build is run automatically or manually triggered"
        scriptContent = """
            #!/bin/bash
            TRIGGERED_BY_USERNAME="${'$'}TC_TRIGGER_USER"

            if [[ "${'$'}TRIGGERED_BY_USERNAME" = "n/a" ]] ; then
                echo "Build was triggered as part of automated testing. We know this because the \`triggeredBy.username\` value was \`n/a\`, value: ${'$'}{TRIGGERED_BY_USERNAME}"
                TAG="cron-trigger"
                echo "##teamcity[addBuildTag '${'$'}{TAG}']"
            else
                echo "Build was triggered manually. We know this because \`triggeredBy.username\` has a non- \`n/a\` value: ${'$'}{TRIGGERED_BY_USERNAME}"
                TAG="manual-trigger"
                echo "##teamcity[addBuildTag '${'$'}{TAG}']"
            fi
        """.trimIndent()
        // ${'$'} is required to allow creating a script in TeamCity that contains
        // parts like ${GIT_HASH_SHORT} without having Kotlin syntax issues. For more info see:
        // https://youtrack.jetbrains.com/issue/KT-2425/Provide-a-way-for-escaping-the-dollar-sign-symbol-in-multiline-strings-and-string-templates
    })
}

const val coreVersionPattern = "[0-9]+[.][0-9]+[.][0-9]+(-[A-Za-z0-9]+([.-][A-Za-z0-9]+)*)?"

fun BuildSteps.downloadTerraformBinary() {
    step(ScriptBuildStep {
        name = "Download Terraform"
        scriptContent = """
        #!/bin/bash
        set -euo pipefail
        unset GOOGLE_CREDENTIALS_GCS
        version="${'$'}TERRAFORM_CORE_VERSION"
        [[ "${'$'}version" =~ ^$coreVersionPattern$ ]] || { echo "Invalid Terraform version"; exit 1; }
        [[ "${'$'}TF_ACC_TERRAFORM_PATH" == "${'$'}PWD/tools/terraform" ]] || { echo "Unexpected Terraform path"; exit 1; }
        url="https://releases.hashicorp.com/terraform/${'$'}version"
        archive="terraform_${'$'}{version}_linux_amd64.zip"
        mkdir -p tools
        tmp=$(mktemp -d tools/core.XXXXXXXX)
        trap 'rm -f "${'$'}tmp/sums" "${'$'}tmp/download.zip" "${'$'}tmp/terraform"; rmdir "${'$'}tmp"' EXIT
        wget -nv -O "${'$'}tmp/sums" "${'$'}url/terraform_${'$'}{version}_SHA256SUMS"
        expected=$(awk -v name="${'$'}archive" '${'$'}2 == name {print ${'$'}1}' "${'$'}tmp/sums")
        [[ "${'$'}expected" =~ ^[0-9a-f]{64}$ ]] || { echo "Expected one Terraform checksum"; exit 1; }
        wget -nv -O "${'$'}tmp/download.zip" "${'$'}url/${'$'}archive"
        echo "${'$'}expected  ${'$'}tmp/download.zip" | sha256sum -c -
        unzip -q "${'$'}tmp/download.zip" terraform -d "${'$'}tmp"
        mv -fT "${'$'}tmp/terraform" tools/terraform
        """.trimIndent()
    })
}

// RunSweepers runs sweepers, and relies on set build configuration parameters
fun BuildSteps.runSweepers(sweeperStepName: String, path: String, region: String, selector: String) {
    require(path in listOf("./google/sweeper", "./google-beta/sweeper"))
    require(region == "us-central1")
    require(selector in listOf("", "GoogleProject", "GoogleFolder"))
    val skipGlobal = if (selector.isEmpty()) "1" else ""
    step(ScriptBuildStep{
        name = sweeperStepName
        scriptContent = """
            #!/bin/bash
            set -euo pipefail
            if [[ "${'$'}SWEEPER_REGIONS" != "$region" || "${'$'}{SWEEP_RUN:-}" != "$selector" ||
                  "${'$'}{SKIP_PROJECT_SWEEPER:-}" != "$skipGlobal" || "${'$'}{SKIP_FOLDER_SWEEPER:-}" != "$skipGlobal" ||
                  "${'$'}TEST_PREFIX" != TestAcc ]]; then
                echo "Sweeper settings do not match this build configuration"
                exit 1
            fi
            go test -v "$path" -run=TestAcc -sweep="$region" -sweep-allow-failures -sweep-run="$selector" -timeout 30m -json
        """.trimIndent()
    })
}

private val compileDiffRunner = """
    module=$(go env GOMOD)
    root=$(dirname "${'$'}module")
    (cd "${'$'}root" && go build -o teamcity-diff-test ./scripts/teamcitytestscripts)
""".trimIndent()

val validateTestInputs = """
    set -euo pipefail
    unset GOOGLE_CREDENTIALS_GCS
    export LC_ALL=C
    [[ "${'$'}PARALLELISM" =~ ^$positiveNumberPattern$ ]] || { echo "Invalid PARALLELISM"; exit 1; }
    [[ "${'$'}TIMEOUT" =~ ^$positiveNumberPattern$ ]] || { echo "Invalid TIMEOUT"; exit 1; }
    [[ "${'$'}TEST_PREFIX" =~ ^($testSelectorPattern)$ ]] || { echo "Invalid TEST_PREFIX"; exit 1; }
    pattern='^TestAcc'
    if [[ "${'$'}TEST_PREFIX" != TestAcc ]]; then
        pattern="^(${'$'}{TEST_PREFIX//,/|})$"
    fi
""".trimIndent()

val checkSelection = """
    if [[ "${'$'}TEST_PREFIX" != TestAcc ]]; then
        IFS=, read -ra requested <<< "${'$'}TEST_PREFIX"
        seen=","
        for name in "${'$'}{requested[@]}"; do
            if [[ "${'$'}seen" == *",${'$'}name,"* ]] || ! grep -Fxq -- "${'$'}name" <<< "${'$'}listing"; then
                echo "Missing or duplicate test: ${'$'}name"
                exit 1
            fi
            seen+="${'$'}name,"
        done
    fi
""".trimIndent()

// RunAcceptanceTests runs tests for a given directory, using either:
// - TeamCity's test runner - stops remaining tests after a failure
// - jen20/teamcity-go-test - allows tests to continue after a failure, and requires a test binary
private fun BuildSteps.runPackageTests(testStepName: String, runnerName: String, runner: String, setup: String = "") {
    if (UseTeamCityGoTest) {
        step(ScriptBuildStep {
            name = testStepName
            workingDir = "%PACKAGE_PATH%"
            scriptContent = """
                #!/bin/bash
                ${validateTestInputs.prependIndent("                ").trimStart()}
                if [[ "${'$'}TEST_PREFIX" != TestAcc ]]; then
                    listing=$(go test -list "${'$'}pattern" .)
                    ${checkSelection.prependIndent("                    ").trimStart()}
                fi
                go test -v . -timeout="${'$'}{TIMEOUT}h" -test.parallel="${'$'}PARALLELISM" -run="${'$'}pattern" -json
            """.trimIndent()
        })
    } else {
        step(ScriptBuildStep {
            name = "Compile Test Binary"
            workingDir = "%PACKAGE_PATH%"
            scriptContent = """
                #!/bin/bash
                ${validateTestInputs.prependIndent("                ").trimStart()}
                rm -f ./test-binary
                go test -c -o test-binary
            """.trimIndent()
        })

        step(ScriptBuildStep {
            name = runnerName
            workingDir = "%PACKAGE_PATH%"
            scriptContent = """
                #!/bin/bash
                ${validateTestInputs.prependIndent("                ").trimStart()}
                if [[ ! -f ./test-binary ]]; then
                    has_tests=$(go list -f '{{if or .TestGoFiles .XTestGoFiles}}yes{{else}}no{{end}}' .)
                    if [[ "${'$'}TEST_PREFIX" == TestAcc && "${'$'}has_tests" == no ]]; then
                        echo "No test files in this package"
                        exit 0
                    fi
                    echo "Missing test-binary for ${'$'}TEST_PREFIX" >&2
                    exit 1
                fi
                listing=$(./test-binary -test.list="${'$'}pattern")
                ${checkSelection.prependIndent("                ").trimStart()}
                if [[ -z "${'$'}listing" ]]; then
                    echo "No acceptance tests in this package"
                    exit 0
                fi
                while IFS= read -r name; do
                    [[ "${'$'}name" =~ ^TestAcc[A-Za-z0-9_]*$ ]] || { echo "Unexpected discovery output"; exit 1; }
                done <<< "${'$'}listing"
                ${setup.prependIndent("                ").trimStart()}
                $runner -test ./test-binary -parallelism "${'$'}PARALLELISM" -timeout "${'$'}{TIMEOUT}h" <<< "${'$'}listing"
            """.trimIndent()
        })
    }
}

fun BuildSteps.runAcceptanceTests() = runPackageTests("Run Tests", "Run via jen20/teamcity-go-test", "teamcity-go-test")

fun BuildSteps.saveArtifactsToGCS() {
    step(ScriptBuildStep {
        name = "Tasks after running nightly tests: push artifacts(debug logs) to GCS"
        scriptContent = """
            #!/bin/bash
            set -eu
            unset GOOGLE_CREDENTIALS
            echo "Post-test step - storage artifacts(debug logs) to GCS"

            if ! compgen -G "./debug*" > /dev/null; then
                echo "No debug artifacts found; skipping GCS upload"
                exit 0
            fi

            # Authenticate gcloud CLI
            umask 077
            export CLOUDSDK_CONFIG
            CLOUDSDK_CONFIG=$(mktemp -d)
            trap 'rm -rf -- "${'$'}CLOUDSDK_CONFIG"' EXIT
            echo "${'$'}{GOOGLE_CREDENTIALS_GCS}" > "${'$'}CLOUDSDK_CONFIG/account.json"
            unset GOOGLE_CREDENTIALS_GCS
            gcloud auth activate-service-account --key-file="${'$'}CLOUDSDK_CONFIG/account.json"

            # Get current date for nightly tests
            CURRENT_DATE=$(date +"%%Y-%%m-%%d") 
            # "%%" is used to escape "%" see details at https://www.jetbrains.com/help/teamcity/9.0/defining-and-using-build-parameters-in-build-configuration.html#using-build-parameters-in-build-configuration-settings

            # Detect Trigger Method 
            TRIGGERED_BY_USERNAME="${'$'}TC_TRIGGER_USER"
            BRANCH_NAME="${'$'}TC_BRANCH"
            if [[ "${'$'}TRIGGERED_BY_USERNAME" = "n/a" ]] ; then
                echo "Build was triggered as part of automated testing. We know this because the \`triggeredBy.username\` value was \`n/a\`, value: ${'$'}{TRIGGERED_BY_USERNAME}"
                FOLDER="nightly/${'$'}TC_PROJECT/${'$'}{CURRENT_DATE}"
            else
                echo "Build was triggered manually. We know this because \`triggeredBy.username\` has a non- \`n/a\` value: ${'$'}{TRIGGERED_BY_USERNAME}"
                FOLDER="manual/${'$'}TC_PROJECT/${'$'}{BRANCH_NAME}"
            fi

            echo "Uploading artifacts to GCS folder: ${'$'}{FOLDER}"
            # Copy logs to GCS
            gsutil -m cp ./debug* "gs://teamcity-logs/${'$'}FOLDER/${'$'}BUILD_NUMBER/"

            echo "BUILD_NUMBER: ${'$'}{BUILD_NUMBER}"

            echo "Finished"
        """.trimIndent()
        // ${'$'} is required to allow creating a script in TeamCity that contains
        // parts like ${GIT_HASH_SHORT} without having Kotlin syntax issues. For more info see:
        // https://youtrack.jetbrains.com/issue/KT-2425/Provide-a-way-for-escaping-the-dollar-sign-symbol-in-multiline-strings-and-string-templates
    })
}

// The S3 plugin we use to upload artifacts to S3 (enabling them to be accessed via the TeamCity UI later) has a limit of
// 1000 artifacts to be uploaded at a time. To avoid a situation where no artifacts are uploaded as a result of exceeding this
// limit we archive all the debug logs if they equal or exceed 1000 for a given build.
fun BuildSteps.archiveArtifactsIfOverLimit() {
    step(ScriptBuildStep {
        name = "Tasks after running nightly tests: archive artifacts(debug logs) if there are >=1000 before S3 upload"
        scriptContent = """
            #!/bin/bash
            echo "Post-test step - archive artifacts(debug logs) if there are >=1000 before S3 upload"

            # Get number of artifacts created
            shopt -s nullglob
            artifacts=(./debug*)
            ARTIFACT_COUNT=${'$'}{#artifacts[@]}

            if test ${'$'}ARTIFACT_COUNT -lt "1000"; then
                echo "Found <1000 debug artifacts; we won't archive them before upload to S3"
                exit 0
            fi

            echo "Found >=1000 debug artifacts; archiving before upload to S3"

            # Make tarball of all debug logs
            # Name should look similar to: debug-google-d2503f7-253644-TerraformProviders_GoogleCloud_GOOGLE_NIGHTLYTESTS_GOOGLE_PACKAGE_ACCESSAPPROVAL.tar.gz
            ARCHIVE_NAME="debug-${'$'}PROVIDER_NAME-${'$'}BUILD_NUMBER-${'$'}TC_BUILD_TYPE-archive.tar.gz"
            tar -czf "${'$'}ARCHIVE_NAME" "${'$'}{artifacts[@]}" || exit 1

            # Fail loudly if archive not made as expected
            if [ ! -f "${'$'}ARCHIVE_NAME" ]; then
                echo "Archive file ${'$'}ARCHIVE_NAME not found!"

                # Allow sanity checking
                echo "Listing checkout contents"
                ls

                exit 1
            fi

            # Remove all debug logs. These are all .txt files due to the effects of TF_LOG_PATH_MASK.
            rm ./debug*.txt

            # Allow sanity checking
            echo "Listing debug artifacts"
            ls debug*

            echo "Finished"
        """.trimIndent()
        // ${'$'} is required to allow creating a script in TeamCity that contains
        // parts like ${GIT_HASH_SHORT} without having Kotlin syntax issues. For more info see:
        // https://youtrack.jetbrains.com/issue/KT-2425/Provide-a-way-for-escaping-the-dollar-sign-symbol-in-multiline-strings-and-string-templates
    })
}

fun BuildSteps.runDiffTests() = runPackageTests(
    "Run Diff Tests", "Run via scripts/teamcitytestscripts/teamcity-diff-test",
    "\"${'$'}root/teamcity-diff-test\"", compileDiffRunner
)
