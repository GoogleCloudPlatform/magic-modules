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
            GIT_HASH=%system.build.vcs.number%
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
            TRIGGERED_BY_USERNAME=%teamcity.build.triggeredBy.username%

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

fun BuildSteps.downloadTerraformBinary() {
    // https://releases.hashicorp.com/terraform/0.12.28/terraform_0.12.28_linux_amd64.zip
    val terraformUrl = "https://releases.hashicorp.com/terraform/%env.TERRAFORM_CORE_VERSION%/terraform_%env.TERRAFORM_CORE_VERSION%_linux_amd64.zip"
    step(ScriptBuildStep {
        name = "Download Terraform"
        scriptContent = """
        #!/bin/bash
        echo "Downloading Terraform version %env.TERRAFORM_CORE_VERSION%"
        mkdir -p tools
        wget -O tf.zip $terraformUrl
        unzip tf.zip
        mv terraform tools/
        """.trimIndent()
    })
}

// RunSweepers runs sweepers, and relies on set build configuration parameters
fun BuildSteps.runSweepers(sweeperStepName: String) {
    step(ScriptBuildStep{
        name = sweeperStepName
        scriptContent = "go test -v \"%PACKAGE_PATH%\" -run=\"%TEST_PREFIX%\" -sweep=\"%SWEEPER_REGIONS%\" -sweep-allow-failures -sweep-run=\"%SWEEP_RUN%\" -timeout 30m -json"
    })
}

private val compileDiffRunner = """
    module=$(go env GOMOD)
    root=$(dirname "${'$'}module")
    (cd "${'$'}root" && go build -o teamcity-diff-test ./scripts/teamcitytestscripts)
""".trimIndent()

fun testInputChecks(maxParallelism: Int) = """
    set -euo pipefail
    unset GOOGLE_CREDENTIALS_GCS
    export LC_ALL=C
    [[ "${'$'}PARALLELISM" =~ ^[1-9][0-9]?$ && "${'$'}PARALLELISM" -le $maxParallelism ]] || { echo "Expected PARALLELISM 1-$maxParallelism"; exit 1; }
    [[ "${'$'}TIMEOUT" =~ ^[1-9][0-9]?$ && "${'$'}TIMEOUT" -le $maxTestHours ]] || { echo "Expected TIMEOUT 1-$maxTestHours"; exit 1; }
    [[ ${'$'}{#TEST_PREFIX} -le 4096 && "${'$'}TEST_PREFIX" =~ ^($testSelectorPattern)$ ]] || { echo "Invalid TEST_PREFIX"; exit 1; }
    pattern='^TestAcc'
    if [[ "${'$'}TEST_PREFIX" != TestAcc ]]; then
        pattern="^(${'$'}{TEST_PREFIX//,/|})$"
    fi
""".trimIndent()

private val checkRequestedTests = """
    IFS=, read -ra requested <<< "${'$'}TEST_PREFIX"
    seen=","
    for name in "${'$'}{requested[@]}"; do
        [[ "${'$'}seen" != *",${'$'}name,"* ]] || { echo "Duplicate test: ${'$'}name" >&2; exit 1; }
        grep -Fxq -- "${'$'}name" <<< "${'$'}listing" || { echo "Missing test: ${'$'}name" >&2; exit 1; }
        seen+="${'$'}name,"
    done
""".trimIndent()

// Go fails before discovery in directories without Go files.
private val checkPackageFiles = """
    if ! compgen -G './*_test.go' > /dev/null; then
        echo "No Go test files in this package"
        [[ "${'$'}TEST_PREFIX" == TestAcc ]] || exit 1
        exit 0
    fi
""".trimIndent()

fun directGoTest(target: String, output: String = "") = """
    if [[ "${'$'}TEST_PREFIX" != TestAcc ]]; then
        listing=$(go test $target -list "${'$'}pattern")
        ${checkRequestedTests.prependIndent("        ").trimStart()}
    fi
    go test $target -v -run="${'$'}pattern" -timeout="${'$'}{TIMEOUT}h" -test.parallel="${'$'}PARALLELISM" $output
""".trimIndent()

