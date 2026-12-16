/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package tests

import AllNightlyTestsName
import ServiceSweeperName
import builds.UseTeamCityGoTest
import builds.validateTestInputs
import builds.checkSelection
import builds.runVcrTestRecordingSetup
import builds.runVcrTestRecordingSaveCassettes
import jetbrains.buildServer.configs.kotlin.BuildType
import jetbrains.buildServer.configs.kotlin.buildSteps.ScriptBuildStep
import org.junit.Assert.assertEquals
import jetbrains.buildServer.configs.kotlin.BuildTypeSettings
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import projects.googleCloudRootProject

class BuildConfigurationFeatureTests {
    @Test
    fun vcrRequiresConfiguredPackagesAndModes() {
        fun status(pkg: String, mode: String): Int {
            val process = ProcessBuilder("bash", "-c", "VCR_PATH=\"${'$'}PWD/fixtures\"\n${builds.validateVcr}")
            process.environment().putAll(mapOf("VCR_MODE" to mode, "TEST" to pkg, "TESTARGS" to ""))
            return process.start().waitFor()
        }
        assertEquals(0, status("./google-beta/services/...", "REPLAYING"))
        assertEquals(0, status("./google-beta/services/compute", "RECORDING"))
        assertTrue(status("./google-beta/services/unknown_service", "RECORDING") != 0)
        assertTrue(status("./google-beta/services/...", "unknown") != 0)
    }

    @Test
    fun vcrTransfersOnlyAllowMissingBranchFixtures() {
        val steps = BuildType {
            steps {
                runVcrTestRecordingSetup()
                runVcrTestRecordingSaveCassettes()
            }
        }.steps.items.filterIsInstance<ScriptBuildStep>()
        val mocks = """
            gcloud() { return 0; }
            gsutil() {
                case "${'$'}scenario:${'$'}1:${'$'}3" in
                    missing:ls:*) echo "CommandException: One or more URLs matched no objects." >&2; return 1 ;;
                    denied:ls:*) echo "Access denied" >&2; return 1 ;;
                    base:-m:gs://bucket/beta/fixtures/*|branch:-m:gs://bucket/beta/topic/fixtures/*|upload:-m:*) return 1 ;;
                esac
                return 0
            }
        """.trimIndent()
        fun run(scenario: String, recording: Boolean = false): Int {
            val dir = kotlin.io.path.createTempDirectory("vcr-test").toFile()
            try {
                val path = dir.resolve("fixtures")
                if (recording) {
                    path.mkdir()
                    path.resolve("sample").createNewFile()
                }
                val step = if (recording) steps.last() else steps.first()
                val process = ProcessBuilder("bash", "-c", "$mocks\n${step.scriptContent}").directory(dir)
                process.environment().putAll(mapOf("scenario" to scenario, "VCR_PATH" to path.absolutePath,
                    "VCR_MODE" to if (recording) "RECORDING" else "REPLAYING", "TC_BRANCH" to "topic",
                    "VCR_BUCKET_NAME" to "bucket", "GOOGLE_CREDENTIALS" to "{}"))
                val result = process.start().waitFor()
                assertTrue(!dir.resolve("google-account.json").exists())
                return result
            } finally {
                dir.deleteRecursively()
            }
        }
        assertEquals(0, run("success"))
        assertEquals(0, run("missing"))
        assertEquals(0, run("success", recording = true))
        for (scenario in listOf("denied", "base", "branch")) assertTrue(scenario, run(scenario) != 0)
        assertTrue(run("upload", recording = true) != 0)
    }

    @Test
    fun missingBinaryOnlySkipsConfirmedEmptyPackages() {
        val root = googleCloudRootProject(testContextParameters())
        val build = getNestedProjectFromRoot(root, betaProjectName, weeklyDiffTestsProjectName).buildTypes.first()
        val script = build.steps.items.filterIsInstance<ScriptBuildStep>()
            .single { it.scriptContent.orEmpty().contains("./test-binary -test.list") }.scriptContent!!
        val dir = kotlin.io.path.createTempDirectory("package-test").toFile()
        try {
            val compile = build.steps.items.filterIsInstance<ScriptBuildStep>()
                .single { it.name == "Compile Test Binary" }.scriptContent!!
            fun run(goList: String, selector: String = "TestAcc", step: String = script): Int {
                val process = ProcessBuilder("bash", "-c", "go() { $goList; }\n$step").directory(dir)
                process.environment().putAll(mapOf("TEST_PREFIX" to selector, "PARALLELISM" to "1", "TIMEOUT" to "1"))
                return process.start().waitFor()
            }
            for (step in listOf(compile, script)) {
                assertEquals(0, run("return 1", step = step))
                assertTrue(run("return 0", "TestAccFoo", step) != 0)
            }
            dir.resolve("example_test.go").createNewFile()
            assertTrue(run("return 1", step = compile) != 0)
            assertEquals(0, run("echo no"))
            assertTrue(run("echo yes") != 0)
            assertTrue(run("return 1") != 0)
            assertTrue(run("echo no", "TestAccFoo") != 0)
        } finally {
            dir.deleteRecursively()
        }
    }

    @Test
    fun validateSelectionsBeforeDispatch() {
        fun status(selector: String, parallel: String = "20", hours: String = "12"): Int {
            val process = ProcessBuilder("bash", "-c", "$validateTestInputs\n$checkSelection")
            process.environment().putAll(mapOf("TEST_PREFIX" to selector, "PARALLELISM" to parallel,
                "TIMEOUT" to hours, "RELEASE_DIFF" to "", "listing" to "TestAccFoo\nTestAccBar"))
            return process.start().waitFor()
        }
        assertEquals(0, status("TestAcc"))
        assertEquals(0, status("TestAccFoo,TestAccBar"))
        for (input in listOf("", "TestAccFo", "TestAccFoo,TestAccMissing", "TestAccFoo,TestAccFoo", "TestAccFoo|TestAccBar")) {
            assertTrue(input, status(input) != 0)
        }
        assertTrue(status("TestAcc", "0") != 0)
        assertTrue(status("TestAcc", hours = "1h") != 0)
    }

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
