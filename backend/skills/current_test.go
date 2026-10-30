package skills

import "testing"

func TestCurrentStoryShortPointer(t *testing.T) {
	pkg, err := CurrentStoryShort()
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Manifest.Version != CurrentStoryShortVersion || CurrentStoryShortVersion != "0.2.5" {
		t.Fatalf("current pointer %q vs %q", pkg.Manifest.Version, CurrentStoryShortVersion)
	}
	if !pkg.Executable || !pkg.Metadata.ExecutionAvailable {
		t.Fatal("current story-short must be executable")
	}
	legacy, err := StoryShort()
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Executable || legacy.Manifest.Version == CurrentStoryShortVersion {
		t.Fatal("legacy 0.1.0 anchor must stay non-executable and distinct")
	}
}

func TestCurrentStoryShortMatchesV025AndFS(t *testing.T) {
	cur, err := CurrentStoryShort()
	if err != nil {
		t.Fatal(err)
	}
	direct, err := StoryShortV025()
	if err != nil {
		t.Fatal(err)
	}
	if cur.ManifestSHA256 != direct.ManifestSHA256 || cur.Manifest.Version != direct.Manifest.Version {
		t.Fatalf("CurrentStoryShort drifted from StoryShortV025: %#v vs %#v", cur.Manifest, direct.Manifest)
	}
	if CurrentStoryShortFS() == nil {
		t.Fatal("CurrentStoryShortFS nil")
	}
}