private fun BuildSteps.runPackageTests(maxParallelism: Int, testStepName: String, runnerName: String, runner: String, setup: String = "") {
    val validateTestInputs = testInputChecks(maxParallelism)
    if (UseTeamCityGoTest) {
        step(ScriptBuildStep {
            name = testStepName
            workingDir = "%PACKAGE_PATH%"
            scriptContent = """
                #!/bin/bash
                ${validateTestInputs.prependIndent("                ").trimStart()}
                ${checkPackageFiles.prependIndent("                ").trimStart()}
                ${directGoTest(".", "-json").prependIndent("                ").trimStart()}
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
                ${checkPackageFiles.prependIndent("                ").trimStart()}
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
                    ${checkPackageFiles.prependIndent("                    ").trimStart()}
                    has_tests=$(go list -f '{{if or .TestGoFiles .XTestGoFiles}}yes{{else}}no{{end}}' .)
                    if [[ "${'$'}TEST_PREFIX" == TestAcc && "${'$'}has_tests" == no ]]; then
                        echo "No test files in this package"
                        exit 0
                    fi
                    echo "Missing test-binary for ${'$'}TEST_PREFIX" >&2
                    exit 1
                fi
                listing=$(./test-binary -test.list="${'$'}pattern")
                if [[ "${'$'}TEST_PREFIX" != TestAcc ]]; then
                    ${checkRequestedTests.prependIndent("                    ").trimStart()}
                elif [[ -z "${'$'}listing" ]]; then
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

fun BuildSteps.runAcceptanceTests(parallelism: Int) = runPackageTests(parallelism, "Run Tests", "Run via jen20/teamcity-go-test", "teamcity-go-test")

fun BuildSteps.saveArtifactsToGCS() {
    step(ScriptBuildStep {
        name = "Tasks after running nightly tests: push artifacts(debug logs) to GCS"
        scriptContent = """
            #!/bin/bash
            echo "Post-test step - storage artifacts(debug logs) to GCS"

            if ! compgen -G "%teamcity.build.checkoutDir%/debug*" > /dev/null; then
                echo "No debug artifacts found; skipping GCS upload"
                exit 0
            fi

            # Authenticate gcloud CLI
            echo "${'$'}{GOOGLE_CREDENTIALS_GCS}" > google-account.json
            chmod 600 google-account.json
            gcloud auth activate-service-account --key-file=google-account.json

            # Get current date for nightly tests
            CURRENT_DATE=$(date +"%%Y-%%m-%%d") 
            # "%%" is used to escape "%" see details at https://www.jetbrains.com/help/teamcity/9.0/defining-and-using-build-parameters-in-build-configuration.html#using-build-parameters-in-build-configuration-settings

            # Detect Trigger Method 
            TRIGGERED_BY_USERNAME=%teamcity.build.triggeredBy.username%
            BRANCH_NAME=%teamcity.build.branch%
            if [[ "${'$'}TRIGGERED_BY_USERNAME" = "n/a" ]] ; then
                echo "Build was triggered as part of automated testing. We know this because the \`triggeredBy.username\` value was \`n/a\`, value: ${'$'}{TRIGGERED_BY_USERNAME}"
                FOLDER="nightly/%teamcity.project.id%/${'$'}{CURRENT_DATE}"
            else
                echo "Build was triggered manually. We know this because \`triggeredBy.username\` has a non- \`n/a\` value: ${'$'}{TRIGGERED_BY_USERNAME}"
                FOLDER="manual/%teamcity.project.id%/${'$'}{BRANCH_NAME}"
            fi

            echo "Uploading artifacts to GCS folder: ${'$'}{FOLDER}"
            # Copy logs to GCS
            gsutil -m cp %teamcity.build.checkoutDir%/debug* gs://teamcity-logs/${'$'}{FOLDER}/%env.BUILD_NUMBER%/

            # Cleanup
            rm google-account.json
            gcloud auth application-default revoke
            gcloud auth revoke --all

            BUILD_NUMBER="%system.build.number%"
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
            ARTIFACT_COUNT=$(ls %teamcity.build.checkoutDir%/debug* | wc -l | grep -o -E '[0-9]+')

            if test ${'$'}ARTIFACT_COUNT -lt "1000"; then
                echo "Found <1000 debug artifacts; we won't archive them before upload to S3"
                exit 0
            fi

            echo "Found >=1000 debug artifacts; archiving before upload to S3"

            # Make tarball of all debug logs
            # Name should look similar to: debug-google-d2503f7-253644-TerraformProviders_GoogleCloud_GOOGLE_NIGHTLYTESTS_GOOGLE_PACKAGE_ACCESSAPPROVAL.tar.gz
            cd %teamcity.build.checkoutDir%
            ARCHIVE_NAME=debug-%PROVIDER_NAME%-%env.BUILD_NUMBER%-%system.teamcity.buildType.id%-archive.tar.gz
            tar -cf ${'$'}ARCHIVE_NAME ./debug*

            # Fail loudly if archive not made as expected
            if [ ! -f ${'$'}ARCHIVE_NAME ]; then
                echo "Archive file ${'$'}ARCHIVE_NAME not found!"

                # Allow sanity checking
                echo "Listing contents of %teamcity.build.checkoutDir%"
                ls

                exit 1
            fi

            # Remove all debug logs. These are all .txt files due to the effects of TF_LOG_PATH_MASK.
            rm ./debug*.txt

            # Allow sanity checking
            echo "Listing files matching the artifact rule value %teamcity.build.checkoutDir%/debug*"
            ls debug*

            echo "Finished"
        """.trimIndent()
        // ${'$'} is required to allow creating a script in TeamCity that contains
        // parts like ${GIT_HASH_SHORT} without having Kotlin syntax issues. For more info see:
        // https://youtrack.jetbrains.com/issue/KT-2425/Provide-a-way-for-escaping-the-dollar-sign-symbol-in-multiline-strings-and-string-templates
    })
}

fun BuildSteps.runDiffTests(parallelism: Int) = runPackageTests(
    parallelism, "Run Diff Tests", "Run via scripts/teamcitytestscripts/teamcity-diff-test",
    "\"${'$'}root/teamcity-diff-test\"", compileDiffRunner
)
