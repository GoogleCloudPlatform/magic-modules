/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package tests

import jetbrains.buildServer.configs.kotlin.buildSteps.ScriptBuildStep
import jetbrains.buildServer.configs.kotlin.triggers.ScheduleTrigger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import projects.googleCloudRootProject

class WeeklyDiffTestProjectsTests {
    @Test
    fun validateTestInputsRegardlessOfReleaseMode() {
        for (mode in listOf(null, "", "true")) {
            for (parallelism in listOf("1", "0")) {
                val process = ProcessBuilder("bash", "-c", builds.validateTestInputs)
                val env = process.environment()
                env.putAll(mapOf("TEST_PREFIX" to "TestAccFoo", "PARALLELISM" to parallelism, "TIMEOUT" to "12"))
                if (mode == null) env.remove("RELEASE_DIFF") else env["RELEASE_DIFF"] = mode
                assertEquals("mode=$mode, parallelism=$parallelism", parallelism == "1", process.start().waitFor() == 0)
            }
        }
    }

    @Test
    fun diffPackagesPassSelectionsToTheRunnerWithoutShellSubstitution() {
        val root = googleCloudRootProject(testContextParameters())
        val project = getNestedProjectFromRoot(root, betaProjectName, weeklyDiffTestsProjectName)
        val packages = project.buildTypes.filter { it.params.findRawParam("env.RELEASE_DIFF")?.value == "true" }
        assertTrue(packages.isNotEmpty())
        for (build in packages) {
            val script = build.steps.items.filterIsInstance<ScriptBuildStep>()
                .single { it.scriptContent?.contains("go build -o teamcity-diff-test") == true }
            val content = script.scriptContent!!
            assertTrue(content.contains("-test ./test-binary -parallelism"))
            assertTrue(content.contains("<<< \"${'$'}listing\""))
            for (name in listOf("TEST_PREFIX", "TIMEOUT", "PARALLELISM")) {
                assertEquals(build.name, "%$name%", build.params.findRawParam("env.$name")?.value)
                assertTrue(build.name, script.scriptContent?.contains("%$name%") == false)
            }
        }
    }

    @Test
    fun allBuildsShouldHaveTrigger() {
        val root = googleCloudRootProject(testContextParameters())

        // Find GA nightly test project
        // var gaNightlyTestProject = getNestedProjectFromRoot(root, gaProjectName, weeklyDiffTestsProjectName)

        // Find Beta nightly test project
        var betaWeeklyDiffTestProject = getNestedProjectFromRoot(root, betaProjectName, weeklyDiffTestsProjectName)

        // Make assertions about builds in both weekly diff test projects
        (betaWeeklyDiffTestProject.buildTypes).forEach{bt ->
            assertTrue("Build configuration `${bt.name}` should contain at least one trigger", bt.triggers.items.isNotEmpty())
             // Look for at least one CRON trigger
            var found: Boolean = false
            lateinit var schedulingTrigger: ScheduleTrigger
            for (item in bt.triggers.items){
                if (item.type == "schedulingTrigger") {
                    schedulingTrigger = item as ScheduleTrigger
                    found = true
                    break
                }
            }

            assertTrue("Build configuration `${bt.name}` should contain a CRON/'schedulingTrigger' trigger", found)

            // Check that weekly diff test is being ran on the nightly-test branch
            var isNightlyTestBranch: Boolean = false
            if (schedulingTrigger.branchFilter == "+:refs/heads/nightly-test"){
                isNightlyTestBranch = true
            }
            assertTrue("Build configuration `${bt.name}` is using the nightly-test branch filter;", isNightlyTestBranch)
        }
    }
}
