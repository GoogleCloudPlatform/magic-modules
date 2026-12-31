/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package projects

import GlobalSweepersProjectName
import AllProvidersNightlyTestsName
import DefaultBranchName
import NightlyTestsProjectId
import ProviderNameBeta
import ProviderNameGa
import ServiceSweeperName
import SharedResourceNameBeta
import SharedResourceNameGa
import SharedResourceNameVcr
import builds.*
import generated.SweepersListBeta
import generated.SweepersListGa
import jetbrains.buildServer.configs.kotlin.AbsoluteId
import jetbrains.buildServer.configs.kotlin.BuildType
import jetbrains.buildServer.configs.kotlin.BuildTypeSettings
import jetbrains.buildServer.configs.kotlin.DslContext
import jetbrains.buildServer.configs.kotlin.FailureAction
import jetbrains.buildServer.configs.kotlin.Project
import jetbrains.buildServer.configs.kotlin.ReuseBuilds
import jetbrains.buildServer.configs.kotlin.triggers.finishBuildTrigger
import replaceCharsId
import vcs_roots.HashiCorpVCSRootBetaNightly
import vcs_roots.HashiCorpVCSRootGaNightly

// globalSweepersSubProject returns a subproject that contains sweepers for global resources (projects, folders)
// Sweeping projects is an edge case because it doesn't respect boundaries between different testing projects GA/Beta/PR
fun globalSweepersSubProject(allConfig: AllContextParameters): Project {

    val sweeperId = replaceCharsId("GLOBAL_SWEEPER")

    // Shared primary org (GOOGLE_ORG) sweepers use the GA identity (arbitrary choice as sweeper isn't confined by GA/Beta etc.).
    // Per-environment target org (GOOGLE_ORG_2) sweepers use each environment's own identity and target org.
    val gaConfig = getGaAcceptanceTestConfig(allConfig)
    val betaConfig = getBetaAcceptanceTestConfig(allConfig)
    val vcrConfig = getVcrAcceptanceTestConfig(allConfig)

    // List of ALL shared resources; avoid clashing with any other running build on shared GOOGLE_ORG
    val sharedResources: List<String> = listOf(SharedResourceNameGa, SharedResourceNameBeta, SharedResourceNameVcr)

    // Match the service sweeper IDs created by the provider subprojects and nightlyTests().
    val gaProjectId = replaceCharsId("GOOGLE")
    val betaProjectId = replaceCharsId("GOOGLE_BETA")
    val gaServiceSweeperId = "${DslContext.projectId}_${replaceCharsId("${gaProjectId}_${NightlyTestsProjectId}_${ServiceSweeperName}")}"
    val betaServiceSweeperId = "${DslContext.projectId}_${replaceCharsId("${betaProjectId}_${NightlyTestsProjectId}_${ServiceSweeperName}")}"
    val allProvidersNightlyTestsId = "${DslContext.projectId}_${replaceCharsId(AllProvidersNightlyTestsName)}"

    // The root nightly composite ensures both provider test suites have finished before sweepers run.
    val nightlySweeperGate = BuildType {
        id(replaceCharsId("${sweeperId}_NIGHTLY_SWEEPER_GATE"))
        name = "Nightly Sweeper Gate"
        type = BuildTypeSettings.Type.COMPOSITE
        triggers {
            finishBuildTrigger {
                buildType = allProvidersNightlyTestsId
                branchFilter = "+:$DefaultBranchName"
                successfulOnly = false
            }
        }
        dependencies {
            snapshot(AbsoluteId(gaServiceSweeperId)) {
                reuseBuilds = ReuseBuilds.NO
                onDependencyFailure = FailureAction.IGNORE
                onDependencyCancel = FailureAction.IGNORE
            }
            snapshot(AbsoluteId(betaServiceSweeperId)) {
                reuseBuilds = ReuseBuilds.NO
                onDependencyFailure = FailureAction.IGNORE
                onDependencyCancel = FailureAction.IGNORE
            }
        }
    }

    // Create build configs for sweeping shared primary org (GOOGLE_ORG) project and folder resources.
    // Default to the nightly branch even for manual runs and branchless gate triggers.
    val projectSweeperConfig = BuildConfigurationForGlobalSweeper("N/A", "Project Sweeper", "GoogleProject", SweepersListGa, sweeperId, HashiCorpVCSRootGaNightly, sharedResources, gaConfig)
    val folderSweeperConfig = BuildConfigurationForGlobalSweeper("N/A", "Folder Sweeper", "GoogleFolder", SweepersListGa, sweeperId, HashiCorpVCSRootGaNightly, sharedResources, gaConfig)

    // Create per-environment build configs for sweeping each environment's dedicated target org (GOOGLE_ORG_2).
    val gaTargetOrgProjectSweeperConfig = BuildConfigurationForGlobalSweeper(ProviderNameGa, "GA Target Org Project Sweeper", "GoogleTargetOrgProject", SweepersListGa, sweeperId, HashiCorpVCSRootGaNightly, listOf(SharedResourceNameGa), gaConfig)
    val gaTargetOrgFolderSweeperConfig = BuildConfigurationForGlobalSweeper(ProviderNameGa, "GA Target Org Folder Sweeper", "GoogleTargetOrgFolder", SweepersListGa, sweeperId, HashiCorpVCSRootGaNightly, listOf(SharedResourceNameGa), gaConfig)
    val betaTargetOrgProjectSweeperConfig = BuildConfigurationForGlobalSweeper(ProviderNameBeta, "Beta Target Org Project Sweeper", "GoogleTargetOrgProject", SweepersListBeta, sweeperId, HashiCorpVCSRootBetaNightly, listOf(SharedResourceNameBeta), betaConfig)
    val betaTargetOrgFolderSweeperConfig = BuildConfigurationForGlobalSweeper(ProviderNameBeta, "Beta Target Org Folder Sweeper", "GoogleTargetOrgFolder", SweepersListBeta, sweeperId, HashiCorpVCSRootBetaNightly, listOf(SharedResourceNameBeta), betaConfig)
    val vcrTargetOrgProjectSweeperConfig = BuildConfigurationForGlobalSweeper(ProviderNameBeta, "VCR Target Org Project Sweeper", "GoogleTargetOrgProject", SweepersListBeta, sweeperId, HashiCorpVCSRootBetaNightly, listOf(SharedResourceNameVcr), vcrConfig)
    val vcrTargetOrgFolderSweeperConfig = BuildConfigurationForGlobalSweeper(ProviderNameBeta, "VCR Target Org Folder Sweeper", "GoogleTargetOrgFolder", SweepersListBeta, sweeperId, HashiCorpVCSRootBetaNightly, listOf(SharedResourceNameVcr), vcrConfig)

    val sweepers = listOf(
        projectSweeperConfig,
        folderSweeperConfig,
        gaTargetOrgProjectSweeperConfig,
        gaTargetOrgFolderSweeperConfig,
        betaTargetOrgProjectSweeperConfig,
        betaTargetOrgFolderSweeperConfig,
        vcrTargetOrgProjectSweeperConfig,
        vcrTargetOrgFolderSweeperConfig
    )
    sweepers.forEach { sweeper ->
        sweeper.triggers {
            finishBuildTrigger {
                buildType = nightlySweeperGate.id!!.value
                successfulOnly = false
            }
        }
    }

    return Project{
        id(sweeperId)
        name = GlobalSweepersProjectName
        description = "Subproject containing build configurations for sweeping global resources like projects and folders"

        // Register build configs in the project
        buildType(nightlySweeperGate)
        sweepers.forEach { buildType(it) }

        params {
            readOnlySettings()
        }
    }
}