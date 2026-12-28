package azdo

import "testing"

func TestCollectionURL(t *testing.T) {
	c := &Client{baseURL: "https://tfs.company.com:8080/tfs", collection: "DefaultCollection"}
	got := c.collectionURL("projects")
	want := "https://tfs.company.com:8080/tfs/DefaultCollection/_apis/projects"
	if got != want {
		t.Fatalf("collectionURL = %q, want %q", got, want)
	}
}

func TestProjectURLEscapesNameAndKeepsTFS(t *testing.T) {
	c := &Client{baseURL: "https://tfs.company.com:8080/tfs", collection: "DefaultCollection"}
	got := c.projectURL("My Project", "build/builds/42")
	want := "https://tfs.company.com:8080/tfs/DefaultCollection/_apis/build/builds/42"
	// project segment with a space must be percent-escaped
	wantWithProject := "https://tfs.company.com:8080/tfs/DefaultCollection/My%20Project/_apis/build/builds/42"
	if got == want {
		t.Fatalf("project segment missing; got %q", got)
	}
	if got != wantWithProject {
		t.Fatalf("projectURL = %q, want %q", got, wantWithProject)
	}
}

func TestProjectURLNoVirtualDir(t *testing.T) {
	c := &Client{baseURL: "https://devops.company.com", collection: "Coll"}
	got := c.projectURL("Proj", "release/releases/7")
	want := "https://devops.company.com/Coll/Proj/_apis/release/releases/7"
	if got != want {
		t.Fatalf("projectURL = %q, want %q", got, want)
	}
}

func TestAddQuery(t *testing.T) {
	base := "https://h/x/_apis/build/builds?api-version=6.0"
	got := addQuery(base, "statusFilter", "completed")
	// order is normalized by url.Values.Encode (alphabetical)
	want := "https://h/x/_apis/build/builds?api-version=6.0&statusFilter=completed"
	if got != want {
		t.Fatalf("addQuery = %q, want %q", got, want)
	}
	if addQuery(base, "branchName", "") != base {
		t.Fatalf("addQuery with empty value should be a no-op")
	}
	// replacing an existing key
	if got := addQuery("https://h?a=1", "a", "2"); got != "https://h?a=2" {
		t.Fatalf("addQuery replace = %q, want https://h?a=2", got)
	}
}

func TestCheckSameOrigin(t *testing.T) {
	c := &Client{baseURL: "https://tfs.company.com/tfs"}
	cases := map[string]bool{
		"https://tfs.company.com/tfs/C/P/_apis/x":   true,
		"https://TFS.company.com:443/tfs/C/_apis/x": true,
		"http://tfs.company.com/tfs/C/_apis/x":      false,
		"https://tfs.company.com:8443/tfs/x":        false,
		"https://tfs.company.com.evil.example/x":    false,
		"https://tfs.company.com@evil.example/x":    false,
		"//evil.example/x":                          false,
		"/tfs/C/_apis/x":                            false,
		"https://tfs.company.com:bad/x":             false,
	}
	for raw, ok := range cases {
		if err := c.checkSameOrigin(raw); (err == nil) != ok {
			t.Errorf("checkSameOrigin(%q) = %v, want ok=%v", raw, err, ok)
		}
	}
}
