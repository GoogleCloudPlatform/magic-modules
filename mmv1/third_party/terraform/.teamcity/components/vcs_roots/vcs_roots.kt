/*
 * Copyright IBM Corp. 2014, 2026
 * SPDX-License-Identifier: MPL-2.0
 */

// This file is maintained in the GoogleCloudPlatform/magic-modules repository and copied into the downstream provider repositories. Any changes to this file in the downstream will be overwritten.

package vcs_roots

import DefaultBranchName
import ProviderNameBeta
import ProviderNameGa
import jetbrains.buildServer.configs.kotlin.vcs.GitVcsRoot

// Keep the full logical branch names used by schedules, finish triggers and reporting.
private const val providerBranches = "+:(refs/heads/*)"

object HashiCorpVCSRootGa: GitVcsRoot({
    name = "https://github.com/hashicorp/terraform-provider-${ProviderNameGa}#refs/heads/main"
    url = "https://github.com/hashicorp/terraform-provider-${ProviderNameGa}"
    branch = "refs/heads/main"
    branchSpec = providerBranches
})

object HashiCorpVCSRootGaNightly: GitVcsRoot({
    name = "https://github.com/hashicorp/terraform-provider-${ProviderNameGa}#${DefaultBranchName}"
    url = "https://github.com/hashicorp/terraform-provider-${ProviderNameGa}"
    branch = DefaultBranchName
    branchSpec = providerBranches
})

object HashiCorpVCSRootBeta: GitVcsRoot({
    name = "https://github.com/hashicorp/terraform-provider-${ProviderNameBeta}#refs/heads/main"
    url = "https://github.com/hashicorp/terraform-provider-${ProviderNameBeta}"
    branch = "refs/heads/main"
    branchSpec = providerBranches
})

object HashiCorpVCSRootBetaNightly: GitVcsRoot({
    name = "https://github.com/hashicorp/terraform-provider-${ProviderNameBeta}#${DefaultBranchName}"
    url = "https://github.com/hashicorp/terraform-provider-${ProviderNameBeta}"
    branch = DefaultBranchName
    branchSpec = providerBranches
})

object ModularMagicianVCSRootGa: GitVcsRoot({
    name = "https://github.com/modular-magician/terraform-provider-${ProviderNameGa}#refs/heads/main"
    url = "https://github.com/modular-magician/terraform-provider-${ProviderNameGa}"
    branch = "refs/heads/main"
    branchSpec = providerBranches
})

object ModularMagicianVCSRootBeta: GitVcsRoot({
    name = "https://github.com/modular-magician/terraform-provider-${ProviderNameBeta}#refs/heads/main"
    url = "https://github.com/modular-magician/terraform-provider-${ProviderNameBeta}"
    branch = "refs/heads/main"
    branchSpec = providerBranches
})
