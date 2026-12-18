/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package tests

import builds.AccTestConfiguration
import builds.getBetaAcceptanceTestConfig
import builds.getGaAcceptanceTestConfig
import builds.getVcrAcceptanceTestConfig
import jetbrains.buildServer.configs.kotlin.BuildTypeSettings
import jetbrains.buildServer.configs.kotlin.Project
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import projects.googleCloudRootProject
import kotlin.reflect.full.memberProperties

class ContextParameterHandlingTests {
    @Test
    fun googleParametersBelongToExecutingBuildsOnly() {
        fun checkProject(project: Project) {
            assertTrue(project.name, project.params.params.none { it.name.startsWith("env.GOOGLE_") })
            for (build in project.buildTypes) {
                val composite = build.type == BuildTypeSettings.Type.COMPOSITE
                for (key in listOf("env.GOOGLE_PROJECT", "env.GOOGLE_CREDENTIALS")) {
                    assertEquals("${build.name}: $key", !composite, build.params.findRawParam(key) != null)
                }
            }
            project.subProjects.forEach { checkProject(it) }
        }
        checkProject(googleCloudRootProject(testContextParameters()))
    }

    @Test
    fun getGaAcceptanceTestConfig_returnsGaValuesOnly() {
        val config: AccTestConfiguration = getGaAcceptanceTestConfig(testContextParameters())
        for (prop in AccTestConfiguration::class.memberProperties) {
            val value = prop.get(config).toString()
            if (value.contains("Beta")||value.contains("Vcr")) {
                fail("Found config value $value which isn't a GA value")
            }
        }
    }

    @Test
    fun getBetaAcceptanceTestConfig_returnsBetaValuesOnly() {
        val config: AccTestConfiguration = getBetaAcceptanceTestConfig(testContextParameters())
        for (prop in AccTestConfiguration::class.memberProperties) {
            val value = prop.get(config).toString()
            if (value.contains("Ga")||value.contains("Vcr")) {
                fail("Found config value $value which isn't a Beta value")
            }
        }
    }

    @Test
    fun getVcrAcceptanceTestConfig_returnsVcrValuesOnly() {
        val config: AccTestConfiguration = getVcrAcceptanceTestConfig(testContextParameters())
        for (prop in AccTestConfiguration::class.memberProperties) {
            val value = prop.get(config).toString()
            if (value.contains("Ga")||value.contains("Beta")) {
                fail("Found config value $value which isn't a VCR value")
            }
        }
    }

}
