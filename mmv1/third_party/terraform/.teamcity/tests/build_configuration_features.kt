/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package tests

import builds.UseTeamCityGoTest
import jetbrains.buildServer.configs.kotlin.BuildTypeSettings
import jetbrains.buildServer.configs.kotlin.BuildStep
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
    fun onlyPackageBuildsUseGcsForDebugLogs() {
        fun checkProject(project: jetbrains.buildServer.configs.kotlin.Project) {
            for (build in project.buildTypes) {
                if (build.type == BuildTypeSettings.Type.COMPOSITE) continue
                val uploads = build.steps.items.filter { it.name == "Tasks after running nightly tests: push artifacts(debug logs) to GCS" }
                val artifacts = build.artifactRules.orEmpty().contains("debug*")
                if (build.params.findRawParam("env.VCR_MODE") != null || build.params.findRawParam("SWEEPER_REGIONS") != null) {
                    assertTrue(build.name, artifacts && uploads.isEmpty())
                } else {
                    assertTrue(build.name, !artifacts && uploads.single().executionMode == BuildStep.ExecutionMode.RUN_ON_FAILURE)
                }
            }
            project.subProjects.forEach { checkProject(it) }
        }
        checkProject(googleCloudRootProject(testContextParameters()))
    }
}
