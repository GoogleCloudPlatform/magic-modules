/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package builds

import jetbrains.buildServer.configs.kotlin.BuildSteps
import jetbrains.buildServer.configs.kotlin.buildSteps.ScriptBuildStep

internal fun bash(vararg blocks: String) =
    "#!/bin/bash\nset -euo pipefail\n" + blocks.joinToString("\n") { it.trimIndent() }

internal val testInputs = """
    [[ "${'$'}TC_TIMEOUT" =~ ^[1-9][0-9]*$ ]]
    [[ "${'$'}TC_PARALLELISM" =~ ^[1-9][0-9]*$ ]]
    [[ -n "${'$'}TC_TEST_PREFIX" && "${'$'}TC_TEST_PREFIX" != *[[:cntrl:]]* ]]
"""

private val packageInputs = """
    [[ "${'$'}TC_PACKAGE" =~ ^\./google(-beta)?(/[a-zA-Z0-9_-]+)*$ ]]
"""

fun BuildSteps.configureGoEnv() {
    step(ScriptBuildStep {
        name = "Configure Go version using .go-version file"
        scriptContent = bash("""
            GO_VERSION=$(goenv local)
            [[ "${'$'}GO_VERSION" =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?$ ]]
            goenv install -s "${'$'}GO_VERSION"
            goenv rehash

            # goenv install -s can skip a truncated installation. Check the local
            # compiler, linker and standard library before accepting a cached version.
            verify_go_install() (
                export GOENV_VERSION="${'$'}GO_VERSION" GOTOOLCHAIN=local
                go version >/dev/null &&
                go tool compile -V >/dev/null &&
                go tool link -V >/dev/null &&
                go list -deps net/http testing unsafe >/dev/null
            )
            if ! verify_go_install; then
                goenv uninstall -f "${'$'}GO_VERSION"
                goenv install -f "${'$'}GO_VERSION"
                goenv rehash
                verify_go_install
            fi
        """)
    })
}

fun BuildSteps.setGitCommitBuildId() {
    step(ScriptBuildStep {
        name = "Set build id as shortened git commit hash"
        scriptContent = bash("""
            [[ "${'$'}TC_REVISION" =~ ^[[:xdigit:]]{40}$ ]]
            echo "##teamcity[buildNumber '${'$'}{TC_REVISION:0:7}']"
        """)
    })
}

fun BuildSteps.tagBuildToIndicateTriggerMethod() {
    step(ScriptBuildStep {
        name = "Set build tag to indicate if build is run automatically or manually triggered"
        scriptContent = bash("""
            [[ -n "${'$'}TC_TRIGGER" && "${'$'}TC_TRIGGER" != *[[:cntrl:]]* ]]
            if [[ "${'$'}TC_TRIGGER" == "n/a" ]]; then
                echo "##teamcity[addBuildTag 'cron-trigger']"
            else
                echo "##teamcity[addBuildTag 'manual-trigger']"
            fi
        """)
    })
}

fun BuildSteps.downloadTerraformBinary() {
    step(ScriptBuildStep {
        name = "Download Terraform"
        // Linux amd64 entries from releases.hashicorp.com/terraform/<version>/terraform_<version>_SHA256SUMS
        scriptContent = bash("""
            case "${'$'}TERRAFORM_CORE_VERSION" in
                1.14.3) digest=178b2a602251bb68b94732aceca2cc1023d87597cb83dba92cab31b6689edb4d ;;
                1.12.0-beta2) digest=2310fa8fd8523f392f70777cf0dc617f3bb929d47fab8e24632741d1c3bf8f08 ;;
                *) echo "Unpinned Terraform version" >&2; exit 1 ;;
            esac
            [[ ! -L tools ]]
            mkdir -p tools
            mkdir -m 700 tools/.download
            trap 'rm -rf tools/.download' EXIT
            wget -O tools/.download/tf.zip "https://releases.hashicorp.com/terraform/${'$'}TERRAFORM_CORE_VERSION/terraform_${'$'}{TERRAFORM_CORE_VERSION}_linux_amd64.zip"
            echo "${'$'}digest  tools/.download/tf.zip" | sha256sum -c -
            unzip tools/.download/tf.zip terraform -d tools/.download
            mv -fT tools/.download/terraform tools/terraform
        """)
    })
}

