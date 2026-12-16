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
                .single { it.name == "Run via scripts/teamcitytestscripts/teamcity-diff-test" }
            val content = script.scriptContent!!
            for (name in listOf("TEST_PREFIX", "TIMEOUT", "PARALLELISM")) {
                assertEquals(build.name, "%$name%", build.params.findRawParam("env.$name")?.value)
                assertTrue(build.name, !content.contains("%$name%"))
            }
        }
    }

    @Test
    fun diffRunnerOnlyReceivesCompleteSelections() {
        val root = googleCloudRootProject(testContextParameters())
        val build = getNestedProjectFromRoot(root, betaProjectName, weeklyDiffTestsProjectName)
            .buildTypes.first { it.params.findRawParam("env.RELEASE_DIFF")?.value == "true" }
        val script = build.steps.items.filterIsInstance<ScriptBuildStep>()
            .single { it.name == "Run via scripts/teamcitytestscripts/teamcity-diff-test" }.scriptContent!!
        val dir = kotlin.io.path.createTempDirectory("diff-runner").toFile()
        try {
            fun stub(name: String, body: String) {
                val file = dir.resolve(name)
                file.writeText("#!/bin/bash\n$body\n")
                assertTrue(file.setExecutable(true))
            }
            stub("test-binary", """printf '%s\n' TestAccFoo TestAccBar TestAccBaz | grep -E "${'$'}{1#-test.list=}" || test $? -eq 1""")
            stub("teamcity-diff-test", """echo "${'$'}@" > args; cat > received""")
            val received = dir.resolve("received")
            fun run(selector: String, error: String? = null) {
                val go = """go() { if [[ $1 == env ]]; then echo "${'$'}PWD/go.mod"; fi; }"""
                val builder = ProcessBuilder("bash", "-c", "$go\n$script").directory(dir)
                builder.environment().putAll(mapOf("TEST_PREFIX" to selector, "PARALLELISM" to "2", "TIMEOUT" to "1"))
                val process = builder.redirectErrorStream(true).start()
                val output = process.inputStream.bufferedReader().readText()
                assertEquals(output, error == null, process.waitFor() == 0)
                if (error != null) {
                    assertTrue(output, output.contains(error))
                    assertTrue(!received.exists())
                }
            }
            run("TestAccFo", "Missing test: TestAccFo")
            run("TestAccFoo,TestAccMissing", "Missing test: TestAccMissing")
            run("TestAccFoo,TestAccFoo", "Duplicate test: TestAccFoo")
            run("TestAccFoo,TestAccBar")
            assertEquals(listOf("TestAccFoo", "TestAccBar"), received.readLines())
            assertEquals("-test ./test-binary -parallelism 2 -timeout 1h", dir.resolve("args").readText().trim())
            run("TestAcc")
            assertEquals(listOf("TestAccFoo", "TestAccBar", "TestAccBaz"), received.readLines())
        } finally {
            dir.deleteRecursively()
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
