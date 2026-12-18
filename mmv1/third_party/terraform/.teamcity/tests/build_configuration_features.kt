/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package tests

import AllNightlyTestsName
import ServiceSweeperName
import builds.UseTeamCityGoTest
import jetbrains.buildServer.configs.kotlin.BuildTypeSettings
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import builds.runVcrTestRecordingSetup
import builds.runVcrTestRecordingSaveCassettes
import jetbrains.buildServer.configs.kotlin.BuildType
import projects.googleCloudRootProject

class BuildConfigurationFeatureTests {
    @Test
    fun buildShouldFailOnError() {
        val root = googleCloudRootProject(testContextParameters())

        val gaProject = getSubProject(root, gaProjectName)
        val betaProject = getSubProject(root, betaProjectName)
        val globalSweepersProject = getSubProject(root, globalSweepersProjectName)

        (gaProject.subProjects + betaProject.subProjects + globalSweepersProject.subProjects).forEach{p ->
            p.buildTypes.forEach{bt ->
                if (bt.type == BuildTypeSettings.Type.COMPOSITE) {
                    return@forEach
                }
                assertTrue("Build '${bt.id}' should fail on errors!", bt.failureConditions.errorMessage)
            }
        }
    }

    @Test
    fun vcrTransfersOnlyAllowMissingBranchFixtures() {
        val steps = BuildType {
            steps {
                runVcrTestRecordingSetup("bucket")
                runVcrTestRecordingSaveCassettes("bucket")
            }
        }.steps.items.filterIsInstance<jetbrains.buildServer.configs.kotlin.buildSteps.ScriptBuildStep>()
        val mocks = """
            gcloud() { touch authenticated; test -f "${'$'}CLOUDSDK_CONFIG/account.json"; }
            gsutil() {
                case "${'$'}scenario:${'$'}1:${'$'}{3:-}" in
                    missing:ls:*) echo "CommandException: One or more URLs matched no objects." >&2; return 1 ;;
                    denied:ls:*) echo "Access denied" >&2; return 1 ;;
                    base:-m:gs://bucket/beta/fixtures/*|branch:-m:gs://bucket/beta/topic/fixtures/*|upload:-m:*) return 1 ;;
                esac
                return 0
            }
        """.trimIndent()
        fun run(scenario: String, recording: Boolean = false): Int {
            val dir = kotlin.io.path.createTempDirectory("vcr-test").toFile().canonicalFile
            try {
                val path = dir.resolve("fixtures")
                if (recording) {
                    path.mkdir()
                    if (scenario != "empty") path.resolve("TestAccExample.seed").createNewFile()
                    if (scenario != "empty" && scenario != "seed") path.resolve("TestAccExample.yaml").createNewFile()
                    if (scenario == "unexpected") path.resolve("notes.txt").createNewFile()
                    if (scenario == "link") java.nio.file.Files.createSymbolicLink(
                        path.resolve("TestAccLink.yaml").toPath(), path.resolve("TestAccExample.yaml").toPath())
                }
                val step = if (recording) steps.last() else steps.first()
                val process = ProcessBuilder("bash", "-c", "$mocks\n${step.scriptContent}").directory(dir)
                process.environment().putAll(mapOf("scenario" to scenario, "VCR_PATH" to path.absolutePath,
                    "VCR_MODE" to if (recording) "RECORDING" else "REPLAYING", "TC_BRANCH" to "topic",
                    "VCR_BUCKET_NAME" to "bucket", "GOOGLE_CREDENTIALS" to "{}", "TMPDIR" to dir.path))
                when (scenario) {
                    "bucket" -> process.environment()["VCR_BUCKET_NAME"] = "other"
                    "mode" -> process.environment()["VCR_MODE"] = "other"
                    "path" -> process.environment()["VCR_PATH"] = dir.path
                    "branch-name" -> process.environment()["TC_BRANCH"] = ""
                }
                val result = process.start().waitFor()
                assertTrue(!dir.resolve("google-account.json").exists())
                assertTrue(dir.listFiles()!!.none { it.isDirectory && it != path })
                if (scenario in listOf("bucket", "mode", "path", "branch-name", "empty", "seed", "unexpected", "link")) {
                    assertTrue(!dir.resolve("authenticated").exists())
                }
                return result
            } finally {
                dir.deleteRecursively()
            }
        }
        org.junit.Assert.assertEquals(0, run("success"))
        org.junit.Assert.assertEquals(0, run("missing"))
        org.junit.Assert.assertEquals(0, run("success", recording = true))
        for (scenario in listOf("denied", "base", "branch")) assertTrue(scenario, run(scenario) != 0)
        for (scenario in listOf("upload", "empty", "seed", "unexpected", "link")) assertTrue(scenario, run(scenario, true) != 0)
        for (scenario in listOf("bucket", "mode", "path", "branch-name")) {
            assertTrue(scenario, run(scenario) != 0)
            assertTrue(scenario, run(scenario, true) != 0)
        }
    }

    @Test
    fun buildShouldHaveGoTestFeature() {
        val root = googleCloudRootProject(testContextParameters())

        val gaProject = getSubProject(root, gaProjectName)
        val betaProject = getSubProject(root, betaProjectName)
        val globalSweepersProject = getSubProject(root, globalSweepersProjectName)

        (gaProject.subProjects + betaProject.subProjects + globalSweepersProject.subProjects).forEach{p ->
            var exists: ArrayList<Boolean> = arrayListOf()
            p.buildTypes.forEach{bt ->
                bt.features.items.forEach { f ->
                    exists.add(f.type == "golang")
                }
            }
            if (exists.contains(false) && UseTeamCityGoTest){
                fail("Project ${p.name} contains build configurations that don't use the Go Test feature")
            }
        }
    }

    @Test
    fun nonVCRBuildShouldHaveSaveArtifactsToGCS() {
        val root = googleCloudRootProject(testContextParameters())

        // Find GA nightly test project
        var gaNightlyTestProject = getNestedProjectFromRoot(root, gaProjectName, nightlyTestsProjectName)

        // Find GA MM Upstream project
        var gaMMUpstreamProject = getNestedProjectFromRoot(root, gaProjectName, mmUpstreamProjectName)

        // Find Beta nightly test project
        var betaNightlyTestProject = getNestedProjectFromRoot(root, betaProjectName, nightlyTestsProjectName)

        // Find Beta MM Upstream project
        var betaMMUpstreamProject = getNestedProjectFromRoot(root, betaProjectName, mmUpstreamProjectName)

        (gaNightlyTestProject.buildTypes + gaMMUpstreamProject.buildTypes + betaNightlyTestProject.buildTypes + betaMMUpstreamProject.buildTypes).forEach{bt ->
            var found: Boolean = false
            for (item in bt.steps.items) {
                if (item.name == "Tasks after running nightly tests: push artifacts(debug logs) to GCS") {
                    found = true
                    break
                }
            }
            // service sweeper and composite builds do not contain push artifacts to GCS step
            if (!bt.name.startsWith(ServiceSweeperName) && bt.name != AllNightlyTestsName) {
                assertTrue("Build configuration `${bt.name}` contains a build step that pushes artifacts to GCS", found)
            }
        }
    }
}
