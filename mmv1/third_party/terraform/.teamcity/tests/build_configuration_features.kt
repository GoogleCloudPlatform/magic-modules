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

class BuildEnvironmentTests {
    @Test
    fun debugUploadReportsItsOwnOutcome() {
        val root = googleCloudRootProject(testContextParameters())
        val build = getNestedProjectFromRoot(root, gaProjectName, nightlyTestsProjectName)
            .buildTypes.first { it.params.findRawParam("env.GOOGLE_CREDENTIALS_GCS") != null }
        val upload = build.steps.items.filterIsInstance<jetbrains.buildServer.configs.kotlin.buildSteps.ScriptBuildStep>()
            .single { it.scriptContent.orEmpty().contains("gs://teamcity-logs/") }.scriptContent!!.replace("%%", "%")
        val stubs = """
            date() { echo 2026-01-01; }
            gcloud() { touch authenticated; [[ -f "${'$'}CLOUDSDK_CONFIG/account.json" && "${'$'}scenario" != auth ]]; }
            gsutil() { echo "${'$'}4"; [[ "${'$'}scenario" != copy ]]; }
        """.trimIndent()
        fun run(scenario: String): String {
            val dir = kotlin.io.path.createTempDirectory("upload-test").toFile()
            try {
                if (scenario != "empty") dir.resolve("debug-google-abc-1-TestAccFoo.txt").createNewFile()
                val builder = ProcessBuilder("bash", "-c", "$stubs\n$upload").directory(dir).redirectErrorStream(true)
                builder.environment().putAll(mapOf("TC_TRIGGER_USER" to if (scenario == "nightly") "n/a" else "user",
                    "TC_PROJECT" to "GA", "TC_BRANCH" to if (scenario == "invalid") "" else "refs/heads/topic",
                    "BUILD_NUMBER" to "abc", "GOOGLE_CREDENTIALS_GCS" to "{}", "scenario" to scenario, "TMPDIR" to dir.path))
                val process = builder.start()
                val output = process.inputStream.bufferedReader().readText()
                org.junit.Assert.assertEquals(output, scenario != "invalid", process.waitFor() == 0)
                assertTrue(dir.listFiles()!!.none { it.isDirectory })
                if (scenario == "invalid" || scenario == "empty") assertTrue(!dir.resolve("authenticated").exists())
                return output
            } finally {
                dir.deleteRecursively()
            }
        }
        assertTrue("debug-logs-not-produced" in run("empty"))
        assertTrue("Invalid log branch" in run("invalid"))
        assertTrue("gs://teamcity-logs/nightly/GA/2026-01-01/abc/" in run("nightly"))
        val manual = run("manual")
        assertTrue("gs://teamcity-logs/manual/GA/refs/heads/topic/abc/" in manual && "debug-logs-uploaded" in manual)
        for (scenario in listOf("auth", "copy")) {
            val output = run(scenario)
            assertTrue("debug-logs-failed" in output && "WARNING" in output && "debug-logs-uploaded" !in output)
        }
    }

    @Test
    fun onlyUploadBuildsDeclareLogCredentialsAndScriptsUseEnvironmentInputs() {
        fun checkProject(project: jetbrains.buildServer.configs.kotlin.Project) {
            for (build in project.buildTypes) {
                val scripts = build.steps.items.filterIsInstance<jetbrains.buildServer.configs.kotlin.buildSteps.ScriptBuildStep>()
                val uploads = scripts.any { it.scriptContent?.contains("gs://teamcity-logs/") == true }
                org.junit.Assert.assertEquals(build.name, uploads, build.params.findRawParam("env.GOOGLE_CREDENTIALS_GCS") != null)
                for (step in scripts.filter { it.scriptContent.orEmpty().contains("teamcity-logs") || it.scriptContent.orEmpty().contains("TC_") }) {
                    val content = step.scriptContent.orEmpty().replace("%%", "")
                    assertTrue("${build.name}: ${step.name}", !Regex("%(teamcity[.]|system[.]|env[.]BUILD_NUMBER%|PROVIDER_NAME%)").containsMatchIn(content))
                }
            }
            project.subProjects.forEach { checkProject(it) }
        }
        checkProject(googleCloudRootProject(testContextParameters()))
    }
}
