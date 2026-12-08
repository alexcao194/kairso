package access

import (
	"slices"
	"testing"
)

func TestNewGrantAddsCustomRolePermissions(t *testing.T) {
	g := NewGrant(RoleMember, Matrix{}, QuotesManage, "unknown.perm", QuotesManage, OrgManage)
	if !g.Can(QuotesManage) || !g.Can(OrgManage) {
		t.Fatalf("custom role permissions missing: %v", g.Permissions())
	}
	if g.Can(KPISettings) {
		t.Fatal("member got a permission no role grants")
	}
	if got := g.Permissions(); !slices.Equal(got, []Permission{QuotesManage, OrgManage}) {
		t.Fatalf("want normalized [quotes.manage org.manage], got %v", got)
	}
}

func TestNonMemberGetsNothingFromCustomRoles(t *testing.T) {
	if NewGrant("", Matrix{}, QuotesManage).Can(QuotesManage) {
		t.Fatal("non-member must not get custom role permissions")
	}
}

func TestAdminDefaultsIncludeOrgManage(t *testing.T) {
	if !slices.Contains(Defaults(RoleAdmin), OrgManage) || slices.Contains(Defaults(RoleMember), OrgManage) {
		t.Fatal("org.manage: admins by default, members not")
	}
}
