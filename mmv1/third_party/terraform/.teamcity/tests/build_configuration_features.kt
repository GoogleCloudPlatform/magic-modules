/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package tests

import AllNightlyTestsName
import ArtifactRules
import jetbrains.buildServer.configs.kotlin.Project
import jetbrains.buildServer.configs.kotlin.buildSteps.ScriptBuildStep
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
    fun scriptsUseEnvironmentDataWithoutReportingCredentials() {
        val scripts = mutableSetOf<String>()
        fun checkProject(project: Project) {
            project.buildTypes.forEach { build ->
                for (key in listOf("GOOGLE_CREDENTIALS_GCS", "GITHUB_TOKEN", "GH_TOKEN", "TEAMCITY_TOKEN", "TEAMCITY_PASSWORD")) {
                    assertTrue("${build.id}: $key", build.params.findRawParam("env.$key") == null)
                }
                build.steps.items.filterIsInstance<ScriptBuildStep>().forEach { scripts.add(requireNotNull(it.scriptContent)) }
            }
            project.subProjects.forEach { checkProject(it) }
        }
        checkProject(googleCloudRootProject(testContextParameters()))
        assertTrue(scripts.isNotEmpty())
        scripts.forEach { script ->
            assertTrue(script, !Regex("%[A-Za-z0-9_.-]+%").containsMatchIn(script))
            val syntax = ProcessBuilder("bash", "-n", "-c", script).inheritIO().start()
            assertTrue(script, syntax.waitFor() == 0)
        }
    }

    @Test
    fun nonVCRBuildShouldPublishDebugArtifactsWithoutGcsCredentials() {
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
            if (!bt.name.startsWith(ServiceSweeperName) && bt.name != AllNightlyTestsName) {
                assertTrue(bt.name, bt.artifactRules == ArtifactRules)
                assertTrue(bt.name, bt.steps.items.any { it.name.contains("archive artifacts") })
            }
        }
    }
}
