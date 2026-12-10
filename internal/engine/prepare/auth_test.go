package prepare

import "testing"

func TestEmptyBearerTokenIsMissing(t *testing.T) {
	col := fixtureCollection()
	col.Vars["blank"] = collectionVar("")
	col.Auth.Token = "{{blank}}"
	_, err := prep(t, Call{Collection: col, Request: getReq("/x")}, nil)
	miss := asErr[*MissingVarsError](t, err)
	if len(miss.Vars) != 1 || miss.Vars[0].Name != "blank" {
		t.Fatalf("miss = %+v", miss.Vars)
	}
}

func TestEmptyLiteralBearerTokenIsMissing(t *testing.T) {
	col := fixtureCollection()
	col.Auth.Token = ""
	_, err := prep(t, Call{Collection: col, Request: getReq("/x")}, nil)
	miss := asErr[*MissingVarsError](t, err)
	if len(miss.Vars) != 1 || miss.Vars[0].Name != "token" {
		t.Fatalf("miss = %+v", miss.Vars)
	}
}
