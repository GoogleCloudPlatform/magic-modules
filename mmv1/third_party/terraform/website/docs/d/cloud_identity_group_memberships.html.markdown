---
subcategory: "Cloud Identity"
description: |-
  Get a list of the Cloud Identity Group Memberships within a Group.
---

# google_cloud_identity_group_memberships

Use this data source to get list of the Cloud Identity Group Memberships within a given Group.

https://cloud.google.com/identity/docs/concepts/overview#memberships

To get more information about GroupMembership, see:

* [API documentation](https://cloud.google.com/identity/docs/reference/rest/v1/groups.memberships)
* How-to Guides
    * [Official Documentation](https://cloud.google.com/identity/docs/how-to/memberships-google-groups)


## Example Usage

```tf
data "google_cloud_identity_group_memberships" "members" {
  group = "groups/123eab45c6defghi"
}
```

## Argument Reference

* `group` -  (Required) The parent Group resource under which to lookup the Membership names. Must be of the form groups/{group_id}.

## Attributes Reference

In addition to the arguments listed above, the following attributes are exported:

* `memberships` - The list of memberships under the given group. Structure is [documented below](#nested_memberships).

<a name="nested_memberships"></a>The `memberships` block contains:

* `name` -
  The resource name of the Membership, of the form groups/{group_id}/memberships/{membership_id}.

* `type` - The type of the membership.

* `delivery_setting` - Delivery setting associated with the membership. Possible values include: `ALL_MAIL`, `DIGEST`, `DAILY`, `NONE`, `DISABLED`.

* `roles` - The MembershipRoles that apply to the Membership. Structure is [documented below](#nested_roles).

* `member_key` -
  (Optional)
  EntityKey of the member.  Structure is [documented below](#nested_member_key).

* `preferred_member_key` -
  (Optional)
  EntityKey of the member.  Structure is [documented below](#nested_preferred_member_key).

<a name="nested_roles"></a>The `roles` block supports:

* `name` - The name of the MembershipRole. One of OWNER, MANAGER, MEMBER.

* `restriction_evaluations` - Evaluations of restrictions applied to parent group on this membership. Structure is [documented below](#nested_restriction_evaluations).

<a name="nested_restriction_evaluations"></a>The `restriction_evaluations` block contains:

* `member_restriction_evaluation` - Evaluation of the member restriction applied to this membership. Empty if the user lacks permission to view the restriction evaluation. Structure is [documented below](#nested_member_restriction_evaluation).

<a name="nested_member_restriction_evaluation"></a>The `member_restriction_evaluation` block contains:

* `state` - The current state of the restriction. Possible values include: `EVALUATING`, `COMPLIANT`, `FORWARD_COMPLIANT`, `NON_COMPLIANT`.


<a name="nested_member_key"></a>The `member_key` block supports:

* `id` - The ID of the entity. For Google-managed entities, the id is the email address of an existing
  group or user. For external-identity-mapped entities, the id is a string conforming
  to the Identity Source's requirements.

* `namespace` - The namespace in which the entity exists.
  If not populated, the EntityKey represents a Google-managed entity
  such as a Google user or a Google Group.
  If populated, the EntityKey represents an external-identity-mapped group.

<a name="nested_preferred_member_key"></a>The `preferred_member_key` block supports:

* `id` - The ID of the entity. For Google-managed entities, the id is the email address of an existing
  group or user. For external-identity-mapped entities, the id is a string conforming
  to the Identity Source's requirements.

* `namespace` - The namespace in which the entity exists.
  If not populated, the EntityKey represents a Google-managed entity
  such as a Google user or a Google Group.
  If populated, the EntityKey represents an external-identity-mapped group.