fun BuildSteps.runSweepers(sweeperStepName: String) {
    step(ScriptBuildStep {
        name = sweeperStepName
        scriptContent = bash(testInputs, packageInputs, """
            [[ "${'$'}TC_REGIONS" =~ ^[a-z0-9-]+(,[a-z0-9-]+)*$ ]]
            [[ "${'$'}TC_SWEEP_RUN" != *[[:cntrl:]]* ]]
            go test -v "${'$'}TC_PACKAGE" -run="${'$'}TC_TEST_PREFIX" -sweep="${'$'}TC_REGIONS" \
                -sweep-allow-failures -sweep-run="${'$'}TC_SWEEP_RUN" -timeout 30m -json
        """)
    })
}

fun BuildSteps.runAcceptanceTests() = runPackageTests(diff = false)
fun BuildSteps.runDiffTests() = runPackageTests(diff = true)

private fun BuildSteps.runPackageTests(diff: Boolean) {
    if (UseTeamCityGoTest) {
        step(ScriptBuildStep {
            name = if (diff) "Run Diff Tests" else "Run Tests"
            scriptContent = bash(testInputs, packageInputs, """
                go test -v "${'$'}TC_PACKAGE" -timeout="${'$'}{TC_TIMEOUT}h" \
                    -test.parallel="${'$'}TC_PARALLELISM" -run="${'$'}TC_TEST_PREFIX" -json
            """)
        })
        return
    }
    step(ScriptBuildStep {
        name = "Compile Test Binary"
        scriptContent = bash(packageInputs, """
            cd -- "${'$'}TC_PACKAGE"
            rm -f ./test-binary
            if compgen -G './*_test.go' >/dev/null; then
                go test -c -o test-binary
            fi
        """)
    })
    step(ScriptBuildStep {
        name = if (diff) "Run via scripts/teamcitytestscripts/teamcity-diff-test" else "Run via jen20/teamcity-go-test"
        val runner = if (diff) """
            (cd scripts/teamcitytestscripts && go build -o ../../teamcity-diff-test .)
            runner="${'$'}PWD/teamcity-diff-test"
        """ else "runner=teamcity-go-test"
        scriptContent = bash(testInputs, packageInputs, runner, """
            cd -- "${'$'}TC_PACKAGE"
            [[ -f ./test-binary ]] || exit 0
            tests=$(./test-binary -test.list="${'$'}TC_TEST_PREFIX")
            [[ -n "${'$'}tests" ]] || exit 0
            "${'$'}runner" -test ./test-binary -parallelism "${'$'}TC_PARALLELISM" -timeout "${'$'}{TC_TIMEOUT}h" <<< "${'$'}tests"
        """)
    })
}

fun BuildSteps.archiveArtifactsIfOverLimit() {
    step(ScriptBuildStep {
        name = "Tasks after running nightly tests: archive artifacts(debug logs) if there are >=1000 before S3 upload"
        scriptContent = bash("""
            shopt -s nullglob
            logs=(./debug*.txt)
            (( ${'$'}{#logs[@]} >= 1000 )) || exit 0
            [[ "${'$'}TC_PROVIDER" =~ ^google(-beta(-diff-test)?)?$ ]]
            [[ "${'$'}BUILD_NUMBER" =~ ^[A-Za-z0-9._-]+$ ]]
            [[ "${'$'}TC_BUILD_TYPE" =~ ^[A-Za-z0-9_-]+$ ]]
            archive="debug-${'$'}TC_PROVIDER-${'$'}BUILD_NUMBER-${'$'}TC_BUILD_TYPE-archive.tar.gz"
            tar -czf "${'$'}archive" "${'$'}{logs[@]}"
            rm -- "${'$'}{logs[@]}"
        """)
    })
}
