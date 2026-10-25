package data

import (
	"strings"
	"testing"
)

func TestUserProfileNameValidation(t *testing.T) {
	for _, name := range []string{"", "  ", strings.Repeat("中", 41), "名\n称", "名\u202E称", "名\x00称", string([]byte{0xff})} {
		if _, e := validateUserProfile(UserProfileInput{DisplayName: name}); e == nil {
			t.Fatalf("accepted invalid %q", name)
		}
	}
	if _, e := validateUserProfile(UserProfileInput{DisplayName: "昵称", ExpectedRevision: -1}); e == nil {
		t.Fatal("negative revision")
	}
	in, e := validateUserProfile(UserProfileInput{DisplayName: "  角色设计师  "})
	if e != nil || in.DisplayName != "角色设计师" {
		t.Fatal(in, e)
	}
	if _, e := validateUserProfile(UserProfileInput{DisplayName: strings.Repeat("中", 40)}); e != nil {
		t.Fatal(e)
	}
}
