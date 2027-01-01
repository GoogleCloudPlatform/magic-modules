/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package tests

import jetbrains.buildServer.configs.kotlin.buildSteps.ScriptBuildStep
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import projects.googleCloudRootProject

class TerraformCoreTests {
    @Test
    fun verifyCoreBeforeExtracting() {
        val root = googleCloudRootProject(testContextParameters())
        val build = getNestedProjectFromRoot(root, betaProjectName, weeklyDiffTestsProjectName).buildTypes.first()
        val script = build.steps.items.filterIsInstance<ScriptBuildStep>().single { it.name == "Download Terraform" }.scriptContent!!
        val fixture = """
            export TF_ACC_TERRAFORM_PATH="${'$'}PWD/tools/terraform"
            wget() {
                case "${'$'}4" in
                    *_SHA256SUMS) echo "${'$'}digest  terraform_${'$'}{TERRAFORM_CORE_VERSION}_linux_amd64.zip" > "${'$'}3" ;;
                    *_SHA256SUMS.sig) [[ "${'$'}scenario" != missing ]] ;;
                    *) echo -n abc > "${'$'}3" ;;
                esac
            }
            gpg() {
                [[ "${'$'}*" == *--verify* ]] || return 0
                echo '[GNUPG:] GOODSIG signing-key'
                echo "[GNUPG:] VALIDSIG signing-subkey ${'$'}fingerprint"
                [[ "${'$'}scenario" != invalid ]]
            }
            sha256sum() { shasum -a 256 -c -; }
            unzip() { touch extracted; }
            mv() { test -f extracted; }
        """.trimIndent()
        val valid = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
        for (scenario in listOf("release", "prerelease", "missing", "invalid", "unknown-signer", "mismatch", "empty", "ambiguous")) {
            val dir = kotlin.io.path.createTempDirectory("core-test").toFile()
            try {
                val process = ProcessBuilder("bash", "-c", "$fixture\n$script").directory(dir)
                val version = if (scenario == "release") "1.14.3" else "1.12.0-beta2"
                val digest = when (scenario) {
                    "mismatch" -> "0".repeat(64)
                    "empty" -> ""
                    "ambiguous" -> "$valid  terraform_${version}_linux_amd64.zip\n$valid"
                    else -> valid
                }
                val signer = if (scenario == "unknown-signer") "unknown" else "C874011F0AB405110D02105534365D9472D7468F"
                process.environment().putAll(mapOf("TERRAFORM_CORE_VERSION" to version, "scenario" to scenario,
                    "digest" to digest, "fingerprint" to signer))
                val success = scenario == "release" || scenario == "prerelease"
                assertEquals(scenario, success, process.start().waitFor() == 0)
                assertEquals(scenario, success, dir.resolve("extracted").exists())
                assertTrue(scenario, dir.resolve("tools").listFiles()!!.isEmpty())
            } finally {
                dir.deleteRecursively()
            }
        }
    }
}
